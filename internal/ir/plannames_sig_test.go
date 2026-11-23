package ir_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// sigPlanSource holds package fns and methods with record, optional, list and reserved-name
// parameters and record and optional results whose inputs take their columns' names; no body
// reads a structured parameter (rows builds its record of a scalar one).
const sigPlanSource = `package a

/// A point.
record Point {
  /// Its x.
  x: Int
}

/// A box.
record Box {
  /// Its size.
  size: Int

  /// size, whatever p and k.
  export fn scaled(self, p: Point, k: Int?) -> Int { return size }

  /// size, whatever xs.
  export fn count(self, xs: [Int]) -> Int { return size }
}

/// A pair.
record Pair {
  /// Its first.
  a: Int
  /// Its second, if any.
  b: Int?
}

/// A pair of want1, whatever o and wantOk.
export fn rows(o: Pair, want1: Int, wantOk: Bool) -> Pair { return { a: want1, b: none } }

/// level, whatever wantOk.
export fn maybe(level: Int?, wantOk: Int) -> Int? { return level }

/// n, whatever p.
export fn select(p: Point, n: Int) -> Int { return n }

/// n, whatever p.
export fn delete(p: Point?, n: Int) -> Int { return n }

/// n, whatever level and xs.
export fn bonus(level: Int?, xs: [Float], n: Int) -> Int { return n }

emit go { out: "@features/a", package: "a" }
emit cpp { out: "@features/a", namespace: "a", mode: baked }
emit ts { out: "@features/a/a.ts" }
`

