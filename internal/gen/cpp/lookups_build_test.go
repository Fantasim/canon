package cppgen_test

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	// lkSrc is the lookups fixture: package-level lookups over bounded integers of every result kind a translated fn has, and a key read of each form, scalar type and collection.
	lkSrc    = "testdata/lookups/src"
	lkGolden = "testdata/lookups/golden"
	lkMain   = "#include \"k/k.gen.h\"\n#include \"ext/ext.gen.h\"\n#include <cstdio>\nint main() {\n" +
		"    std::printf(\"failures: %d\\n\", lk::k::conformance::RunKConformance() + lk::ext::conformance::RunExtConformance());\n    return 0;\n}\n"
	lkAbortSrc  = "testdata/lookups_abort/src"
	lkAbortMain = "#include \"a/a.gen.h\"\n#include <cstdio>\nint main() {\n" +
		"    std::printf(\"failures: %d\\n\", lk::a::conformance::RunAConformance());\n    return 0;\n}\n"
	// lkOverflow is in g++'s diagnostic of a signed overflow in a constant expression: no entry check or index may overflow, z's full-width integer included (DECISIONS 593).
	lkOverflow    = "overflow"
	lkHandlerMain = "lookups_handler_main.cpp"
	// lkHandlerWant is what lookups_handler_main.cpp prints under a handler that returns: an argument outside its domain gives its entry check's code, the sized type's first, and the lower bound's cell; a missing key gives E4002 and its type's zero, and the function carries on; an integer key outside an Int8 key type matches no element.
	lkHandlerWant = "lookups_handler_want.txt"
	lkBaked       = "baked"
)

// lkInDomain are constant evaluations inside the lookups' domains, each one a cell.
const lkInDomain = "static_assert(lk::k::UpgradeBonus(4) == 5);\nstatic_assert(lk::k::Twice(1) == 3);\n" +
	"static_assert(lk::k::Shifted(-3) == -30);\nstatic_assert(lk::k::Grid(lk::k::Tier::high, 4, false) == 296);\n" +
	"static_assert(lk::k::Label(2) == \"n2\");\nstatic_assert(lk::k::TierOf(2) == lk::k::Tier::high);\n" +
	"static_assert(lk::k::Least(canon::kIntMin) == -1);\nstatic_assert(lk::k::Most(canon::kIntMax) == 7);\n"

// lkFault is a constant evaluation, and the fault its entry check calls.
type lkFault struct{ call, fault string }

// lkOutOfDomain are constant evaluations outside a domain, each with the fault its entry check calls.
var lkOutOfDomain = []lkFault{
	{"lk::k::UpgradeBonus(21) == 0", "RangeFault"},
	{"lk::k::UpgradeBonus(-1) == 0", "RangeFault"},
	{"lk::k::Twice(256) == 3", "WidthFault"},
	{"lk::k::Twice(0) == 3", "RangeFault"},
	{"lk::k::Shifted(-129) == -30", "WidthFault"},
	{"lk::k::Grid(lk::k::Tier::low, 5, true) == 101", "RangeFault"},
	{"lk::k::Label(3) == \"n0\"", "RangeFault"},
	{"lk::k::Least(0) == -1", "RangeFault"},
	{"lk::k::Most(0) == 5", "RangeFault"},
	{"lk::k::Z(5, static_cast<lk::k::Nothing>(0)) == 0", "abort"},
}

var lkBuild stBuilt

// lkFiles are the fixture's baked outputs, built once.
func lkFiles(t *testing.T) map[string][]byte {
	t.Helper()
	lkBuild.once.Do(func() { lkBuild.files, lkBuild.err = buildFixture(lkSrc, lkBaked) })
	if lkBuild.err != nil {
		t.Fatal(lkBuild.err)
	}
	return lkBuild.files
}

