package cppgen_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

const (
	// osSrc is the optional-storage fixture: an optional of each storage kind written by each writer (DECISIONS 623).
	osSrc = "testdata/optstore/src"
	// osBuildOpen is where the baked access struct's Build starts, after which a probe statement goes.
	osBuildOpen = "OAccess::Data OAccess::Build() {\n    Data d;\n"
	// osPrivateWrite stores price without its presence from detail::OAccess, a friend of Item.
	osPrivateWrite = "    { ::os::o::Item probe; probe.opt.price_ = 1; static_cast<void>(probe); }\n"
	// osSetterWrite stores price through its setter from the same place.
	osSetterWrite = "    { ::os::o::Item probe; probe.opt.set_price(1); static_cast<void>(probe); }\n"
	// osPrivateWord is what every compiler's access error says.
	osPrivateWord = "private"
	osLayoutRatio = 66 // percent of today's sizeof a 90-field Item may take (ADR-0028 §6, Tests CPP-OPTSTORE)
	osLayoutPkg   = "l"
	osLayoutGroup = 10
)

// osModes are the modes of package o the scan reads; t is always types and f always baked.
var osModes = []string{"baked", "data"}

// osBuilt is one mode's build of the fixture, made once per test binary.
var osBuilt = map[string]*stBuilt{"baked": {}, "data": {}}

// osFiles are one mode's outputs of the fixture, built once.
func osFiles(t *testing.T, mode string) map[string][]byte {
	t.Helper()
	b := osBuilt[mode]
	b.once.Do(func() { b.files, b.err = buildFixture(osSrc, mode) })
	if b.err != nil {
		t.Fatal(b.err)
	}
	return b.files
}

// osOptionals are the fixture's optional fields and optional precomputed results, which opt_t stores (DECISIONS 623).
var osOptionals = []string{"price", "x", "y", "tone", "note", "dot", "tags", "spot", "kind", "ratio", "later", "nm", "tag", "item", "shade", "pin", "label", "names", "wb", "wk", "ws", "wl", "tb", "hw", "vdd", "ht", "tdd"}

// osDirect is a write of an optional member without its setter: through opt, emplaced, or assigned.
var osDirect = regexp.MustCompile(`\bopt\.\w+_\b|[.>](` + strings.Join(osOptionals, "|") + `)_(\.emplace\(|\s*=[^=])`)

// CODEGEN.md §7.2 (DECISIONS 623, ADR-0028 §6.4): no generated file writes an optional member but through its setter: no `opt.<f>_`, no `.emplace()` on it, no assignment to it, in every mode, the hooks, baked fills, columns, a foreign record's fill and the types decoders included; nor does any golden under testdata/golden or examples.
func TestOptStoreNoDirectWrite(t *testing.T) {
	for _, mode := range osModes {
		files := osFiles(t, mode)
		for _, p := range slices.Sorted(maps.Keys(files)) {
			if strings.HasSuffix(p, ".gen.h") || strings.HasSuffix(p, ".gen.cpp") {
				osScanDirect(t, mode+" "+p, string(files[p]))
			}
		}
	}
	for _, root := range []string{"testdata/golden", "../../../examples"} {
		if err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error { return osScanGolden(t, path, d, err) }); err != nil {
			t.Fatal(err)
		}
	}
}

// osOptWrite is a write into opt_t's members, which only its setters may do.
var osOptWrite = regexp.MustCompile(`\bopt\.\w+_\b`)

// osScanGolden reports a generated golden that writes into opt_t directly.
func osScanGolden(t *testing.T, path string, d os.DirEntry, err error) error {
	t.Helper()
	if err != nil || d.IsDir() || !strings.Contains(d.Name(), ".gen.") {
		return err
	}
	b, err := os.ReadFile(path)
	if err == nil && osOptWrite.Match(b) {
		t.Errorf("%s writes an opt_t member directly", path)
	}
	return err
}