// sigPlan builds sigPlanSource: its package, its fns by name, and its emits by target.
func sigPlan(t *testing.T) (*ir.Package, map[string]*ir.ExportFn, map[ir.Target]*ir.Emit) {
	t.Helper()
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(sigPlanSource))
	w.calls = w.fixtureCalls
	pkgs := w.build(t)
	if len(pkgs) != 1 {
		t.Fatalf("%d packages:\n%s", len(pkgs), w.findings(t))
	}
	p := pkgs[0]
	fns := map[string]*ir.ExportFn{}
	for _, fn := range p.Fns {
		fns[fn.Name] = fn
	}
	for _, ty := range p.Types {
		if r, ok := ty.(*ir.Record); ok {
			for _, m := range r.Methods {
				fns[r.Name+"."+m.Name] = m
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(fns)) {
		if fns[name].Body == nil {
			t.Fatalf("%s is not translated:\n%s", name, w.findings(t))
		}
	}
	emits := map[ir.Target]*ir.Emit{}
	for _, e := range p.Emits {
		emits[e.Target] = e
	}
	return p, fns, emits
}

// TestGoPlanSplitsStructuredFns is CODEGEN.md §3.4, §5.10 and DECISIONS 524 (D-STRUCTPARAM), 525 (D-OPTPARAM): a package fn with a structured parameter has a public function apart from its pure goLowerFirst(name), escaped like a local (`select_`, `delete_`); an optional scalar parameter is `x T, xOk bool` in the pure function and two vector columns; a structured parameter has no column (its reads are), and an optional input declares canonShow.
func TestGoPlanSplitsStructuredFns(t *testing.T) {
	p, fns, emits := sigPlan(t)
	pl := ir.PlanGoNames(p, emits[ir.TargetGo])
	if probs := pl.Problems(); len(probs) > 0 {
		t.Fatalf("problems: %v", probs)
	}
	for _, c := range []struct {
		fn, public, pure string
		paramOKs, fields []string
		paramFieldOKs    []string
	}{
		{"select", "Select", "select_", []string{"", ""}, []string{"", "n"}, []string{"", ""}},
		{"delete", "Delete", "delete_", []string{"", ""}, []string{"", "n"}, []string{"", ""}},
		{"bonus", "Bonus", "Bonus", []string{"levelOk", "", ""}, []string{"level", "xs", "n"}, []string{"levelOk", "", ""}},
		{"Box.scaled", "Scaled", "boxScaled", []string{"", "kOk"}, []string{"size", "", "k"}, []string{"", "kOk"}},
	} {
		g := pl.Pure(fns[c.fn])
		if g == nil {
			t.Fatalf("%s has no Go names", c.fn)
		}
		if g.Public != c.public || g.Pure != c.pure {
			t.Errorf("%s: public %q pure %q, want %q %q", c.fn, g.Public, g.Pure, c.public, c.pure)
		}
		if !slices.Equal(g.ParamOKs, c.paramOKs) || !slices.Equal(g.Fields, c.fields) || !slices.Equal(g.ParamFieldOKs, c.paramFieldOKs) {
			t.Errorf("%s: ParamOKs %q Fields %q ParamFieldOKs %q, want %q %q %q", c.fn, g.ParamOKs, g.Fields, g.ParamFieldOKs, c.paramOKs, c.fields, c.paramFieldOKs)
		}
	}
	pkg := ir.GoScopeNames(pl)["package"]
	for _, name := range []string{"Select", "select_", "Delete", "delete_", "Bonus", "boxScaled", "canonShow"} {
		if !pkg[name] {
			t.Errorf("package scope lacks %s", name)
		}
	}
	if pkg["bonus"] {
		t.Errorf("a fn without a structured parameter got a pure name of its own")
	}
}

// pureNamesSource holds package fns with a structured parameter renamed to each name gen/go's conformance test binds around its call, lowered, and one it does not.
const pureNamesSource = `package a

/// A point.
record Point {
  /// Its x.
  x: Int
}

/// n, whatever p.
@go(name: "V")
export fn pv(p: Point, n: Int) -> Int { return n }

/// n, whatever p.
@go(name: "T")
export fn pt(p: Point, n: Int) -> Int { return n }

/// n, whatever p.
@go(name: "Vectors")
export fn pvectors(p: Point, n: Int) -> Int { return n }

/// n, whatever p.
@go(name: "Testing")
export fn ptesting(p: Point, n: Int) -> Int { return n }

/// n, whatever p.
@go(name: "Got")
export fn pgot(p: Point, n: Int) -> Int { return n }

/// n, whatever p.
@go(name: "Code")
export fn pcode(p: Point, n: Int) -> Int { return n }

/// n, whatever p.
@go(name: "Sum")
export fn psum(p: Point, n: Int) -> Int { return n }

emit go { out: "@features/a", package: "a" }
`

// TestGoPlanEscapesTestBoundPures is CODEGEN.md §3.4, §5.10 and DECISIONS 524 (D-STRUCTPARAM): a split pure equal to a name the Go conformance test binds around its call (`v`, `vectors`, its *testing.T `t`, the `testing` import, `got`, `code`) is escaped with `_`; another keeps goLowerFirst(public).
func TestGoPlanEscapesTestBoundPures(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(pureNamesSource))
	w.calls = w.fixtureCalls
	pkgs := w.build(t)
	if len(pkgs) != 1 {
		t.Fatalf("%d packages:\n%s", len(pkgs), w.findings(t))
	}
	pl := ir.PlanGoNames(pkgs[0], pkgs[0].Emits[0])
	if probs := pl.Problems(); len(probs) > 0 {
		t.Fatalf("problems: %v", probs)
	}
	want := map[string]string{"pv": "v_", "pt": "t_", "pvectors": "vectors_", "ptesting": "testing_", "pgot": "got_", "pcode": "code_", "psum": "sum"}
	for _, fn := range pkgs[0].Fns {
		g := pl.Pure(fn)
		if g == nil {
			t.Fatalf("%s has no Go names:\n%s", fn.Name, w.findings(t))
		}
		if g.Pure != want[fn.Name] {
			t.Errorf("%s: pure %q, want %q", fn.Name, g.Pure, want[fn.Name])
		}
	}
}

// TestGoPlanNamesOptionalLocals is DECISIONS 525 (D-OPTPARAM): an optional `let` (a statement or an expression, judged by its value's type, never its body's) or `var` is two Go locals, its value and its ok, the ok escaped once like any local; a non-optional one has none.
func TestGoPlanNamesOptionalLocals(t *testing.T) {
	optInt := ir.TypeRef{Kind: types.Optional, Elem: &ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}}
	intT := ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	fn := &ir.ExportFn{
		Name: "f", Kind: ir.FnTranslated, Result: intT,
		Params: []*ir.Param{{Name: "x", Type: optInt}, {Name: "n", Type: intT}},
		Body: &ir.Block{T: intT, Stmts: []ir.Stmt{
			&ir.LetStmt{Name: "y", Value: &ir.ParamRef{T: optInt, Index: 0}},
			&ir.VarStmt{Name: "len", T: optInt, Value: &ir.ParamRef{T: optInt, Index: 0}},
			&ir.LetStmt{Name: "m", Value: &ir.ParamRef{T: intT, Index: 1}},
			&ir.ReturnStmt{X: &ir.Let{T: intT, Name: "z", Value: &ir.ParamRef{T: optInt, Index: 0}, Body: &ir.ParamRef{T: intT, Index: 1}}},
		}},
	}
	e := &ir.Emit{Target: ir.TargetGo, Mode: ir.ModeBaked, GoPackage: "a"}
	p := &ir.Package{Name: "a", Fns: []*ir.ExportFn{fn}, Emits: []*ir.Emit{e}}
	g := ir.PlanGoNames(p, e).Pure(fn)
	if g == nil {
		t.Fatal("f has no Go names")
	}
	want := map[string]string{"y": "yOk", "len": "len_Ok", "z": "zOk"}
	if len(g.LocalOKs) != len(want) {
		t.Errorf("LocalOKs %v, want %v", g.LocalOKs, want)
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if g.LocalOKs[name] != want[name] {
			t.Errorf("LocalOKs[%s] = %q, want %q", name, g.LocalOKs[name], want[name])
		}
	}
	if g.Locals["len"] != "len_" || !slices.Equal(g.ParamOKs, []string{"xOk", ""}) {
		t.Errorf("Locals %v ParamOKs %q", g.Locals, g.ParamOKs)
	}
}