// CODEGEN.md §5.10 (Integer parameters; Translated, a key read; C++ constexpr lookups), CONFORMANCE.md §2.2, §2.4, §6 (DECISIONS 530 (D-INTLOOKUP), 531 (D-KEYREAD)): a package-level lookup over a bounded integer takes int64_t, checks its sized type then its range in the function (canon::WidthFault, canon::RangeFault, the argument then its lower bound) and reads x − lo, constexpr or split; each distinct key read is one helper in detail over the value's accessor, canon::KeyNotFound and the zero for c[k]; integer lookups get vector tables (before LK-CPP the build stopped with "malformed IR"); the outputs equal their goldens and two builds give the same bytes.
func TestLookupsGolden(t *testing.T) {
	files := lkFiles(t)
	again, err := buildFixture(lkSrc, lkBaked)
	if err != nil {
		t.Fatal(err)
	}
	var gen []string
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if !bytes.Equal(files[p], again[p]) {
			t.Errorf("%s differs between two builds", p)
		}
		if strings.HasSuffix(p, ".gen.h") || strings.HasSuffix(p, ".gen.cpp") {
			gen = append(gen, p)
		}
	}
	checkF32Goldens(t, filepath.Join(lkGolden, lkBaked), files, gen)
}

// CONFORMANCE.md §6, §7.1, §7.2 (DECISIONS 530 (D-INTLOOKUP), 531 (D-KEYREAD)): the fixture compiles warning-free with g++ and clang++ (-std=c++17 -Wall -Wextra -Wpedantic -Werror) and passes every vector the evaluator computed: each integer lookup in and out of its domain (its stage-E cell, its entry check's code), at the pure type of its result, and each key read (E4002 for a missing c[k], none for a missing get, false for a missing key).
func TestLookupsConformanceRuns(t *testing.T) {
	t.Parallel()
	dir, sources := stLayout(t, lkFiles(t), lkMain)
	compilers, include := cxx.Toolchain(t)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, cc := range compilers {
		for i, set := range cxx.RunSets(cc) {
			units, plain := splitDecoders(sources)
			b := build{cc: cc, include: include, bin: filepath.Join(dir, exe(fmt.Sprintf("%s-%d", filepath.Base(cc), i))), dir: dir, mode: set, sources: units, plain: plain}
			wg.Go(func() {
				out, err := buildOne(b, nil)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					t.Error(err)
				} else if out != f32Failures {
					t.Errorf("%s %s: %s", filepath.Base(cc), strings.Join(set, " "), out)
				}
			})
		}
	}
	wg.Wait()
}