// osScanDirect reports each line of a generated file that writes an optional member directly.
func osScanDirect(t *testing.T, file, text string) {
	t.Helper()
	for _, line := range strings.Split(text, "\n") {
		if osDirect.MatchString(line) {
			t.Errorf("%s writes an optional member directly: %s", file, strings.TrimSpace(line))
		}
	}
}

// CODEGEN.md §7.2 (DECISIONS 623, ADR-0028 §6.4): a friend of a class cannot store an optional without its presence: detail::OAccess writing `probe.opt.price_` does not compile on any toolchain row, each saying "private", and the same statement through set_price compiles.
func TestOptStoreByConstruction(t *testing.T) {
	t.Parallel()
	files := osFiles(t, "baked")
	src := string(files["o/o.gen.cpp"])
	if !strings.Contains(src, osBuildOpen) {
		t.Fatalf("o.gen.cpp has no %q", osBuildOpen)
	}
	compilers, include := cxx.Toolchain(t)
	for _, c := range []struct {
		name, probe string
		compiles    bool
	}{{"setter", osSetterWrite, true}, {"private", osPrivateWrite, false}} {
		dir, _ := stLayout(t, files, "")
		probed := strings.Replace(src, osBuildOpen, osBuildOpen+c.probe, 1)
		if err := os.WriteFile(filepath.Join(dir, "o", "o.gen.cpp"), []byte(probed), 0o644); err != nil {
			t.Fatal(err)
		}
		outs, errs := make([][]byte, len(compilers)), make([]error, len(compilers))
		var wg sync.WaitGroup
		for i, cc := range compilers {
			args := append(append([]string(nil), cxx.Flags...), syntaxOnly, "-I", dir, "-I", include, filepath.Join(dir, "o", "o.gen.cpp"))
			wg.Go(func() { outs[i], errs[i] = compile(cc, args, dir) })
		}
		wg.Wait()
		for i, err := range errs {
			cc := filepath.Base(compilers[i])
			switch {
			case c.compiles && err != nil:
				t.Errorf("%s %s: %v\n%.3000s", c.name, cc, err, outs[i])
			case !c.compiles && err == nil:
				t.Errorf("%s %s: a write of opt.price_ from a friend compiled", c.name, cc)
			case !c.compiles && !strings.Contains(string(outs[i]), osPrivateWord):
				t.Errorf("%s %s: the error does not say %q:\n%.3000s", c.name, cc, osPrivateWord, outs[i])
			}
		}
	}
}