// TestCppPlanSplitsStructuredFns is CODEGEN.md §3.4, §5.10 and DECISIONS 524 (D-STRUCTPARAM): a package fn with a structured parameter has its pure function `detail::<fn>`, its Canon name verbatim, escaped (`delete_`); one without keeps its public function as pure; a structured parameter has no vector field; an optional input declares Show.
func TestCppPlanSplitsStructuredFns(t *testing.T) {
	p, fns, emits := sigPlan(t)
	pl := ir.PlanCppNames(p, emits[ir.TargetCpp])
	if probs := pl.Problems(); len(probs) > 0 {
		t.Fatalf("problems: %v", probs)
	}
	for _, c := range []struct{ fn, want string }{{"select", "select"}, {"delete", "delete_"}, {"bonus", ""}} {
		if got := pl.SplitPureName(fns[c.fn]); got != c.want {
			t.Errorf("SplitPureName(%s) = %q, want %q", c.fn, got, c.want)
		}
	}
	scopes := ir.CppScopeNames(pl)
	for _, name := range []string{"select", "delete_", "Box_scaled"} {
		if !scopes["detail"][name] {
			t.Errorf("detail lacks %s", name)
		}
	}
	if !scopes["conformance"]["Show"] {
		t.Errorf("conformance lacks Show for the optional parameters")
	}
	for _, c := range []struct {
		vec    string
		fields []string
	}{{"SelectVector", []string{"code", "n", "want"}}, {"BoxScaledVector", []string{"code", "k", "size", "want"}}} {
		if got := slices.Sorted(maps.Keys(scopes[c.vec])); !slices.Equal(got, c.fields) {
			t.Errorf("%s fields %v, want %v", c.vec, got, c.fields)
		}
	}
}

// TestTSPlanSplitsStructuredFns is CODEGEN.md §5.10 and DECISIONS 524 (D-STRUCTPARAM): a package fn with a structured parameter declares its pure `$<name>` beside its public function; one without declares none.
func TestTSPlanSplitsStructuredFns(t *testing.T) {
	p, _, emits := sigPlan(t)
	module := ir.TSModuleNames(p, emits[ir.TargetTS])
	for _, name := range []string{"select", "$select", "delete_", "$delete_", "bonus"} {
		if !module[name] {
			t.Errorf("module lacks %s", name)
		}
	}
	if module["$bonus"] {
		t.Errorf("a fn without a structured parameter got a pure `$` function")
	}
	if n := ir.TSNameProblems(p, emits[ir.TargetTS]); n > 0 {
		t.Errorf("%d problems", n)
	}
}

