package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// TestPublicApart is CODEGEN.md §5.10 and DECISIONS 644 (D-FNRESULT): a fn has a public function apart from its pure one when it takes a structured parameter, or when its result, unwrapped from an optional, is a sized integer or a Duration; an Int, a Float, a String, a ref or a record result keeps them one.
func TestPublicApart(t *testing.T) {
	sized := func(bits int, signed bool) ir.TypeRef { return ir.TypeRef{Kind: types.Int, Bits: bits, Signed: signed} }
	opt := func(t ir.TypeRef) ir.TypeRef { return ir.TypeRef{Kind: types.Optional, Elem: &t} }
	intT := sized(64, true)
	point := ir.TypeRef{Kind: types.Record}
	for _, c := range []struct {
		name   string
		params []ir.TypeRef
		result ir.TypeRef
		want   bool
	}{
		{"structured parameter", []ir.TypeRef{point, intT}, intT, true},
		{"optional record parameter", []ir.TypeRef{opt(point)}, intT, true},
		{"UInt8", []ir.TypeRef{intT}, sized(8, false), true},
		{"Int8?", []ir.TypeRef{intT}, opt(sized(8, true)), true},
		{"Int32", []ir.TypeRef{intT}, sized(32, true), true},
		{"UInt64", []ir.TypeRef{intT}, sized(64, false), true},
		{"Duration", []ir.TypeRef{intT}, ir.TypeRef{Kind: types.Duration}, true},
		{"Duration?", []ir.TypeRef{intT}, opt(ir.TypeRef{Kind: types.Duration}), true},
		{"Int", []ir.TypeRef{intT}, intT, false},
		{"Int?", []ir.TypeRef{intT}, opt(intT), false},
		{"Float", []ir.TypeRef{intT}, ir.TypeRef{Kind: types.Float, Bits: 64}, false},
		{"String", []ir.TypeRef{intT}, ir.TypeRef{Kind: types.String}, false},
		{"ref", []ir.TypeRef{intT}, ir.TypeRef{Kind: types.Ref}, false},
		{"record", []ir.TypeRef{intT}, point, false},
		{"sized parameter, Int result", []ir.TypeRef{sized(8, false)}, intT, false},
	} {
		fn := &ir.ExportFn{Name: "f", Kind: ir.FnTranslated, Result: c.result}
		for _, p := range c.params {
			fn.Params = append(fn.Params, &ir.Param{Name: "x", Type: p})
		}
		if got := ir.PublicApart(fn); got != c.want {
			t.Errorf("%s: PublicApart = %v, want %v", c.name, got, c.want)
		}
	}
}

// fnResultSource holds a lookup f and a translated g of one signature on both sides of types.MaxLookupCells, a translated h with an optional Duration result, e with an Int one, r with a refined sized result, s with an aliased one and n with a refined Int one.
const fnResultSource = `package a

/// A small number.
type Small = UInt8

/// Seven, over a lookup's domain.
export fn f(x: Int(0..=8191)) -> UInt8 { return 7 }

/// Seven, over one cell more.
export fn g(x: Int(0..=8192)) -> UInt8 { return 7 }

/// d, whatever x.
export fn h(x: Int, d: Duration?) -> Duration? { return d }

/// x.
export fn e(x: Int) -> Int { return x }

/// Three, a refined UInt8.
export fn r(x: Int) -> UInt8(0..=5) { return 3 }

/// Three, a Small.
export fn s(x: Int) -> Small { return 3 }

/// Three, a refined Int.
export fn n(x: Int) -> Int(0..=9) { return 3 }

emit go { out: "@features/a", package: "a" }
emit cpp { out: "@features/a", namespace: "a", mode: baked }
emit ts { out: "@features/a/a.ts" }
`

// fnResultPlan builds fnResultSource: its package, its fns by name, and its emits by target.
func fnResultPlan(t *testing.T) (*ir.Package, map[string]*ir.ExportFn, map[ir.Target]*ir.Emit) {
	t.Helper()
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(fnResultSource))
	w.calls = w.fixtureCalls
	pkgs := w.build(t)
	if len(pkgs) != 1 {
		t.Fatalf("%d packages:\n%s", len(pkgs), w.findings(t))
	}
	fns := map[string]*ir.ExportFn{}
	for _, fn := range pkgs[0].Fns {
		fns[fn.Name] = fn
	}
	if fns["f"] == nil || fns["f"].Kind != ir.FnLookup {
		t.Fatalf("f is not a lookup:\n%s", w.findings(t))
	}
	for _, name := range []string{"g", "h", "e", "r", "s", "n"} {
		if fns[name] == nil || fns[name].Body == nil {
			t.Fatalf("%s is not translated:\n%s", name, w.findings(t))
		}
	}
	emits := map[ir.Target]*ir.Emit{}
	for _, e := range pkgs[0].Emits {
		emits[e.Target] = e
	}
	return pkgs[0], fns, emits
}