// osDefaultsMain checks the presence of the fixture's optionals as each writer leaves it.
const osDefaultsMain = `#include "o/o.gen.h"
#include "t/t.gen.h"
#include <cstdio>
#include <nlohmann/json.hpp>
#include <optional>
#include <string>

namespace {
int failures = 0;
void check(bool ok, const char* what) {
    if (!ok) {
        std::printf("FAIL %s\n", what);
        ++failures;
    }
}
}  // namespace

int main() {
    const os::o::Item d;
    check(d.GetX() == std::optional<int64_t>(5), "a default-constructed x is 5");
    check(!d.GetY().has_value(), "a default-constructed y is none");
    check(d.GetNote() != nullptr && *d.GetNote() == "n", "a default-constructed note is n");
    check(!d.GetPrice().has_value() && d.GetDot() == nullptr, "a default-constructed price and dot are none");
    const os::o::Item h = os::o::detail::OMake::Item("h", std::nullopt, std::nullopt, std::nullopt, false, std::nullopt,
        std::nullopt, std::nullopt, std::nullopt, std::nullopt, std::nullopt, std::nullopt, std::nullopt);
    check(!h.GetX().has_value(), "x given std::nullopt by the hook is none");
    check(h.GetNote() == nullptr, "note given std::nullopt by the hook is none");
    const os::o::Item k = os::o::detail::OMake::Item("k", 2, 6, 7, true, os::o::Tone::loud, std::string("m"),
        std::nullopt, std::vector<std::string>{"v"}, std::nullopt, std::nullopt, 0.25f, 8);
    check(k.GetPrice() == std::optional<int32_t>(2) && k.GetX() == std::optional<int64_t>(6), "price and x given by the hook");
    check(k.GetTags() != nullptr && k.GetTags()->size() == 1 && k.Later() == std::optional<int64_t>(8), "tags and later given by the hook");
    const os::o::Item& a = os::o::GetItems().Get(os::o::ItemId::a);
    check(a.GetX() == std::optional<int64_t>(5) && a.GetPrice() == std::optional<int32_t>(1), "a baked row's x takes its default, its price is 1");
    check(a.GetDot() != nullptr && a.GetDot()->GetNm() != nullptr && *a.GetDot()->GetNm() == "d", "a baked row's optional record");
    check(a.GetSpot() != nullptr && a.GetSpot()->GetTag() != nullptr && *a.GetSpot()->GetTag() == "t", "a foreign record's tag takes its default");
    check(a.GetKind() != nullptr && a.GetKind()->GetKind() == os::o::KindKind::tinted, "a baked row's optional variant");
    check(!a.Later().has_value(), "a hot row's later is none");
    const os::o::Item& b = os::o::GetItems().Get(os::o::ItemId::b);
    check(!b.GetX().has_value(), "x given none by a baked row is none");
    check(b.GetNote() == nullptr, "note given none by a baked row is none");
    check(b.Later() == std::optional<int64_t>(7), "a cold row's later is 7");
    const os::o::Item& c = os::o::GetItems().Get(os::o::ItemId::c);
    check(c.GetSpot() != nullptr && c.GetSpot()->GetTag() == nullptr, "a foreign record's tag given none is none");
    check(os::o::GetItems().Get(os::o::ItemId::g).GetTags() != nullptr, "an empty list is present");
    const os::o::Item* held = os::o::GetHolder().GetItem();
    check(held != nullptr && !held->GetX().has_value(), "x given none in a record value is none");
    std::string error;
    const auto n = os::t::Rec::Decode(nlohmann::json::parse("{\"x\": null}"), error);
    check(n.has_value() && !n->GetX().has_value(), "x given null by the types decoder is none");
    const auto e = os::t::Rec::Decode(nlohmann::json::parse("{}"), error);
    check(e.has_value() && e->GetX() == std::optional<int64_t>(5), "an absent x takes its default (CODEGEN.md 5.13)");
    check(e.has_value() && !e->GetY().has_value() && e->GetPin() == nullptr, "an absent y and pin are none");
    const auto s = os::t::Rec::Decode(nlohmann::json::parse(
        "{\"x\": 3, \"y\": 4, \"shade\": \"dark\", \"pin\": {\"px\": 1, \"label\": \"p\"}, \"names\": [\"q\"]}"), error);
    check(s.has_value() && s->GetX() == std::optional<int64_t>(3) && s->GetY() == std::optional<int64_t>(4), "x and y decoded");
    check(s.has_value() && s->GetShade() == std::optional<os::t::Shade>(os::t::Shade::dark), "shade decoded");
    check(s.has_value() && s->GetPin() != nullptr && s->GetPin()->GetLabel() != nullptr && *s->GetPin()->GetLabel() == "p", "pin decoded");
    check(s.has_value() && s->GetNames() != nullptr && s->GetNames()->size() == 1, "names decoded");
    const os::o::W w;
    check(w.GetWb() != nullptr && w.GetWb()->GetDx() == 5 && w.GetWb()->GetNm() != nullptr && *w.GetWb()->GetNm() == "w", "a default-constructed W's record default is present");
    check(w.GetWk() != nullptr && w.GetWk()->AsTinted() != nullptr && w.GetWk()->AsTinted()->GetTone() == std::optional<os::o::Tone>(os::o::Tone::loud), "a default-constructed W's variant default is present");
    check(w.GetWs() != nullptr && w.GetWs()->GetSx() == 6 && w.GetWs()->GetTag() != nullptr, "a default-constructed W's foreign record default is present");
    check(w.GetWl() != nullptr && w.GetWl()->size() == 2 && (*w.GetWl())[1].GetNm() != nullptr, "a default-constructed W's list default is present");
    const os::o::W wh = os::o::detail::OMake::W(std::nullopt, std::nullopt, std::nullopt, std::nullopt, 3);
    check(wh.GetWb() == nullptr && wh.GetWk() == nullptr && wh.GetWs() == nullptr && wh.GetWl() == nullptr, "W's defaults given std::nullopt by the hook are none");
    check(os::o::GetWnone().GetWb() == nullptr && os::o::GetWnone().GetWk() == nullptr, "W's defaults given none by a baked value are none");
    check(os::o::GetWnone().GetWs() != nullptr && os::o::GetWdefault().GetWb() != nullptr && os::o::GetWdefault().GetWb()->GetDx() == 5, "a baked W keeps the defaults it takes");
    const auto wt = os::t::Wt::Decode(nlohmann::json::parse("{}"), error);
    check(wt.has_value() && wt->GetTb() != nullptr && wt->GetTb()->GetPx() == 5, "an absent tb takes its record default");
    const auto wn = os::t::Wt::Decode(nlohmann::json::parse("{\"tb\": null}"), error);
    check(wn.has_value() && wn->GetTb() == nullptr, "tb given null by the types decoder is none");
    const os::t::Wt wd;
    check(wd.GetTb() != nullptr && wd.GetTb()->GetLabel() != nullptr && *wd.GetTb()->GetLabel() == "d", "a default-constructed Wt's record default is present");
    std::printf("failures: %d\n", failures);
    return 0;
}
`