// TestGoPlanNamesResultColumns is CONFORMANCE.md §7.2 and DECISIONS 527 (D-RECRESULT), 528 (D-STRUCTVEC): a record result's columns are want1, want2, … in ResultColumns' sequence, an optional field's with its ok; an optional result's presence is wantOk before want; a scalar result keeps want; an input taking a column's name is escaped with `_`, one taking a name no column of its fn holds is not.
func TestGoPlanNamesResultColumns(t *testing.T) {
	p, fns, emits := sigPlan(t)
	pl := ir.PlanGoNames(p, emits[ir.TargetGo])
	if probs := pl.Problems(); len(probs) > 0 {
		t.Fatalf("problems: %v", probs)
	}
	for _, c := range []struct {
		fn                    string
		wants, wantOKs, field []string
	}{
		{"rows", []string{"want1", "want2"}, []string{"", "want2Ok"}, []string{"", "want1_", "wantOk"}},
		{"maybe", []string{"wantOk", "want"}, []string{"", ""}, []string{"level", "wantOk_"}},
		{"bonus", []string{"want"}, []string{""}, []string{"level", "xs", "n"}},
	} {
		g := pl.Pure(fns[c.fn])
		if !slices.Equal(g.Wants, c.wants) || !slices.Equal(g.WantOKs, c.wantOKs) || !slices.Equal(g.Fields, c.field) {
			t.Errorf("%s: Wants %q WantOKs %q Fields %q, want %q %q %q", c.fn, g.Wants, g.WantOKs, g.Fields, c.wants, c.wantOKs, c.field)
		}
	}
	vectors := ir.GoScopeNames(pl)
	for _, c := range []struct{ scope, names string }{
		{"TestRowsConformance vectors", "code want1 want1_ want2 want2Ok wantOk"},
		{"TestMaybeConformance vectors", "code level levelOk want wantOk wantOk_"},
	} {
		if got := strings.Join(slices.Sorted(maps.Keys(vectors[c.scope])), " "); got != c.names {
			t.Errorf("%s: %s, want %s", c.scope, got, c.names)
		}
	}
}

// TestCppPlanNamesResultColumns is CONFORMANCE.md §7.2 and DECISIONS 527 (D-RECRESULT), 528 (D-STRUCTVEC): the C++ vector struct holds each result column (an optional field one member) and the code, an input taking a column's name escaped with `_`; each list input has its pool k<Fn><Input>Pool, <Fn> the table's stem, the owner's included.
func TestCppPlanNamesResultColumns(t *testing.T) {
	p, fns, emits := sigPlan(t)
	pl := ir.PlanCppNames(p, emits[ir.TargetCpp])
	if probs := pl.Problems(); len(probs) > 0 {
		t.Fatalf("problems: %v", probs)
	}
	scopes := ir.CppScopeNames(pl)
	for _, c := range []struct{ scope, names string }{
		{"RowsVector", "code want1 want1_ want2 wantOk"},
		{"MaybeVector", "code level want wantOk wantOk_"},
		{"BoxCountVector", "code size want xs"},
	} {
		if got := strings.Join(slices.Sorted(maps.Keys(scopes[c.scope])), " "); got != c.names {
			t.Errorf("%s: %s, want %s", c.scope, got, c.names)
		}
	}
	for _, c := range []struct{ owner, fn, field, want string }{{"Box", "Box.count", "xs", "kBoxCountXsPool"}, {"", "bonus", "xs", "kBonusXsPool"}} {
		if got := pl.Pool(c.owner, fns[c.fn], c.field); got != c.want || !scopes["conformance"][got] {
			t.Errorf("Pool(%s, %s) = %q (declared %v), want %q", c.owner, c.fn, got, scopes["conformance"][got], c.want)
		}
	}
}

// TestGoConformanceImportsFollowColumns is CONFORMANCE.md §7.2 and DECISIONS 527 (D-RECRESULT), 528 (D-STRUCTVEC): the Go conformance file imports what its result columns write, another package's enum of a returned record's field and math for a Float field, though no input and no scalar result asks for them.
func TestGoConformanceImportsFollowColumns(t *testing.T) {
	w := newWorld(t)
	w.add(t, "b/b.canon", []byte("package b\n\n/// A grade.\nenum Grade { low, high }\n\nemit go { out: \"@features/b\", package: \"b\" }\n"))
	w.add(t, "a/a.canon", []byte("package a\n\nimport b { Grade }\n\n/// A score.\nrecord HF {\n  /// Its grade.\n  k: Grade\n  /// Its weight.\n  f: Float\n}\n\n/// h, whatever on.\nexport fn hf(h: HF, on: Bool) -> HF { return h }\n\nemit go { out: \"@features/a\", package: \"a\" }\n"))
	w.calls = w.fixtureCalls
	for _, p := range w.build(t) {
		if p.Name != "a" {
			continue
		}
		imports := ir.GoScopeNames(ir.PlanGoNames(p, p.Emits[0]))["conformance imports"]
		for _, name := range []string{"b", "math"} {
			if !imports[name] {
				t.Errorf("conformance imports %v lack %s:\n%s", slices.Sorted(maps.Keys(imports)), name, w.findings(t))
			}
		}
	}
}
