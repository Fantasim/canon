package cppgen_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

const (
	// cdDir holds the coded-ids fixture: the Canon sources under src, one driver per mode, the goldens.
	cdDir    = "testdata/codedids"
	cdOK     = "ok\n"
	cdJSON   = "@out/"
	cdStyles = "json/dt/styles.json"
	cdHolder = "json/dt/holders.json"
)

// cdBuilt is the fixture's build, made once per test binary.
var cdBuilt struct {
	once sync.Once
	all  map[string][]byte
	err  error
}

// cdOutputs are the fixture's C++ files by their path under the cpp root, and its JSON data files by their path under @out.
func cdOutputs(t *testing.T) (cpp, data map[string][]byte) {
	t.Helper()
	cdBuilt.once.Do(func() { cdBuilt.all, cdBuilt.err = fixtureOutputs(filepath.Join(cdDir, "src"), "baked") })
	if cdBuilt.err != nil {
		t.Fatal(cdBuilt.err)
	}
	cpp, data = map[string][]byte{}, map[string][]byte{}
	for _, p := range slices.Sorted(maps.Keys(cdBuilt.all)) {
		if rel, ok := strings.CutPrefix(p, stRoot); ok {
			cpp[rel] = cdBuilt.all[p]
		} else if rel, ok := strings.CutPrefix(p, cdJSON); ok {
			data[rel] = cdBuilt.all[p]
		}
	}
	return cpp, data
}

