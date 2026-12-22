package gogen_test

import (
	"context"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

var (
	eIndex = diag.E4002.Def().Code
	eFloat = diag.E4104.Def().Code
)

const (
	structuredSrc    = "testdata/structured/src"
	structuredGolden = "testdata/structured/golden"
	structuredMod    = "example.com/structured"
)

// DECISIONS 524-528: every test block of the structured fixture passes under the evaluator, so the vectors come from calls that hold.
func TestStructuredFixtureTestsPass(t *testing.T) {
	res, err := openProject(t, structuredSrc).Test(context.Background(), nil, nil)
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

// DECISIONS 524-528, CONFORMANCE.md §1, §3, §5, §7.2: the generated module is gofmt- and vet-clean and `go test -race` runs every vector the evaluator computed (a structured parameter's reads, every optional and list candidate, each record result column by column), then the public functions on records built through their hooks.
func TestStructuredRuns(t *testing.T) {
	t.Parallel()
	files := projectFiles(t, structuredSrc)
	files["go.mod"] = []byte("module " + structuredMod + "\n\ngo " + goVersion(t) + "\n")
	files["go/a/wrappers_test.go"] = wrapperFile(structuredMod)
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestStructuredGolden(t *testing.T) {
	files := projectFiles(t, structuredSrc)
	checkGoldens(t, files, sortedPaths(files), structuredGolden)
}

// DECISIONS 524-527 (D-STRUCTPARAM, D-OPTPARAM, D-LISTPARAM, D-RECRESULT), CODEGEN.md §5.10: the public signatures (a record `*R`, an optional scalar `x T, xOk bool`, a list `rt.List[T]`, a variant `*V`, a record result `*R`, an optional scalar result `(T, bool)`), the pure functions without their structured parameters, the list helpers and the hooks that build every record result; DECISIONS 320: an optional let, var, if, match or `??` read only for its presence discards its unread value.
func TestStructuredShapes(t *testing.T) {
	src := string(projectFiles(t, structuredSrc)["go/a/a.gen.go"])
	for _, want := range []string{
		"func Power(i *Item, n int64) int64", "func power(i_stats_atk int64, i_bonus_atk int64, i_bonus_atkOk bool, i_heavy int64, n int64) int64",
		"func Far(s *b.Spot, j *Item, n int64) int64", "func Side(v *Shape, n int64) int64", "func Present(q *Stats, n int64) int64",
		"func present(q bool, q_atk int64, q_atkOk bool, n int64) int64", "func Pick(x int64, xOk bool, n int64) (int64, bool)",
		"func Sizes(xs rt.List[int64], h *Item, n int64) int64", "func (self *Item) Shown(level int64) *View", "func Maybe(i *Item, n int64) *Stats",
		"func Spot(n int64) *b.Spot", "func Half(n int64) (float32, bool)", "func (self *Bag) CountAt(i int64) int64",
		"rt.Index(xs, -1)", "int64(xs.Len())", "for x1 := range h_counts.All()", "b.Make_Spot(t1, t2, t3)", "return &r", "x1, ok2 := v.AsBox()",
		"case tOk && (t == ToneSoft):", "case !t3:", "if i_bonus {",
		"s, sOk = t1, t2\n\t_ = s\n", "t, tOk = t1, t2\n\t_ = t\n", "}\n\t_ = t1\n\treturn t2\n", "}\n\t_ = t3\n\treturn t4\n", "}\n\t_ = t3\n\tif !t4 {",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("a.gen.go lacks %q", want)
		}
	}
	for _, bad := range []string{"func power(i *Item", "func far(s *b.Spot", "!!"} {
		if strings.Contains(src, bad) {
			t.Errorf("a.gen.go has %q", bad)
		}
	}
}

// DECISIONS 528 (D-STRUCTVEC), CONFORMANCE.md §7.2: a conformance file never constructs an input record, passes a structured parameter's reads as scalar columns, a list as rt.MakeList, an optional as its value and presence, and compares a record result column by column, floats by their bits.
func TestStructuredConformanceColumns(t *testing.T) {
	conf := string(projectFiles(t, structuredSrc)["go/a/a_conformance_test.go"])
	if strings.Contains(conf, "Make_") {
		t.Error("the conformance file constructs a record")
	}
	for _, want := range []string{
		"rt.MakeList([]int8{1, 2})", `strings.Join(s, ", ")`, `fmt.Sprintf("%d", e)`, "bonus_atkOk   bool", "want7Ok       bool", "(got.Bonus() != nil) != v.want3",
		"math.Float32bits(got.Stats().Speed()) != math.Float32bits(v.want2)", "if x, ok := got.Level(); ok != v.want7Ok || ok && x != v.want7 {",
		"if got.Bonus() != nil {", "wantOk          bool", "(got != nil) != v.wantOk", `"` + string(eIndex) + `"`, `"` + string(eRange) + `"`, "fails with %q, canon says %q",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("the conformance file lacks %q", want)
		}
	}
}
