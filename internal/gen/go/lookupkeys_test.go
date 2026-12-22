package gogen_test

import (
	"context"
	"strings"
	"testing"
)

const (
	lookupKeysSrc    = "testdata/lookupkeys/src"
	lookupKeysGolden = "testdata/lookupkeys/golden"
	lookupKeysMod    = "example.com/lookupkeys"
)

// DECISIONS 530, 531: every test block of the fixture passes under the evaluator, so the vectors come from calls that hold.
func TestLookupKeysFixtureTestsPass(t *testing.T) {
	res, err := openProject(t, lookupKeysSrc).Test(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tests) == 0 {
		t.Fatal("the fixture has no test block")
	}
	for _, c := range res.Tests {
		if !c.Passed {
			t.Errorf("test %q of %s fails: %+v", c.Name, c.Package, c.Failures)
		}
	}
}

// DECISIONS 530 (D-INTLOOKUP), 531 (D-KEYREAD), CONFORMANCE.md §2.2-§2.4, §6: the generated module is gofmt- and vet-clean and `go test -race` runs every vector the evaluator computed, the lookups' in-domain cells and their entry checks' codes included, then the wrappers' calls outside the domain and at a missing key.
func TestLookupKeysRuns(t *testing.T) {
	t.Parallel()
	files := projectFiles(t, lookupKeysSrc)
	files["go.mod"] = []byte("module " + lookupKeysMod + "\n\ngo " + goVersion(t) + "\n")
	files["go/a/runs_test.go"] = []byte(strings.NewReplacer("@range", string(eRange), "@width", string(eWidth), "@index", string(eIndex)).Replace(lookupKeysRuns))
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestLookupKeysGolden(t *testing.T) {
	files := projectFiles(t, lookupKeysSrc)
	checkGoldens(t, files, sortedPaths(files), lookupKeysGolden)
}

// DECISIONS 530 (D-INTLOOKUP), 593 (a table of no cell writes every dimension as one), CODEGEN.md §5.10: a package-level lookup takes int64 whatever its sized type, checks its argument (sized type, then range) and reads its cell at x − lo; DECISIONS 531 (D-KEYREAD): one private helper per distinct key read, the entry through the value's accessor.
func TestLookupKeysShapes(t *testing.T) {
	src := string(projectFiles(t, lookupKeysSrc)["go/a/a.gen.go"])
	for _, want := range []string{
		"func UpgradeBonus(upgrade int64) int64", "upgrade_i := rt.CheckIntRange(upgrade, 0, 20)", "return upgradeBonusTable[upgrade_i]",
		"func Shifted(n int64, t Tier) int64", "n_i := rt.CheckIntRange(n, -3, 3) + 3", "shiftedTable[n_i][t.Position()]",
		"func Byte(b int64) bool", "b_i := rt.CheckIntRange(rt.CheckIntWidth(b, 0, 255), 0, 3)", "func Narrow(b int64) float64", "b_i := rt.CheckIntRange(rt.CheckIntWidth(b, -128, 127), -2, 2) + 2",
		"func keyAt_rates_bonus(k string) int64", "return maybeTable[n_i].v, maybeTable[n_i].ok", "e, ok := GetRates().Find(k)", "rt.KeyNotFound()",
		"func keyGet_rates_note_weight(k string) (int64, bool)", "func keyGet_rates_level(k string) (int64, bool)",
		"func keyHas_bonusOf(k string) bool", "GetBonusOf().Get(k)", "func keyAt_byTier(k Tier) int64",
		"if k < -128 || k > 127 {", "func keyHas_opts(k string) bool", "_, ok := GetOpts().Get(k)",
		"n_i := rt.CheckIntRange(n, -9223372036854775808, -9223372036854775806) - (-9223372036854775808)",
		"var ofNothingManyTable = [0][1][1][1][1][1]int64{}", "GetSmalls().Find(int8(k))",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("a.gen.go lacks %q", want)
		}
	}
	if n := strings.Count(src, "func keyAt_rates_bonus("); n != 1 {
		t.Errorf("keyAt_rates_bonus is written %d times, want one", n)
	}
}