// cdLayout writes the fixture's C++ and JSON under one directory, with the driver of name as main.cpp; it returns the directory and the translation units.
func cdLayout(t *testing.T, name string) (string, []string) {
	t.Helper()
	cpp, data := cdOutputs(t)
	driver, err := os.ReadFile(filepath.Join(cdDir, name))
	if err != nil {
		t.Fatal(err)
	}
	dir, sources := stLayout(t, cpp, string(driver))
	for _, p := range slices.Sorted(maps.Keys(data)) {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data[p], 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, sources
}

// CODEGEN.md §5.2, §5.3, §5.6, §5.9, §7.9; DECISIONS 619, 620: the fixture's generated headers, sources and defines equal their goldens, every coded id by its strategy.
func TestCodedIDsGolden(t *testing.T) {
	cpp, _ := cdOutputs(t)
	var gen []string
	for _, p := range slices.Sorted(maps.Keys(cpp)) {
		if strings.Contains(p, ".gen.") {
			gen = append(gen, p)
		}
	}
	checkF32Goldens(t, filepath.Join(cdDir, "golden"), cpp, gen)
}

// cdOrders are lines the fixture's files must hold, each proving an order: coded ids sort and search by code, never by entry position or key (CODEGEN.md §5.6, §5.9, §7.9; DECISIONS 619).
var cdOrders = []struct{ file, line, why string }{
	{"bk/bk.gen.cpp", "constexpr std::array<BadgeId, 3> kSlotsFindKeys = {BadgeId::founder, BadgeId::veteran, BadgeId::champion};", "a find table keyed by a coded id, by code"},
	{"bk/bk.gen.cpp", "constexpr std::array<uint32_t, 3> kSlotsFindRows = {1, 2, 0};", "its rows beside the codes"},
	{"bk/bk.defines.gen.h", "#define BADGE_founder 1\n#define BADGE_veteran 2\n#define BADGE_pioneer 3\n#define BADGE_champion 7\n", "a coded table's defines, in code order"},
	{"dt/dt.gen.cpp", "    {StyleId::ghost, ::cd::dt::Shape::count},\n    {StyleId::staff, ::cd::dt::Shape::word},\n    {StyleId::guard, ::cd::dt::Shape::word},\n    {StyleId::patron, ::cd::dt::Shape::count},\n", "a branch table keyed by a coded id, by code"},
	{"ty/ty.gen.cpp", "    {TierId::silver, ::cd::ty::Shape::word},\n    {TierId::gold, ::cd::ty::Shape::count},\n", "a types decoder's branch table, by code"},
	{"bk/bk.gen.h", "const Badge& Get(BadgeId id) const { const size_t i = detail::BadgeIdOrdinal(id); if (i >= rows_.size()) std::abort(); return rows_[i]; }", "Get through the ordinal"},
}

// CODEGEN.md §5.6, §5.9, §7.9 (DECISIONS 619; ADR-0028 §5 Tests gen/cpp): find and branch tables of coded ids are sorted by code, the defines of a coded table follow its codes, and Get reads the ordinal; no baked file of the fixture casts a value to a position.
func TestCodedIDsSortByCode(t *testing.T) {
	cpp, _ := cdOutputs(t)
	for _, o := range cdOrders {
		if !strings.Contains(string(cpp[o.file]), o.line) {
			t.Errorf("%s: %s: no\n%s", o.file, o.why, o.line)
		}
	}
	for _, p := range []string{"bk/bk.gen.h", "bk/bk.gen.cpp"} {
		if strings.Contains(string(cpp[p]), "static_cast<size_t>(id)") || strings.Contains(string(cpp[p]), "static_cast<size_t>(v)") {
			t.Errorf("%s casts an id to a position", p)
		}
	}
}

// CODEGEN.md §5.2, §5.3, §5.6, §5.8–§5.10, §5.13 (DECISIONS 296, 362, 619, 620; ADR-0028 §5 Tests gen/cpp, §11.6): with every compiler, -Werror: the baked ids round-trip every code from below the smallest to past the largest under the offset, direct and search strategies, the ends of Int and UInt64 and an empty id, their ordinals agreeing with FromCode, ToWire, IsRetired, Get and FindByCode through the ordinal, a hole no member; the data emit's ids are the same, refs read as ids, a branch found by code; the types decoders refuse a key a closed id lacks and keep it in an opened one; a template writes a coded ref's key, never its code, in baked, data and types mode.
func TestCodedIDsRun(t *testing.T) {
	for _, c := range []struct{ driver, args string }{{"baked.cpp", ""}, {"data.cpp", cdStyles + " " + cdHolder}, {"types.cpp", ""}} {
		t.Run(c.driver, func(t *testing.T) {
			t.Parallel()
			dir, sources := cdLayout(t, c.driver)
			var args []string
			for _, a := range strings.Fields(c.args) {
				args = append(args, filepath.Join(dir, filepath.FromSlash(a)))
			}
			osRunAll(t, build{dir: dir, sources: sources}, args, cdOK)
		})
	}
}

// cdRefusals are the interim JSON loader's refusals of a coded table (owed 69, until CPP-BINREAD removes it): an edit of one data file, and what the load prints.
var cdRefusals = []struct{ file, good, bad, want string }{
	{cdStyles, `"$id": "staff"`, `"$id": "nope"`, "styles.json: rows[1].$id: unknown value nope"},
	{cdStyles, `"code": 2,`, `"code": 77,`, "styles.json: rows[1].code: code 77 of staff is not its code 2"},
	{cdStyles, `"$id": "staff", "code": 2, "label": "s"`, `"$id": "nope", "code": 2, "label": 5`, "styles.json: rows[1].label: expected a string"},
	{cdHolder, `"style": "staff"`, `"style": "nope"`, "holders.json: rows[0].style: unknown value nope"},
}

// CODEGEN.md §5.3, §5.8 (DECISIONS 619; owed 69): the data loader refuses a row whose $id the coded id lacks, a row whose code differs from its id's code, and a ref naming no member, with every compiler; as Go's and TypeScript's interim loaders do, it decodes the row before it judges the $id, so a row with both faults names its field.
func TestCodedIDsDataRefusals(t *testing.T) {
	dir, sources := cdLayout(t, "data.cpp")
	compilers, include := cxx.Toolchain(t)
	for _, cc := range compilers {
		b := build{cc: cc, include: include, bin: filepath.Join(dir, exe(filepath.Base(cc))), dir: dir, sources: sources}
		for i, r := range cdRefusals {
			raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(r.file)))
			if err != nil {
				t.Fatal(err)
			}
			bad := filepath.Join(dir, fmt.Sprintf("bad%d", i), filepath.Base(r.file))
			if err := os.MkdirAll(filepath.Dir(bad), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(bad, []byte(strings.Replace(string(raw), r.good, r.bad, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			args := []string{filepath.Join(dir, filepath.FromSlash(cdStyles)), filepath.Join(dir, filepath.FromSlash(cdHolder))}
			args[slices.Index([]string{cdStyles, cdHolder}, r.file)] = bad
			got, err := buildOne(b, args)
			if err != nil || !strings.Contains(got, r.want) {
				t.Errorf("%s %s: %q, %v; want %q", filepath.Base(cc), r.bad, got, err, r.want)
			}
		}
	}
}

// CODEGEN.md §5.3, §5.9, §5.10 (DECISIONS 296, 619): Get of a value that is no member, whose ordinal equals the member count, aborts with every compiler: a hole of a direct id, and any value of an empty one; so does a lookup over an empty id with a signed code, given a negative value (never an index past its cells).
func TestCodedIDsGetAborts(t *testing.T) {
	dir, sources := cdLayout(t, "abort.cpp")
	compilers, include := cxx.Toolchain(t)
	for _, cc := range compilers {
		b := build{cc: cc, include: include, bin: filepath.Join(dir, exe(filepath.Base(cc))), dir: dir, sources: sources}
		if _, err := buildOne(b, []string{"build"}); err == nil || !strings.Contains(err.Error(), "run:") {
			t.Fatalf("%s: %v, want a run that aborts", filepath.Base(cc), err)
		}
		for _, arg := range []string{"hole", "empty", "negative"} {
			err := exec.Command(b.bin, arg).Run()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.Exited() || runtime.GOOS != "windows" && !strings.Contains(err.Error(), "abort") {
				t.Errorf("%s %s: %v, want an abort", filepath.Base(cc), arg, err)
			}
		}
	}
}

// cdNegatives are statements that must not compile: no integer converts to a coded id, and Get takes an id (CODEGEN.md §5.3, DECISIONS 619).
var cdNegatives = map[string]string{
	"get":  "static_cast<void>(cd::bk::GetBadges().Get(5));",
	"init": "cd::bk::BadgeId b = 5; static_cast<void>(b);",
	"data": "cd::dt::StyleId s = 2; static_cast<void>(s);",
}

// CODEGEN.md §5.3 (DECISIONS 619; ADR-0028 §5 Tests gen/cpp): with every compiler, -fsyntax-only of `Get(5)`, of `BadgeId b = 5` and of a data emit's `StyleId s = 2` fails, each in the driver's own line, while the driver without them compiles.
func TestCodedIDsDoNotCompile(t *testing.T) {
	cpp, _ := cdOutputs(t)
	dir, _ := stLayout(t, cpp, "")
	compilers, include := cxx.Toolchain(t)
	cases := map[string]string{"none": ""}
	maps.Copy(cases, cdNegatives)
	for _, name := range slices.Sorted(maps.Keys(cases)) {
		src := filepath.Join(dir, name+".cpp")
		text := "#include \"bk/bk.gen.h\"\n#include \"dt/dt.gen.h\"\n\nint main() {\n    " + cases[name] + "\n    return 0;\n}\n"
		if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, cc := range compilers {
			args := append(append([]string(nil), cxx.Flags...), syntaxOnly, "-I", dir, "-I", include, src)
			out, err := compile(cc, args, dir)
			switch {
			case name == "none" && err != nil:
				t.Errorf("%s: the driver alone does not compile: %v\n%s", filepath.Base(cc), err, out)
			case name != "none" && err == nil:
				t.Errorf("%s %s: compiled: %s", filepath.Base(cc), name, cases[name])
			case name != "none" && !strings.Contains(string(out), name+".cpp:5"):
				t.Errorf("%s %s: failed elsewhere:\n%.2000s", filepath.Base(cc), name, out)
			}
		}
	}
}
