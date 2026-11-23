package ir_test

import (
	"maps"
	"slices"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
)

const bigintFnSrc = `package a

/// A holder.
record Holder {
  /// Its count.
  n: Int

  /// Its count, in bigints.
  @ts(bigint)
  export fn total(self) -> Int { return n * 1000 + 993 }
}

/// The holder.
let h: Holder = { n: 9_007_199_254_740 }

/// Big.
@ts(bigint)
export fn big() -> Int { return 9_007_199_254_740_993 }

/// Big, by a Bool.
@ts(bigint)
export fn pick(b: Bool) -> Int { return if b { 9_007_199_254_740_993 } else { 0 } }

/// Plain.
export fn plain() -> Int { return 9_007_199_254_740_993 }

/// A record of a bigint fn: its field is a bigint only by its own annotation.
@ts(bigint)
export fn held() -> Holder { return { n: 9_007_199_254_740_993 } }

/// Translated.
@ts(bigint)
export fn add(x: Int) -> Int { return x + 1 }

emit ts { out: "out/a.ts" }
`

// CODEGEN.md §4.1 (DECISIONS 540 (D-TSBIGFN), 581): @ts(bigint) on an export fn sets ExportFn.BigInt, whatever its kind, and its own stored results and lookup cells are bigints, with no E8101; a plain fn's result and a field a bigint fn's record result holds are still E8101.
func TestExportFnBigInt(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(bigintFnSrc))
	w.add(t, "a.h.json", []byte(`{"n": 9007199254740}`))
	for name, calls := range map[string]string{ //canon:unordered fixture files, each its own
		"total": `{"": 9007199254740993}`, "big": `{"": 9007199254740993}`, "pick": `{"true": 9007199254740993, "false": 0}`,
		"plain": `{"": 9007199254740993}`, "held": `{"": {"n": 9007199254740993}}`,
	} {
		w.add(t, "a."+name+".calls.json", []byte(calls))
	}
	w.calls = w.fixtureCalls
	fns := map[string]*ir.ExportFn{}
	for _, p := range w.build(t) {
		for _, fn := range exportFns(p) {
			fns[fn.Name] = fn
		}
	}
	want := map[string]bool{"total": true, "big": true, "pick": true, "plain": false, "held": true, "add": true}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if fn := fns[name]; fn == nil || fn.BigInt != want[name] {
			t.Errorf("%s: BigInt is not %v (fn %v)", name, want[name], fn)
		}
	}
	if got, lines := codeLines(w, diag.E8101.Def().Code), []int{25, 29}; !slices.Equal(got, lines) {
		t.Errorf("%s on lines %v, want %v (plain's result, held's field):\n%s", diag.E8101.Def().Code, got, lines, w.findings(t))
	}
}

// CONFORMANCE.md §4 (DECISIONS 541 (D-TSLIT)): an unsafe Int literal of a translated body is E8101 only in a package with a ts emit; without one, the same bodies translate with no finding.
func TestTSLiteralNeedsTSEmit(t *testing.T) {
	src := `package a

/// An operand.
export fn operand(x: Int) -> Int { return x + 9007199254740993 }

/// The bounds of a loop.
export fn bounds(x: Int) -> Int {
  var t = x
  for i in 9007199254740993..9007199254740995 {
    t += 1
  }
  return t
}

emit go { out: "@features/a", package: "a" }
`
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(src))
	for _, p := range w.build(t) {
		for _, fn := range p.Fns {
			if fn.Body == nil {
				t.Errorf("%s has no body", fn.Name)
			}
		}
	}
	if got := codeLines(w, diag.E8101.Def().Code); len(got) != 0 {
		t.Errorf("%s on lines %v without a ts emit:\n%s", diag.E8101.Def().Code, got, w.findings(t))
	}
}

// DECISIONS 595, 540 (D-TSBIGFN): in a fn with @ts(bigint), the uses findings/E9006_13 refuses elsewhere (a copy, a record literal's store, key reads through and into @ts(bigint) fields) translate: each such fn gets a body.
func TestBigintFnUsesTranslate(t *testing.T) {
	ar, err := txtar.ParseFile("testdata/findings/E9006_13.txtar")
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld(t)
	for _, f := range ar.Files {
		if f.Name != findingsFile {
			w.add(t, f.Name, f.Data)
		}
	}
	bodies := map[string]bool{}
	for _, p := range w.build(t) {
		for _, fn := range exportFns(p) {
			bodies[fn.Name] = fn.Body != nil
		}
	}
	for _, name := range []string{"mineBig", "copyBig", "makeBig", "byKeyBig"} {
		if !bodies[name] {
			t.Errorf("%s has no body:\n%s", name, w.findings(t))
		}
	}
}

// codeLines are the lines of every finding of code, in report order.
func codeLines(w *world, code diag.Code) []int {
	var out []int
	for _, name := range slices.Sorted(maps.Keys(w.bags)) {
		for _, f := range w.bags[name].Findings() {
			if f.Code == code {
				out = append(out, w.fs.Locate(f.Span).Line)
			}
		}
	}
	return out
}