// TestGoPlanSplitsSizedResults is CODEGEN.md §5.10 and DECISIONS 644 (D-FNRESULT): a translated package fn whose result is a sized integer (refined or named through an alias included) or an optional Duration has a public function apart from its pure goLowerFirst(public), both in the package scope; one with an Int result, refined or not, stays one function; the lookup over one cell fewer has no pure names.
func TestGoPlanSplitsSizedResults(t *testing.T) {
	p, fns, emits := fnResultPlan(t)
	pl := ir.PlanGoNames(p, emits[ir.TargetGo])
	if probs := pl.Problems(); len(probs) > 0 {
		t.Fatalf("problems: %v", probs)
	}
	if pl.Pure(fns["f"]) != nil {
		t.Errorf("the lookup f got pure names")
	}
	for _, c := range []struct{ fn, public, pure string }{{"g", "G", "g"}, {"h", "H", "h"}, {"e", "E", "E"}, {"r", "R", "r"}, {"s", "S", "s"}, {"n", "N", "N"}} {
		g := pl.Pure(fns[c.fn])
		if g == nil {
			t.Fatalf("%s has no Go names", c.fn)
		}
		if g.Public != c.public || g.Pure != c.pure {
			t.Errorf("%s: public %q pure %q, want %q %q", c.fn, g.Public, g.Pure, c.public, c.pure)
		}
	}
	pkg := ir.GoScopeNames(pl)["package"]
	for _, name := range []string{"F", "G", "g", "H", "h", "E", "R", "r", "S", "s", "N"} {
		if !pkg[name] {
			t.Errorf("package scope lacks %s", name)
		}
	}
	for _, name := range []string{"f", "e", "n"} {
		if pkg[name] {
			t.Errorf("package scope holds %s, a pure no split asked for", name)
		}
	}
}

// TestCppPlanSplitsSizedResults is CODEGEN.md §3.4, §5.10 and DECISIONS 644 (D-FNRESULT): a translated package fn whose result is a sized integer (refined or named through an alias included) or an optional Duration has its pure function `detail::<fn>`; the lookup f and the Int-result e and n have none.
func TestCppPlanSplitsSizedResults(t *testing.T) {
	p, fns, emits := fnResultPlan(t)
	pl := ir.PlanCppNames(p, emits[ir.TargetCpp])
	if probs := pl.Problems(); len(probs) > 0 {
		t.Fatalf("problems: %v", probs)
	}
	for _, c := range []struct{ fn, want string }{{"f", ""}, {"g", "g"}, {"h", "h"}, {"e", ""}, {"r", "r"}, {"s", "s"}, {"n", ""}} {
		if got := pl.SplitPureName(fns[c.fn]); got != c.want {
			t.Errorf("SplitPureName(%s) = %q, want %q", c.fn, got, c.want)
		}
	}
	detail := ir.CppScopeNames(pl)["detail"]
	for _, name := range []string{"g", "h", "r", "s"} {
		if !detail[name] {
			t.Errorf("detail lacks %s", name)
		}
	}
	for _, name := range []string{"f", "e", "n"} {
		if detail[name] {
			t.Errorf("detail holds %s, a pure no split asked for", name)
		}
	}
}

// TestTSPlanKeepsSizedResultsWhole is CODEGEN.md §5.10 and DECISIONS 644 (D-FNRESULT), "TypeScript is unchanged": a package fn with a sized-integer or Duration result keeps its public function as its pure one, no `$` function beside it. A pin: it fails when the TypeScript plan splits on PublicApart instead of HasStructured.
func TestTSPlanKeepsSizedResultsWhole(t *testing.T) {
	p, _, emits := fnResultPlan(t)
	module := ir.TSModuleNames(p, emits[ir.TargetTS])
	for _, name := range []string{"g", "h", "r", "s"} {
		if !module[name] {
			t.Errorf("module lacks %s", name)
		}
		if module["$"+name] {
			t.Errorf("%s got a pure `$` function", name)
		}
	}
	if n := ir.TSNameProblems(p, emits[ir.TargetTS]); n > 0 {
		t.Errorf("%d problems", n)
	}
}

// TestGoPlanImportsSplitDurations is CODEGEN.md §2.8, §5.10 and DECISIONS 524 (D-STRUCTPARAM), 644 (D-FNRESULT): the Go plan's imports hold time for what a split package fn's public function converts, a Duration or Duration? result and a structured fn's Duration parameter, and rt for its rt.DurationFromMs; a package fn left whole takes and returns milliseconds, so imports no time.
func TestGoPlanImportsSplitDurations(t *testing.T) {
	for _, c := range []struct {
		name, fns string
		time      bool
	}{
		{"Duration result", "/// d.\nexport fn wait(d: Duration) -> Duration { return d }", true},
		{"Duration? result", "/// d.\nexport fn maybe(d: Duration?) -> Duration? { return d }", true},
		{"structured, Duration parameter", "/// A point.\nrecord P {\n  /// Its x.\n  x: Int\n}\n\n/// x.\nexport fn at(p: P, d: Duration) -> Int { return p.x }", true},
		{"whole, Duration parameter", "/// Zero.\nexport fn ms(d: Duration) -> Int { return 0 }", false},
	} {
		w := newWorld(t)
		w.add(t, "a/a.canon", []byte("package a\n\n"+c.fns+"\n\nemit go { out: \"@features/a\", package: \"a\" }\n"))
		w.calls = w.fixtureCalls
		pkgs := w.build(t)
		if len(pkgs) != 1 || len(pkgs[0].Fns) != 1 || pkgs[0].Fns[0].Body == nil {
			t.Fatalf("%s: not one translated fn:\n%s", c.name, w.findings(t))
		}
		pl := ir.PlanGoNames(pkgs[0], pkgs[0].Emits[0])
		if probs := pl.Problems(); len(probs) > 0 {
			t.Fatalf("%s: problems: %v", c.name, probs)
		}
		pkg := ir.GoScopeNames(pl)["package"]
		if pkg["time"] != c.time {
			t.Errorf("%s: time imported %v, want %v", c.name, pkg["time"], c.time)
		}
		if c.time && !pkg[ir.GoRT] {
			t.Errorf("%s: rt not imported", c.name)
		}
	}
}