// DECISIONS 320, CONFORMANCE.md §2.1 (`ref T` as its key; the 2026-11-23 LK-GO ruling extends it to a lookup's ref fields), CODEGEN.md §5.8: a lookup's ref column reads the key getter its record writes, whether the ref is resolved or not and the record of this package or another; no entry and no unexported key storage is read.
func TestLookupKeysForeignRefColumns(t *testing.T) {
	src := string(projectFiles(t, lookupKeysSrc)["go/a/a_conformance_test.go"])
	for _, want := range []string{
		"got.FrID() != v.want1", "x, ok := got.FoID(); ok != v.want2Ok", "x, ok := got.FlID(); ok != v.want3Ok",
		"got.RID() != v.want1", "x, ok := got.OID(); ok != v.want2Ok", "x, ok := got.LID(); ok != v.want3Ok",
		"got.RateID() != v.want1", "x, ok := got.MaybeID(); ok != v.want2Ok", "x, ok := got.LevelID(); ok != v.want3Ok",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("a_conformance_test.go lacks %q", want)
		}
	}
	for _, bad := range []string{"got.Fr()", "got.Fo()", "got.Fl()", "got.R().", "got.Rate().", "().id"} {
		if strings.Contains(src, bad) {
			t.Errorf("a_conformance_test.go reads an entry: %q", bad)
		}
	}
}

// lookupKeysRuns is the test file of the generated module: its codes are the registry's (DECISIONS 27), put in at its head.
const lookupKeysRuns = `package a

import (
	"testing"

	"example.com/lookupkeys/go/a/rt"
)

const (
	eRangeCode = "@range"
	eWidthCode = "@width"
	eIndexCode = "@index"
)

// failsWith runs f and returns the code of the *rt.EvalError it panicked with.
func failsWith(t *testing.T, f func()) (code string) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*rt.EvalError)
			if !ok {
				panic(r)
			}
			code = e.Code
		}
	}()
	f()
	return ""
}

// CODEGEN.md §5.10, DECISIONS 530: an argument outside the domain is the entry check's code, sized type before range.
func TestEntryChecks(t *testing.T) {
	cases := []struct {
		name string
		call func()
		code string
	}{
		{"range above", func() { UpgradeBonus(21) }, eRangeCode},
		{"range below", func() { UpgradeBonus(-1) }, eRangeCode},
		{"in domain", func() { UpgradeBonus(20) }, ""},
		{"sized type", func() { Byte(256) }, eWidthCode},
		{"sized then range", func() { Narrow(200) }, eWidthCode},
		{"range after sized", func() { Narrow(3) }, eRangeCode},
		{"negative lower bound", func() { Shifted(-4, TierLow) }, eRangeCode},
	}
	for _, c := range cases {
		if got := failsWith(t, c.call); got != c.code {
			t.Errorf("%s: code %q, want %q", c.name, got, c.code)
		}
	}
}

// DECISIONS 531: a missing key of a c[k] read signals the missing-key error; a get and a key test do not fail.
func TestMissingKey(t *testing.T) {
	cases := []struct {
		name string
		call func()
		code string
	}{
		{"table index", func() { Bonus("nope") }, eIndexCode},
		{"map index", func() { Mapped("zz") }, eIndexCode},
		{"keyed list index", func() { ExpAt(9) }, eIndexCode},
		{"sized key out of range", func() { SmallAt(257) }, eIndexCode},
		{"get", func() { BonusOr("nope") }, ""},
		{"has", func() { Has("nope") }, ""},
	}
	for _, c := range cases {
		if got := failsWith(t, c.call); got != c.code {
			t.Errorf("%s: code %q, want %q", c.name, got, c.code)
		}
	}
}
`
