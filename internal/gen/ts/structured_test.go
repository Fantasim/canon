package tsgen_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	structuredCase = "structured"
	listCode       = "xs = xs.map(canonInt);"
)

// structuredFiles are the generated module and conformance file of the fixture, the directory written and every path.
func structuredFiles(t *testing.T) float32Files {
	t.Helper()
	f := float32Files{root: t.TempDir()}
	f.paths = writeOutputs(t, f.root, rangeWorld(t, structuredCase).generate(t))
	for _, p := range f.paths {
		switch {
		case strings.HasSuffix(filepath.ToSlash(p), conformanceSuffix):
			f.conformance = readFile(t, p)
		case strings.HasSuffix(filepath.ToSlash(p), moduleSuffix):
			f.module = readFile(t, p)
		}
	}
	return f
}

// structuredLine is a line the generated module holds, by the rule that writes it.
type structuredLine struct{ rule, line string }

// structuredLines are the generated forms of structured parameters, optionals, lists and record results (CONFORMANCE.md §2.3-§2.6, CODEGEN.md §5.10).
var structuredLines = []structuredLine{
	{"DECISIONS 524 (D-STRUCTPARAM): a record parameter is passed whole, its reads pass to the pure function", "return $power(i.stats.atk, i.bonus?.atk ?? null, i.heavy, n);"},
	{"DECISIONS 524: a record parameter's type is the record", "export function power(i: Item, n: number): number {"},
	{"DECISIONS 524: a foreign record is read through its properties", "return $far(s.x, n);"},
	{"DECISIONS 524: a variant parameter is its kind and its case fields, null when the case does not hold", `return $side(v.kind, v.kind === "box" ? v.side : null, n);`},
	{"DECISIONS 524: a case field read of self", `return $itemSided(self.shape.kind, self.shape.kind === "box" ? self.shape.side : null, n);`},
	{"DECISIONS 525 (D-OPTPARAM): an optional record parameter is its presence, then its fields through ?.", "return $opt(q !== null, q?.atk ?? null, n);"},
	{"DECISIONS 525: a presence through an optional step is false when the step is none", "return $deepest((i.deep?.inner ?? null) !== null,"},
	{"DECISIONS 525: a presence read of an optional record of self", "return $itemProbe(self.bonus !== null, self.bonus?.atk ?? null, self.note, n);"},
	{"DECISIONS 525: an optional scalar is checked on entry only when present, width then range", "x = x === null ? null : canonCheckWidth(x, -128, 127);"},
	{"DECISIONS 525: an optional scalar's range", "y = y === null ? null : canonCheckRange(y, 0, 9);"},
	{"DECISIONS 525: an optional Bool is an absence test then an if", "  if (b$ === null) {\n    return 2;\n  } else if (b$!) {"},
	{"DECISIONS 653 (CODEGEN.md §5.10): none and false share an arm, the presence test joined to the value", "  if (o !== null && o) {\n    return canonAdd(n, 1);"},
	{"DECISIONS 653 (CODEGEN.md §5.10): none and true share an arm, the presence test joined to the value", "  if (o === null || o) {\n    return n;"},
	{"DECISIONS 653 (CODEGEN.md §5.10): a scrutinee bound for its faults alone is marked read, then the one arm", "  const opt1 = canonDiv(x, y) > 0;\n  void opt1;\n  return canonAdd(x, 1);"},
	{"DECISIONS 653: inside an expression, the arrow function's parameter, which noUnusedLocals does not judge", "return canonAdd(1, ((opt1: boolean): number => x)(canonDiv(x, y) > 0));"},
	{"DECISIONS 525 (CODEGEN.md §5.10): a match on an optional enum tests presence first, the none arm before the switch", "if (t === null) {\n    return canonAdd(a, 20);\n  } else {\n    switch (t as Tone) {"},
	{"DECISIONS 525: a match on a call's optional binds it once", "const $1m = toneOf(n);\n  if ($1m === null) {\n    return 2;"},
	{"DECISIONS 525 (CODEGEN.md §5.10): a call's bound value is typed as its element once present, its switch subject left bare", "  } else {\n    switch ($1m) {"},
	{"CODEGEN.md §5.10: a var given a member is narrowed by TypeScript, so its switch subject is widened", "if (z === null) {\n    return n;\n  } else {\n    switch (z as Tone) {"},
	{"CODEGEN.md §5.10: a let of a member is widened as the switch subject", "if (y === null) {\n    return 2;\n  } else {\n    switch (y as Tone) {"},
	{"CODEGEN.md §5.10: a match nested in an arm of a match on the same value widens its subject again", "      case \"soft\": {\n        if (t === null) {\n          return n;\n        } else {\n          switch (t as Tone) {"},
	{"DECISIONS 524: a presence read through a case step is false where the case does not hold", `$boxed(v.kind, v.kind === "box" ? v.extra !== null : false,`},
	{"DECISIONS 525: a match expression on an optional enum", `(($1m: Tone | null): number => { if ($1m === null) { return 2; } switch ($1m) { case "soft": return 1; default: return 3; } })(i_deep_tone)`},
	{"DECISIONS 525: a Let in expression position is an arrow function called with the value", "const hi = ((opt1: boolean | null): number => (opt1 === null) ? n : (opt1! ? 1 : 2))(sign(n));"},
	{"DECISIONS 525: a width change of an optional converts its present value", "return wider((x === null) ? null : x!, n);"},
	{"DECISIONS 525: an optional result is checked when present", "return canonCheckWidth(n, -128, 127);"},
	{"DECISIONS 525: an optional passed back is checked when present", "return x === null ? null : canonCheckWidth(x, -128, 127);"},
	{"DECISIONS 526 (D-LISTPARAM): each element is representable first", listCode},
	{"DECISIONS 526: then each element is stored at its type", "xs = xs.map(($0e) => canonCheckWidth($0e, -128, 127));"},
	{"DECISIONS 526: then the element count is checked", "canonCheckRange(xs.length, -9223372036854776000, 9);"},
	{"DECISIONS 526: a list read is representable on entry", "h_bag_counts = h_bag_counts.map(canonInt);"},
	{"DECISIONS 526: a Float32 list's elements are rounded on entry", "ws = ws.map(canonFround);"},
	{"DECISIONS 526: xs[i] is canonAt, xs.len() the length", "return canonAdd(canonAdd(canonAdd(xs.length, h_bag_counts.length), canonAt(xs, -1)), n);"},
	{"DECISIONS 526: for x in xs is for of", "for (const x of xs) {"},
	{"DECISIONS 526: a binder nothing reads is marked read", "for (const $1i of ts) {\n    void $1i;"},
	{"DECISIONS 527 (D-RECRESULT): a record result is frozen, each field stored as it is written", "return canonFreeze<View>({ level: null, stats: canonFreeze<Stats>({ speed: canonF32(canonF(x * 2)), atk: canonCheckRange(canonCheckWidth(n, -32768, 32767), 0, 100) }), label: \"x\", bonus: null, tone: \"soft\", score: null });"},
	{"DECISIONS 527: a copied path is every field in order, an optional sub-record on its presence", "bonus: i_bonus ? canonFreeze<Stats>({ atk: i_bonus_atk!, speed: i_bonus_speed! }) : null"},
	{"DECISIONS 527: an optional field given an optional parameter is checked when present", "score: o === null ? null : canonCheckRange(o, 0, 99)"},
	{"DECISIONS 527: an optional field given an optional call is bound once, then checked when present", "score: (($0v: number | null): number | null => $0v === null ? null : canonCheckRange($0v, 0, 99))(pick(o, 1))"},
	{"DECISIONS 527: a foreign record result is built under its package", `return canonFreeze<b.Spot>({ x: canonAdd(s_x, n), tag: "t" });`},
	{"DECISIONS 527: an optional record result is none or the record", "if (n > 1) {\n    return null;\n  }"},
}