// CONFORMANCE.md §2.4, CODEGEN.md §5.10 (DECISIONS 530 (D-INTLOOKUP), 531 (D-KEYREAD)): under a handler that returns, an integer argument outside its lookup's domain signals E3201 (its sized type) or E3204 (its range) once and reads the lower bound's cell, constexpr or split, alone or among enum and Bool parameters, called directly or from a translated fn; a missing key signals E4002 and yields its type's zero (false, 0, 0.0, "", 0 ms, the enum's first member), the function carrying on; an Int key into Int8 keys is never narrowed (257 is no key 1); with every compiler and mode.
func TestLookupsReturningHandler(t *testing.T) {
	t.Parallel()
	dir, sources := stLayout(t, lkFiles(t), "")
	copyFile(t, filepath.Join("testdata", "main", lkHandlerMain), filepath.Join(dir, "main.cpp"), same)
	want, err := os.ReadFile(filepath.Join("testdata", "main", lkHandlerWant))
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range buildAndRun(t, dir, sources) {
		if got != string(want) {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	}
}

// CODEGEN.md §5.10 (C++ constexpr lookups; Integer parameters) (DECISIONS 293, 530 (D-INTLOOKUP), 593): a constexpr lookup over a bounded integer stays constexpr: a static_assert in its domain compiles, and one outside it does not, the constant evaluation reaching the fault its check calls (the sized type's, then the range's, or z's empty enum's abort) with no signed overflow on the way (z's index of a full-width integer is unsigned), on g++ and clang++ (-fsyntax-only, -std=c++17 -Wall -Wextra -Wpedantic -Werror).
func TestLookupsStaticAssert(t *testing.T) {
	t.Parallel()
	dir, _ := stLayout(t, lkFiles(t), "")
	include := "#include \"k/k.gen.h\"\n"
	sources := []string{include + lkInDomain}
	for _, c := range lkOutOfDomain {
		sources = append(sources, include+"static_assert("+c.call+");\n")
	}
	for i, src := range sources {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("assert%d.cpp", i)), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, cc := range cxx.Compilers(t) {
		syntax := func(name string) (string, error) {
			args := append(append([]string(nil), cxx.Flags...), syntaxOnly, "-I", dir, filepath.Join(dir, name))
			out, err := compile(cc, args, dir)
			return string(out), err
		}
		if out, err := syntax("assert0.cpp"); err != nil {
			t.Errorf("%s: in-domain static_asserts: %v\n%s", filepath.Base(cc), err, out)
		}
		each.Row(t, lkOutOfDomain, func(c lkFault) string { return c.call }, func(t *testing.T, i int, c lkFault) {
			out, err := syntax(fmt.Sprintf("assert%d.cpp", i+1))
			if err == nil || !strings.Contains(out, c.fault) || strings.Contains(out, lkOverflow) {
				t.Errorf("%s: static_assert(%s) compiled, overflowed or failed for another reason than %s: %v\n%s", filepath.Base(cc), c.call, c.fault, err, out)
			}
		})
	}
}

// CONFORMANCE.md §7.2 (DECISIONS 530 (D-INTLOOKUP), 531 (D-KEYREAD)): a lookup is compared at the pure type a translated fn of its result type returns (waitOpt's optional Duration through its presence, then its count; a ref result as its key, a table entry's id or a keyed-list element's key, a record's ref and optional ref fields column by column, another package's through their key getters, and another package's record whose refs that package resolves (holdOf), an integer key printed as a number, CONFORMANCE.md §6.4), called through its public function; a key read's helper names its parameter and element so that neither hides the value's accessor, which a @cpp(name:) may name k or e (C++ cannot rename them).
func TestLookupsForms(t *testing.T) {
	files := lkFiles(t)
	src, conf := string(files["k/k.gen.cpp"]), string(files["k/k_conformance.gen.cpp"])
	if !strings.Contains(conf, "const std::optional<int64_t> got = [&]() -> std::optional<int64_t> { const auto& e = ::lk::k::WaitOpt(v.n); if (!e) return std::nullopt; return (*e).count(); }();") {
		t.Error("the optional Duration lookup waitOpt is not compared at its pure type")
	}
	for _, want := range []string{
		"const RateId got = ::lk::k::RateOf(v.n);",
		"const std::optional<RateId> got = [&]() -> std::optional<RateId> { const auto& e = ::lk::k::RateOpt(v.n); if (!e) return std::nullopt; return (*e).GetId(); }();",
		"const std::optional<int8_t> got = [&]() -> std::optional<int8_t> { const auto& e = ::lk::k::SmallOpt(v.n); if (!e) return std::nullopt; return (*e).GetN(); }();",
		"const Pick got = ::lk::k::PickOf(v.n);",
		"const int64_t got = ::lk::k::got(v.n);",
		"const int64_t got = ::lk::k::v(v.n);",
		"const Out got = ::lk::k::OutOf(v.n);\n        if (g_code != std::string_view(v.code)) {",
		"if (got.GetFrKey() != v.want1) {",
		"const ::lk::ext::Hold got = ::lk::k::HoldOf(v.n);",
		"if (got.GetRKey() != v.want1) {",
		"(got.GetLKey().has_value() ? std::to_string(static_cast<long long>((*got.GetLKey()))) : std::string(\"none\")).c_str(),",
		"if ((got.GetFoKey().has_value() != v.want2.ok || (v.want2.ok && (*got.GetFoKey()) != v.want2.v))) {",
		"if ((got.GetFlKey().has_value() != v.want3.ok || (v.want3.ok && (*got.GetFlKey()) != v.want3.v))) {",
		"(got.GetSmallKey().has_value() ? std::to_string(static_cast<long long>((*got.GetSmallKey()))) : std::string(\"none\")).c_str(),",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("k_conformance.gen.cpp lacks:\n%s", want)
		}
	}
	for _, want := range []string{
		"std::optional<int64_t> keyGet_k(std::string_view k) {\n    const int64_t* e = GetK().Find(k);",
		"std::optional<int64_t> keyGet_e(std::string_view k) {\n    const int64_t* e = GetE().Find(k);",
		"std::optional<int64_t> keyGet_boost(std::string_view k_) {\n    const int64_t* e = k().Find(k_);",
		"std::optional<int64_t> keyGet_extra(std::string_view k) {\n    const int64_t* e_ = e().Find(k);",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("k.gen.cpp lacks:\n%s", want)
		}
	}
}