// CODEGEN.md §5.4 (zeros and defaults), §5.13, §5.14, §7.2 (DECISIONS 623, ADR-0028 §6.4 adjudication R2): an optional whose default is not none starts present (x = 5, note = "n"), one without starts absent, and none for a defaulted optional stays none when given by the make hook (std::nullopt), by a baked row, by a record value and by a types decoder (null); an absent key takes the default in types mode (CODEGEN.md §5.13), y and pin stay none. The same holds for defaults no initialiser writes (a record, a variant, another package's record, a list of records: structured's W.b case), which opt_t's constructor runs. The binary reader's case is TestOptStoreDefaultsBinary. A hook that skipped an absent value, or a setter that only set the bit, fails the hook and baked-row checks.
func TestOptStoreDefaults(t *testing.T) {
	t.Parallel()
	files := osFiles(t, "baked")
	dir, sources := stLayout(t, files, osDefaultsMain)
	compilers, include := cxx.Toolchain(t)
	outs, errs := make([]string, len(compilers)), make([]error, len(compilers))
	var wg sync.WaitGroup
	for i, cc := range compilers {
		b := build{cc: cc, include: include, bin: filepath.Join(dir, exe(filepath.Base(cc))), dir: dir, sources: sources}
		wg.Go(func() { outs[i], errs[i] = buildOne(b, nil) })
	}
	wg.Wait()
	for i, err := range errs {
		cc := filepath.Base(compilers[i])
		switch {
		case err != nil:
			t.Errorf("%s: %v", cc, err)
		case outs[i] != f32Failures:
			t.Errorf("%s: %s", cc, outs[i])
		}
	}
}

// osLayoutFields are the fields of one group of the layout fixture: its Canon type and today's C++ member type, a std::optional<T> for each optional.
var osLayoutFields = []struct{ canon, today string }{
	{"String", "std::string"},
	{"Int32?", "std::optional<int32_t>"},
	{"Bool?", "std::optional<bool>"},
	{"Int?", "std::optional<int64_t>"},
	{"Hue?", "std::optional<os::l::Hue>"},
	{"Float32?", "std::optional<float>"},
	{"String?", "std::optional<std::string>"},
	{"Bool", "bool"},
	{"Int32?", "std::optional<int32_t>"},
}