// structuredRows are rows the conformance file holds, by function: the columns of a record result and of an optional one, and the lists and the none of the inputs (DECISIONS 528 (D-STRUCTVEC), CONFORMANCE.md §7.2).
var structuredRows = []float32Row{
	{"DECISIONS 528: a record result is one column per scalar field, an optional sub-record its presence first", "Item.shown", `[1, 1, false, null, null, 2, 1, 1, false, 0, 0, "plain", 2, "soft", null, ""]`},
	{"DECISIONS 528: a present sub-record holds its fields", "Item.shown", `[2, 0.5, true, 1, 1, 3, 2, 0.5, true, 1, 1, "plain", 3, "soft", null, ""]`},
	{"DECISIONS 528: an error expects placeholders", "Item.shown", `[1, 1, false, null, null, -9223372036854776000, 0, 0, false, 0, 0, "", null, undefined, null, "@SAFE@"]`},
	{"DECISIONS 528: an optional result is its presence then its value", "pick", `[null, 1, true, 1, ""]`},
	{"DECISIONS 528: an absent optional result", "pick", `[null, -1, false, 0, ""]`},
	{"DECISIONS 528: a list input is an array", "sizes", `[[1, 2], [1, 2, 3], 1, 9, ""]`},
	{"DECISIONS 526 (D-LISTPARAM): an index on an empty list is a runtime error", "sizes", `[[1, 2], [], 1, 0, "@INDEX@"]`},
	{"DECISIONS 525 (D-OPTPARAM): an optional input is its value or null", "narrowed", `[null, 1, 1, ""]`},
}