// CONFORMANCE.md §7.2 (DECISIONS 530 (D-INTLOOKUP)): the conformance loop calls the fn under test by its qualified name, so a lookup or translated fn a @cpp(name:) names v, got or e is not hidden by the loop's vector, result or optional local; ext's `e` is compared through its presence, then its value.
func TestLookupsQualifiedCalls(t *testing.T) {
	conf := string(lkFiles(t)["ext/ext_conformance.gen.cpp"])
	want := "const std::optional<int64_t> got = [&]() -> std::optional<int64_t> { const auto& e = ::lk::ext::e(v.n); if (!e) return std::nullopt; return (*e); }();"
	if !strings.Contains(conf, want) {
		t.Errorf("ext_conformance.gen.cpp lacks:\n%s", want)
	}
}

// CODEGEN.md §5.10 (DECISIONS 531 (D-KEYREAD)): a key helper's parameter and element are escaped against every name its accessor, element type and key type write unqualified: ext's enum Kind, named k in C++, is the element type of kinds, so the parameter is k_ (before, `std::string_view k` hid the type in `const std::optional<k>* e`).
func TestLookupsKeyLocalsAgainstTypes(t *testing.T) {
	src := string(lkFiles(t)["ext/ext.gen.cpp"])
	want := "bool keyHas_kinds(std::string_view k_) {\n    const std::optional<k>* e = GetKinds().Find(k_);"
	if !strings.Contains(src, want) {
		t.Errorf("ext.gen.cpp lacks:\n%s", want)
	}
}

// DECISIONS 593, CODEGEN.md §5.10: a lookup over an empty enum has no cell, whatever integers it also takes (wide's five Int(0..=8000), bytes' seven UInt8, huge's and z's integers whose own counts pass the cap, their values left out): it is written with a zero-cell array, constexpr, its empty dimension aborting before any read, an integer's index unsigned, and internal/conform gives it no vectors.
func TestLookupsZeroCell(t *testing.T) {
	files := lkFiles(t)
	header, conf := string(files["k/k.gen.h"]), string(files["k/k_conformance.gen.cpp"])
	for _, fn := range []string{"Wide", "Bytes", "Huge", "Z"} {
		if !strings.Contains(header, "inline constexpr std::array<int64_t, 0> k"+fn+"Cells = {};") {
			t.Errorf("%s is not written with a zero-cell array", fn)
		}
		if strings.Contains(conf, fn+"Vector") {
			t.Errorf("%s has a vector table", fn)
		}
	}
	for _, want := range []string{
		"inline constexpr int64_t Z(int64_t n, Nothing e) {\n    const size_t i0 = static_cast<size_t>(static_cast<uint64_t>(n) - static_cast<uint64_t>(canon::kIntMin));\n    const size_t i1 = static_cast<size_t>(e);\n    if (static_cast<int64_t>(i1) >= 0) std::abort();",
		"inline constexpr int64_t Huge(Nothing e, int64_t n) {\n    const size_t i0 = static_cast<size_t>(e);\n    if (static_cast<int64_t>(i0) >= 0) std::abort();\n    if (n < 0 || n > 100000) { canon::RangeFault(); n = 0; }",
	} {
		if !strings.Contains(header, want) {
			t.Errorf("k.gen.h lacks:\n%s", want)
		}
	}
}