// osLayout writes the 90-field fixture's Canon source and the driver printing its sizeof and that of today's layout: each member in declaration order, an optional as std::optional<T>.
func osLayout(t *testing.T) (src, driver string) {
	t.Helper()
	var canon, today strings.Builder
	canon.WriteString("/// A 90-field record shaped like Item: DECISIONS 623.\npackage l\n\n/// A hue.\nenum Hue { red, blue }\n\n/// An item.\nrecord Item {\n")
	for g := range osLayoutGroup {
		for i, f := range osLayoutFields {
			name := fmt.Sprintf("f%dn%d", g, i)
			fmt.Fprintf(&canon, "  /// Field %s.\n  %s: %s\n", name, name, f.canon)
			fmt.Fprintf(&today, "    %s %s;\n", f.today, name)
		}
	}
	canon.WriteString("}\n\nemit cpp { out: \"@out/cpp/l\", namespace: \"os::l\", mode: baked }\n")
	src = t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, osLayoutPkg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, osLayoutPkg, "l.canon"), []byte(canon.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	driver = "#include \"l/l.gen.h\"\n#include <cstdio>\n#include <optional>\n#include <string>\n\nstruct Today {\n" + today.String() +
		"};\n\nint main() {\n    std::printf(\"%zu %zu\\n\", sizeof(os::l::Item), sizeof(Today));\n    return 0;\n}\n"
	return src, driver
}

// CODEGEN.md §7.2 (DECISIONS 623, ADR-0028 §6.4): with its optionals in opt_t and its members ordered by alignment, a 90-field record shaped like Item takes at most 66% of today's sizeof on libstdc++ (g++ and clang++ without libc++).
func TestOptStoreLayout(t *testing.T) {
	t.Parallel()
	src, driver := osLayout(t)
	files, err := buildFixture(src, "baked")
	if err != nil {
		t.Fatal(err)
	}
	dir, sources := stLayout(t, files, driver)
	compilers, include := cxx.Toolchain(t)
	ran := false
	for _, cc := range compilers {
		if strings.Contains(filepath.Base(cc), "libcxx") {
			continue
		}
		ran = true
		out, err := buildOne(build{cc: cc, include: include, bin: filepath.Join(dir, exe(filepath.Base(cc))), dir: dir, sources: sources}, nil)
		if err != nil {
			t.Fatal(err)
		}
		sizes := strings.Fields(out)
		if len(sizes) != 2 {
			t.Fatalf("%s: %q", filepath.Base(cc), out)
		}
		now, errNow := strconv.Atoi(sizes[0])
		before, errBefore := strconv.Atoi(sizes[1])
		if errNow != nil || errBefore != nil {
			t.Fatalf("%s: %q", filepath.Base(cc), out)
		}
		t.Logf("%s: sizeof(Item) %d, today's layout %d", filepath.Base(cc), now, before)
		if now*100 > before*osLayoutRatio {
			t.Errorf("%s: sizeof(Item) is %d, more than %d%% of today's %d", filepath.Base(cc), now, osLayoutRatio, before)
		}
	}
	if !ran {
		t.Fatal("no libstdc++ toolchain row")
	}
}

// osOrderedCalls are the ordered_json decoders of package t: a class built without its opt_t() defaults, then one built by its default constructor.
var osOrderedCalls = []string{
	`return canon::json::detail::DecodeOrdered<Wt>(v, "Wt", &detail::Decode, error, ::os::t::detail::TNoDefaults::New<Wt>());`,
	`return canon::json::detail::DecodeOrdered<Pin>(v, "Pin", &detail::Decode, error);`,
}

// CODEGEN.md §7.5, §5.14 (DECISIONS 437): every types-mode ordered_json decoder is a call of the runtime's detail::DecodeOrdered, a class built without its opt_t() defaults passing New<T>() as the value it starts from; none copies the runtime's body.
func TestOptStoreOrderedDecodeCallsRuntime(t *testing.T) {
	c := string(osFiles(t, "baked")["t/t.gen.cpp"])
	for _, want := range osOrderedCalls {
		if !strings.Contains(c, want) {
			t.Errorf("t.gen.cpp lacks %s", want)
		}
	}
	if strings.Contains(c, "RecordOrders(") {
		t.Error("t.gen.cpp copies the runtime's DecodeOrdered body")
	}
}