// DECISIONS 524 (D-STRUCTPARAM), 525 (D-OPTPARAM), 526 (D-LISTPARAM), 527 (D-RECRESULT), 528 (D-STRUCTVEC), CONFORMANCE.md §2.3-§2.6, §7.2: the fixture's generated code holds each form, and its vectors hold the columns and the lists.
func TestStructuredGenerated(t *testing.T) {
	out := structuredFiles(t)
	for _, c := range structuredLines {
		if !strings.Contains(out.module, c.line) {
			t.Errorf("%s: no %q", c.rule, c.line)
		}
	}
	codes := strings.NewReplacer("@SAFE@", string(diag.E8303.Def().Code), "@INDEX@", string(diag.E4002.Def().Code))
	for _, r := range structuredRows {
		if !strings.Contains(vectorsOf(out.conformance, r.fn), codes.Replace(r.row)) {
			t.Errorf("%s: %s has no vector %s", r.rule, r.fn, r.row)
		}
	}
}

// DECISIONS 524 (D-STRUCTPARAM), 525 (D-OPTPARAM), 526 (D-LISTPARAM), 527 (D-RECRESULT), 528 (D-STRUCTVEC); CONFORMANCE.md §2.1-§2.6, §7.2: the fixture type-checks with both compilers, strict, with no unused local, and its conformance file runs under node against the evaluator's vectors.
func TestStructuredRuns(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	out := structuredFiles(t)
	strictCheck(t, tc, out.paths)
	runTests(t, tc, compile(t, tc, out.root, out.paths...))
}

