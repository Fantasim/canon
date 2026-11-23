package tsgen_test

import (
	"context"
	"errors"
	"math"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// noSubjects builds nothing: the fixture's tests compare values, they verify no record.
type noSubjects struct{}

func (noSubjects) Build(context.Context, value.Value, *diag.Bag) {}

// reportFailed names each expect of run that failed.
func reportFailed(t *testing.T, name string, run eval.TestRun) {
	t.Helper()
	for _, e := range run.Expects {
		if !e.Passed {
			t.Errorf("test %q: expect %v %v %v fails", name, e.Left, e.Op, e.Right)
		}
	}
}

// DECISIONS 534 (D-F32ARITH): the `test` blocks of the Float32 fixture state what the evaluator computes: each passes, so a fixture cannot state wrong semantics (a failing expect there never reached the golden, since conform ignores a test's own verdict).
func TestFloat32FixtureTestsPass(t *testing.T) {
	w := rangeWorld(t, float32Case)
	ctx := context.Background()
	ev := eval.New(w.prog, served{}, check.Bags{}, eval.Options{})
	ev.BeginVerification(ctx)
	ran := 0
	for _, pkg := range w.prog.Packages {
		for _, obj := range pkg.Decls {
			d, ok := obj.Decl().(*syntax.TestDecl)
			if !ok || obj.Kind() != check.ObjTest {
				continue
			}
			ran++
			reportFailed(t, eval.TestName(d), ev.Test(ctx, d, noSubjects{}))
		}
	}
	if ran == 0 {
		t.Error("the fixture has no test block")
	}
}

const nonFiniteSource = `/// Non-finite floats.
package a

/// A record with a refined Float32.
record R {
  /// A bounded one.
  f: Float32(..=0.1)
}

/// Adds a literal.
export fn lit(x: Float32(..=0.5)) -> Float32 { return x + 0.5 }

test "t" {
  expect lit(0.25) == 0.75
}

emit ts { out: "@features/a/a.ts" }
`

// beyondBinary32 is a finite binary64 that rounds to +Inf in binary32 (DECISIONS 534: a Float32 slot is judged at its own width).
const beyondBinary32 = 1e39

// notBinary32 is a finite binary64 that is no binary32 value (DECISIONS 534: a Float32 slot holds exactly a binary32 value).
const notBinary32 = 0.1

// nonFiniteFn is the fn of the world, whose IR the cases below corrupt.
func nonFiniteFn(w *world) *ir.ExportFn { return w.pkgs[0].Fns[0] }

// nonFiniteCases corrupt one place a float is written, with a NaN, an infinity, a binary64 past binary32 or one that is no binary32 value: a bound constant and a decoder limit, a translated range check (each side, inclusive and exclusive), a literal of a body, a vector value.
var nonFiniteCases = []struct {
	name, at string
	corrupt  func(w *world)
}{
	{"a bound constant", "a.R", func(w *world) {
		for _, ty := range w.pkgs[0].Types {
			if r, ok := ty.(*ir.Record); ok {
				r.Fields[0].Type.Range.Hi.F = math.Inf(1)
			}
		}
	}},
	{"an exclusive bound at -FLT_MAX", "lit", func(w *world) {
		nonFiniteFn(w).Params[0].Range = &types.Bound{HasHi: true, Hi: types.Limit{F: -math.MaxFloat32}}
	}},
	{"a literal", "lit", func(w *world) {
		nonFiniteFn(w).Body.(*ir.Binary).Y.(*ir.Lit).V = &value.Float{V: math.NaN(), T: types.Float32Type}
	}},
	{"a bound constant past binary32", "a.R", func(w *world) {
		for _, ty := range w.pkgs[0].Types {
			if r, ok := ty.(*ir.Record); ok {
				r.Fields[0].Type.Range.Hi.F = beyondBinary32
			}
		}
	}},
	{"a parameter bound past binary32", "lit", func(w *world) {
		nonFiniteFn(w).Params[0].Range = &types.Bound{HasHi: true, HiIncluded: true, Hi: types.Limit{F: beyondBinary32}}
	}},
	{"a literal past binary32", "lit", func(w *world) {
		nonFiniteFn(w).Body.(*ir.Binary).Y.(*ir.Lit).V = &value.Float{V: beyondBinary32, T: types.Float32Type}
	}},
	{"a vector value past binary32", "lit", func(w *world) {
		nonFiniteFn(w).Vectors[0].Args[0] = &value.Float{V: beyondBinary32, T: types.Float32Type}
	}},
	{"a vector value", "lit", func(w *world) {
		nonFiniteFn(w).Vectors[0].Args[0] = &value.Float{V: math.Inf(-1), T: types.Float32Type}
	}},
	{"a literal that is no binary32", "lit", func(w *world) {
		nonFiniteFn(w).Body.(*ir.Binary).Y.(*ir.Lit).V = &value.Float{V: notBinary32, T: types.Float32Type}
	}},
	{"an inclusive parameter bound that is no binary32", "lit", func(w *world) {
		nonFiniteFn(w).Params[0].Range = &types.Bound{HasHi: true, HiIncluded: true, Hi: types.Limit{F: notBinary32}}
	}},
	{"an exclusive parameter bound that is no binary32", "lit", func(w *world) {
		nonFiniteFn(w).Params[0].Range = &types.Bound{HasHi: true, Hi: types.Limit{F: notBinary32}}
	}},
	{"an exclusive parameter bound past binary32", "lit", func(w *world) {
		nonFiniteFn(w).Params[0].Range = &types.Bound{HasHi: true, Hi: types.Limit{F: beyondBinary32}}
	}},
	{"a lower parameter bound that is no binary32", "lit", func(w *world) {
		nonFiniteFn(w).Params[0].Range = &types.Bound{HasLo: true, Lo: types.Limit{F: -notBinary32}}
	}},
	{"a bound constant that is no binary32", "a.R", func(w *world) {
		for _, ty := range w.pkgs[0].Types {
			if r, ok := ty.(*ir.Record); ok {
				r.Fields[0].Type.Range.Hi.F = notBinary32
			}
		}
	}},
	{"a vector value that is no binary32", "lit", func(w *world) {
		nonFiniteFn(w).Vectors[0].Args[0] = &value.Float{V: notBinary32, T: types.Float32Type}
	}},
}

// DECISIONS 534, 535, TYPES.md §7.3: NaN and the infinities are no Canon value, and a Float32 slot holds exactly a binary32 value; a bound, a literal or a vector value that holds another is malformed IR, named by its item, never `+.Inf`, `N.aN` or the digits of another binary32 in a file TypeScript refuses or runs differently.
func TestFloat32NonFiniteIsMalformed(t *testing.T) {
	for _, c := range nonFiniteCases {
		w := buildWorld(t, []txtar.File{{Name: "a/a.canon", Data: []byte(nonFiniteSource)}})
		c.corrupt(w)
		p := w.pkgs[0]
		var err error
		for _, e := range p.Emits {
			_, err = tsgen.Generate(ir.CopyOf(w.proj, p, e), e)
		}
		at, ok := tsgen.NotFiniteAt(err)
		if !errors.Is(err, tsgen.ErrMalformed) || !errors.Is(err, tsgen.ErrNotFinite) || !ok || at != c.at {
			t.Errorf("%s: %v, want ErrNotFinite (malformed IR) at %s", c.name, err, c.at)
		}
	}
}