// DECISIONS 594, CONFORMANCE.md §6: whether a lookup gets a conformance test is decided by its vectors alone; internal/conform gives none to one taking a ref or with a result of no §7.2 form (a list), and such a lookup is written all the same, with no vector table.
func TestLookupsWithoutVectors(t *testing.T) {
	t.Parallel()
	b := &board{}
	b.types()
	p := &ir.Package{
		Name: boardPkg, Dir: "demo/board",
		Types:  []ir.Type{b.tone, b.element, b.column, b.point, b.reward, b.status},
		Values: b.values(),
		Fns:    b.packageFns(),
		Emits:  []*ir.Emit{{Target: ir.TargetCpp, Out: "out/", Dir: "demo/board/out", Mode: ir.ModeBaked, Namespace: "demo::board"}},
	}
	bit := tInt
	bit.Range = &types.Bound{HasLo: true, HasHi: true, HiIncluded: true, Hi: types.Limit{I: 1}}
	bits := []value.Value{num(0), num(1)}
	pairOf := lookup("pairOf", "", listOf(tInt), []*ir.Param{{Name: "n", Type: bit}}, list(num(0)), list(num(1)))
	pairOf.Domains = [][]value.Value{bits}
	refOf := lookup("refOf", "", tInt, []*ir.Param{{Name: "s", Type: boardRef("statuses", b.status)}, {Name: "n", Type: bit}}, num(1), num(2), num(3), num(4), num(5), num(6))
	refOf.Domains = [][]value.Value{{key("open"), key("taken"), key("closed")}, bits}
	p.Fns = append(p.Fns, pairOf, refOf)
	var header, conf string
	for _, f := range generate(t, p) {
		switch {
		case strings.HasSuffix(f.Path, ".gen.h"):
			header = string(f.Content)
		case strings.HasSuffix(f.Path, "_conformance.gen.cpp"):
			conf = string(f.Content)
		}
	}
	for _, want := range []string{"PairOf(int64_t n)", "RefOf(StatusId s, int64_t n)"} {
		if !strings.Contains(header, want) {
			t.Errorf("the lookup %s is not written", want)
		}
	}
	if !strings.Contains(conf, "DoubledVector") || strings.Contains(conf, "PairOf") || strings.Contains(conf, "RefOf") {
		t.Errorf("the conformance file is not doubled's alone:\n%s", conf)
	}
}

// CONFORMANCE.md §2.4, §6, CODEGEN.md §5.10 (DECISIONS 296, 531 (D-KEYREAD), 594): c[k] into values of an empty enum, which has no zero, signals E4002 then aborts once a handler returns, as a lookup over an empty enum does; the build writes it and its caller (before, it stopped at "enum member 0", then at "without vectors"); internal/conform gives them no vectors, so the conformance file tests twice alone, and the source compiles and the conformance run passes on every compiler and mode.
func TestLookupsEmptyEnumKeyRead(t *testing.T) {
	t.Parallel()
	files, err := buildFixture(lkAbortSrc, lkBaked)
	if err != nil {
		t.Fatal(err)
	}
	want := "Nothing keyAt_nothings(std::string_view k) {\n    const Nothing* e = GetNothings().Find(k);\n    if (e == nullptr) { canon::KeyNotFound(); std::abort(); }\n    return (*e);\n}"
	if !strings.Contains(string(files["a/a.gen.cpp"]), want) {
		t.Fatalf("a.gen.cpp lacks:\n%s", want)
	}
	header, conf := string(files["a/a.gen.h"]), string(files["a/a_conformance.gen.cpp"])
	for _, want := range []string{"inline Nothing NothingAt(std::string_view s) {", "inline Nothing CallsNothing(std::string_view s) {"} {
		if !strings.Contains(header, want) {
			t.Errorf("a.gen.h lacks %q", want)
		}
	}
	if !strings.Contains(conf, "TwiceVector") || strings.Contains(conf, "NothingAt") || strings.Contains(conf, "CallsNothing") {
		t.Errorf("the conformance file is not twice's alone:\n%s", conf)
	}
	dir, sources := stLayout(t, files, lkAbortMain)
	for _, got := range buildAndRun(t, dir, sources) {
		if got != f32Failures {
			t.Errorf("conformance run: %s", got)
		}
	}
}

// DECISIONS 594, CONFORMANCE.md §6, §7.1: a translated fn without vectors is written, untested, and a package whose fns all lack vectors writes no conformance file nor declares its entry point (before, the fn was malformed IR).
func TestNoVectorsNoConformanceFile(t *testing.T) {
	t.Parallel()
	p := bakedPackage()
	for _, fn := range p.Fns {
		fn.Vectors = nil
	}
	for _, f := range generate(t, p) {
		if strings.HasSuffix(f.Path, "_conformance.gen.cpp") {
			t.Errorf("%s is written", f.Path)
		}
		if strings.HasSuffix(f.Path, ".gen.h") && (!strings.Contains(string(f.Content), "inline int64_t Doubled(Element e, int64_t n) {") || strings.Contains(string(f.Content), "Conformance()")) {
			t.Errorf("%s: doubled is not written, or the entry point is declared", f.Path)
		}
	}
}