// structuredDriver calls the public functions as a host does, with whole records and with data no vector holds; %[1]s is E8303, %[2]s E4104, %[3]s E3201, %[4]s E3204, %[5]s E4002.
const structuredDriver = `import { test } from "node:test";
import * as assert from "node:assert/strict";
import { CanonEvalError, far, itemShown, maybe, opt, picked, side, sizes, summed, upTo } from "./features/a/a.js";

const code = (c) => (e) => e instanceof CanonEvalError && e.code === c;
const stats = { atk: 1, speed: 1 };
const bag = { counts: [1, 2] };
const item = { stats, bonus: null, weight: 3, tone: "soft", shape: { kind: "box", side: 4 }, bag, note: 5, deep: null, heavy: 6 };

test("a list's elements are representable before any is stored", () => {
  assert.throws(() => sizes([1000, 2 ** 60], item, 1), code("%[1]s"));
  assert.throws(() => sizes([1000], item, 1), code("%[3]s"));
  assert.throws(() => upTo([2 ** 60], 1), code("%[1]s"));
  assert.throws(() => upTo([1, 2, 3, 4, 5, 6, 7, 8, 9, 10], 1), code("%[4]s"));
  assert.equal(upTo([1, 2], 1), 7);
});
test("a list read through a record is checked on entry", () => {
  assert.throws(() => summed({ ...item, bag: { counts: [2 ** 60] } }, [], 1), code("%[1]s"));
  assert.throws(() => summed(item, [NaN], 1), code("%[2]s"));
  assert.throws(() => summed(item, [1e39], 1), code("%[2]s"));
  assert.equal(summed(item, [0.1], 0), 3 + Math.fround(0.1));
});
test("xs[i] counts a negative index from the end and fails outside the list", () => {
  assert.equal(sizes([5, 6, 7], item, 0), 3 + 2 + 7);
  assert.throws(() => sizes([], item, 1), code("%[5]s"));
});
test("a read through an optional record is checked when it is there", () => {
  assert.throws(() => itemShown({ ...item, bonus: { atk: 2 ** 60, speed: 1 } }, 1), code("%[1]s"));
  assert.throws(() => opt({ atk: 2 ** 60, speed: 1 }, 1), code("%[1]s"));
  assert.equal(opt(null, 4), 4);
  assert.equal(opt(stats, 4), 5);
});
test("a variant parameter is its kind and the case it holds", () => {
  assert.equal(side({ kind: "box", side: 2 }, 1), 3);
  assert.equal(side({ kind: "dot" }, 1), 1);
});
test("a record result is frozen, deeply, and equal to what the evaluator builds", () => {
  const v = picked(item, 1);
  assert.ok(Object.isFrozen(v) && Object.isFrozen(v.stats));
  assert.deepEqual({ ...v.stats }, { atk: 1, speed: 1 });
  assert.equal(v.bonus, null);
  assert.equal(v.level, 1);
  assert.equal(maybe(item, 0), null);
  assert.equal(far({ x: 1, tag: null }, 2).x, 3);
  assert.equal(itemShown(item, 5).level, 5);
});
`

// DECISIONS 524-528: a host calls the public functions with whole records, lists and optionals: the entry checks run in the order of CONFORMANCE.md §2.3, a list is checked element by element, and a record result is frozen.
func TestStructuredEntry(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	files := structuredFiles(t)
	out := compile(t, tc, files.root, files.paths...)
	driver := fmt.Sprintf(structuredDriver, diag.E8303.Def().Code, diag.E4104.Def().Code, diag.E3201.Def().Code, diag.E3204.Def().Code, diag.E4002.Def().Code)
	writeFile(t, filepath.Join(out, "structured"+testSuffix), []byte(driver))
	runTests(t, tc, out)
}

// CONFORMANCE.md §2.2, §2.6 (DECISIONS 526, 527): a shape the generator cannot write is refused loudly (ErrMalformed), never written: a record literal naming a field twice or one the record lacks, a read of a path the type does not hold, an index of nothing.
func TestStructuredMalformed(t *testing.T) {
	intT := ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	rec := &ir.Record{Name: "R", Pkg: "a", Fields: []*ir.Field{{Name: "x", Type: intT}}}
	recT := ir.TypeRef{Kind: types.Record, Named: rec}
	one := &value.Int{V: 1, T: types.IntType}
	lit := func(fields ...ir.RecordField) ir.PExpr { return &ir.RecordLit{T: recT, Fields: fields} }
	x := &ir.Lit{T: intT, V: one}
	for _, c := range []struct {
		name string
		body ir.PExpr
		read *ir.Read
	}{
		{"a field twice", lit(ir.RecordField{Index: 0, X: x}, ir.RecordField{Index: 0, X: x}), nil},
		{"a field the record lacks", lit(ir.RecordField{Index: 3, X: x}), nil},
		{"a field the literal leaves out and no default holds", lit(), nil},
		{"a record literal of a type that is no record", &ir.RecordLit{T: intT}, nil},
		{"a read the type does not hold", &ir.ReadRef{T: intT}, &ir.Read{Name: "q", Path: []string{"nope"}, Type: intT, Param: 1}},
		{"a structured parameter's read of a scalar parameter", &ir.ReadRef{T: intT}, &ir.Read{Name: "n", Path: []string{"x"}, Type: intT, Param: 1}},
		{"an index of a scalar", &ir.Index{T: intT, X: &ir.ParamRef{T: intT}, I: x}, nil},
	} {
		fn := &ir.ExportFn{
			Name: "f", File: "a.canon", Kind: ir.FnTranslated, Result: recT,
			Params:  []*ir.Param{{Name: "n", Type: intT}},
			Body:    c.body,
			Vectors: []*ir.Vector{{Args: []value.Value{one}, Want: one, TSWant: one}},
		}
		if c.read != nil {
			fn.Reads = []*ir.Read{c.read}
			fn.Vectors[0].Recv = []value.Value{one}
		}
		p := &ir.Package{Name: "a", Dir: "a", Fns: []*ir.ExportFn{fn}, Types: []ir.Type{rec}}
		_, err := tsgen.Generate(p, &ir.Emit{Target: ir.TargetTS, Dir: "a/out", FileName: "a.ts", Mode: ir.ModeBaked})
		if !errors.Is(err, tsgen.ErrMalformed) {
			t.Errorf("%s: Generate: %v, want ErrMalformed", c.name, err)
		}
	}
}

// DECISIONS 525 (D-OPTPARAM), log-2026-11-15 "TS-CONTROL round 3": TypeScript 5.6 and later refuse a `??` whose left is syntactically `null` (TS2871) or never null (TS2869); the IR folds those lefts, and a hand-built one is folded here too, never written.
func TestCoalesceFoldsRefusedLefts(t *testing.T) {
	intT := ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	optT := ir.TypeRef{Kind: types.Optional, Elem: &intT}
	one := &value.Int{V: 1, T: types.IntType}
	n, five := &ir.ParamRef{T: intT}, &ir.Lit{T: intT, V: &value.Int{V: 5, T: types.IntType}}
	for _, c := range []struct {
		name string
		left ir.PExpr
		want string
	}{
		{"none ?? y is y", &ir.NoneLit{T: optT}, "return n;"},
		{"a wrapped literal ?? y is the literal", &ir.Wrap{T: optT, X: five}, "return 5;"},
	} {
		fn := &ir.ExportFn{
			Name: "f", File: "a.canon", Kind: ir.FnTranslated, Result: intT,
			Params:  []*ir.Param{{Name: "n", Type: intT}},
			Body:    &ir.Coalesce{T: intT, X: c.left, Y: n},
			Vectors: []*ir.Vector{{Args: []value.Value{one}, Want: one, TSWant: one}},
		}
		files, err := tsgen.Generate(&ir.Package{Name: "a", Dir: "a", Fns: []*ir.ExportFn{fn}}, &ir.Emit{Target: ir.TargetTS, Dir: "a/out", FileName: "a.ts", Mode: ir.ModeBaked})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if src := string(files[0].Content); !strings.Contains(src, c.want) || strings.Contains(src, " ?? ") {
			t.Errorf("%s: want %q and no `??` in\n%s", c.name, c.want, src)
		}
	}
}
