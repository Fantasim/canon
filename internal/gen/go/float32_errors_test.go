package gogen_test

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"

	gogen "github.com/fantasim/canonlang/internal/gen/go"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// pass is a one-parameter translated fn returning it, with one vector.
func pass(t ir.TypeRef, rng *types.Bound, in, want value.Value) *ir.ExportFn {
	p := params(t, "x")
	p[0].Range = rng
	return spec{name: "pass", params: p, result: t, body: prm(0, t), vecs: []vec{ok(nil, want, in)}}.build(0)
}

func withFn(fn *ir.ExportFn) *ir.Package {
	p := pkg()
	p.Fns = []*ir.ExportFn{fn}
	return p
}

// DECISIONS 534, CONFORMANCE.md §5: a vector value that is not a finite value of its slot's width is malformed input, refused loudly before its text is written: a non-finite value, a Float32 slot's value past the largest binary32 (1e39 narrows to +Inf, whose text Go does not read), and a Float32 slot's value that is no binary32 at all (0.1 as binary64); the message names the input or the result, and the fn.
func TestFloat32VectorNotFinite(t *testing.T) {
	for _, c := range []struct {
		name, want string
		fn         *ir.ExportFn
	}{
		{"input infinite", "the vector value +Inf of x is not a finite binary32 value, in pass", pass(f32T, nil, flt(math.Inf(1)), flt(1))},
		{"result NaN", "the vector value NaN of the result is not a finite binary64 value, in pass", pass(fltT, nil, flt(1), flt(math.NaN()))},
		{"input past binary32", "the vector value 1e+39 of x is not a finite binary32 value, in pass", pass(f32T, nil, flt(1e39), flt(1))},
		{"input not binary32", "the vector value 0.1 of x is not a finite binary32 value, in pass", pass(f32T, nil, flt(0.1), flt(1))},
		{"result not binary32", "the vector value 0.1 of the result is not a finite binary32 value, in pass", pass(f32T, nil, flt(1), flt(0.1))},
	} {
		err := generateErr(withFn(c.fn), nil)
		if !errors.Is(err, gogen.ErrMalformed) || err.Error() != gogen.ErrMalformed.Error()+": "+c.want {
			t.Errorf("%s: got %v, want ErrMalformed: %s", c.name, err, c.want)
		}
	}
}

// DECISIONS 534, CONFORMANCE.md §5: a Float32 slot's value that is binary32 passes the guard, -0.0, the smallest subnormal and the largest binary32 included.
func TestFloat32VectorAtWidth(t *testing.T) {
	for _, f := range []float64{math.Copysign(0, -1), math.SmallestNonzeroFloat32, -math.MaxFloat32, float64(float32(0.1))} {
		if err := generateErr(withFn(pass(f32T, nil, flt(f), flt(f))), nil); err != nil {
			t.Errorf("%v: %v", f, err)
		}
	}
}

// litFn is a translated fn of one parameter of type t whose body is the literal f of that type.
func litFn(t ir.TypeRef, f float64) *ir.Package {
	return withFn(spec{name: "lit", params: params(t, "x"), result: t, body: lit(t, flt(f)), vecs: []vec{ok(nil, flt(1), flt(1))}}.build(0))
}

// boundRecord is a record R of one field of type t refined by r: its bound constants and their checks.
func boundRecord(t ir.TypeRef, r *types.Bound) *ir.Package {
	return pkg(&ir.Record{Pkg: "p", Name: "R", Fields: []*ir.Field{wired("f", "f", "", within(t, r))}})
}

// floatFrom is the float range lo.. (a lower bound only).
func floatFrom(lo float64) *types.Bound { return &types.Bound{Lo: types.Limit{F: lo}, HasLo: true} }

// inputRecord is a record R of one optional Float32 input field whose own range is r.
func inputRecord(r *types.Bound) *ir.Package {
	return pkg(&ir.Record{Pkg: "p", Name: "R", Fields: []*ir.Field{{Name: "f", Type: f32T, Optional: true, Input: &types.Input{Env: "P_F"}, Range: r}}})
}

// DECISIONS 534, 535, EVALUATION.md §6.2: a float the generator writes as Go text for a slot (a literal of a translated body, a refinement bound, a bound constant, an input's range) that is not a finite value of the slot's width is malformed input, refused loudly before its text is written: at binary32 a value past the largest binary32 (1e39 narrows to +Inf, whose text Go does not read) or one that is no binary32 at all (0.1 as binary64, whose binary32 text reads back as another value); at binary64 NaN.
func TestFloat32WrittenFloatAtWidth(t *testing.T) {
	for _, c := range []struct {
		name, want string
		p          *ir.Package
	}{
		{"Float32 literal past binary32", "the float 1e+39 is not a finite binary32 value, in lit", litFn(f32T, 1e39)},
		{"Float32 literal not binary32", "the float 0.1 is not a finite binary32 value, in lit", litFn(f32T, 0.1)},
		{"Float literal NaN", "the float NaN is not a finite binary64 value, in lit", litFn(fltT, math.NaN())},
		{"Float32 parameter bound not binary32", "the float 0.1 is not a finite binary32 value, in pass", withFn(pass(f32T, floatUpTo(0.1), flt(0), flt(0)))},
		{"Float32 parameter bound past binary32", "the float 1e+39 is not a finite binary32 value, in pass", withFn(pass(f32T, floatUpTo(1e39), flt(0), flt(0)))},
		{"Float bound constant NaN", "the float NaN is not a finite binary64 value, in p", boundRecord(fltT, floatUpTo(math.NaN()))},
		{"Float32 bound constant not binary32", "the float 0.1 is not a finite binary32 value, in p", boundRecord(f32T, floatUpTo(0.1))},
		{"Float32 bound constant past binary32", "the float 1e+39 is not a finite binary32 value, in p", boundRecord(f32T, floatUpTo(1e39))},
		{"Float32 input upper bound not binary32", "the float 0.1 is not a finite binary32 value, in p.R.f", inputRecord(floatUpTo(0.1))},
		{"Float32 input lower bound not binary32", "the float 0.1 is not a finite binary32 value, in p.R.f", inputRecord(floatFrom(0.1))},
	} {
		err := generateErr(c.p, nil)
		if !errors.Is(err, gogen.ErrMalformed) || err.Error() != gogen.ErrMalformed.Error()+": "+c.want {
			t.Errorf("%s: got %v, want ErrMalformed: %s", c.name, err, c.want)
		}
	}
}

// DECISIONS 534, 535: a float that is a finite value of its slot's width passes the guard at binary32 (-0.0, the smallest subnormal, the largest binary32, the binary32 nearest 0.1), as a literal, a parameter bound, a bound constant and either side of an input's range.
func TestFloat32WrittenFloatAtWidthPasses(t *testing.T) {
	for _, f := range []float64{math.Copysign(0, -1), math.SmallestNonzeroFloat32, math.MaxFloat32, float64(float32(0.1))} {
		for _, p := range []*ir.Package{litFn(f32T, f), withFn(pass(f32T, floatUpTo(f), flt(f), flt(f))), boundRecord(f32T, floatUpTo(f)), inputRecord(floatUpTo(f)), inputRecord(floatFrom(f))} {
			if err := generateErr(p, nil); err != nil {
				t.Errorf("%v: %v", f, err)
			}
		}
	}
}

// DECISIONS 535, CODEGEN.md §5.15: an exclusive upper bound with no finite float below it (-FLT_MAX, -MaxFloat64) is malformed, never `-Inf` in the generated code.
func TestFloat32ExclusiveBoundBelowLowest(t *testing.T) {
	for _, c := range []struct {
		name string
		t    ir.TypeRef
		hi   float64
	}{{"Float32", f32T, -math.MaxFloat32}, {"Float", fltT, -math.MaxFloat64}} {
		rng := &types.Bound{HasHi: true, Hi: types.Limit{F: c.hi}}
		err := generateErr(withFn(pass(c.t, rng, flt(-1), flt(-1))), nil)
		want := gogen.ErrMalformed.Error() + ": an exclusive upper bound with no float below it, in pass"
		if !errors.Is(err, gogen.ErrMalformed) || err.Error() != want {
			t.Errorf("%s: got %v, want %s", c.name, err, want)
		}
	}
}

// DECISIONS 534, 535, CONFORMANCE.md §3: an exclusive Float32 upper bound that is no binary32 (0.1 as binary64, 1e39) is refused as malformed before the bound just below it is computed, never narrowed first (1e39 would otherwise narrow to +Inf and silently become the largest binary32).
func TestFloat32ExclusiveBoundChecksBeforeNarrowing(t *testing.T) {
	for _, hi := range []float64{0.1, 1e39} {
		rng := &types.Bound{HasHi: true, Hi: types.Limit{F: hi}}
		err := generateErr(withFn(pass(f32T, rng, flt(0), flt(0))), nil)
		want := gogen.ErrMalformed.Error() + ": the float " + strconv.FormatFloat(hi, 'g', -1, 64) + " is not a finite binary32 value, in pass"
		if !errors.Is(err, gogen.ErrMalformed) || err.Error() != want {
			t.Errorf("..%v: got %v, want %s", hi, err, want)
		}
	}
}

const absentReadTest = `package a

import "testing"

func caught(f func() float32) (code string) {
	defer func() {
		if r := recover(); r != nil {
			code = r.(*rt.EvalError).Code
		}
	}()
	f()
	return ""
}

func TestAbsentReadIsNotConverted(t *testing.T) {
	if got := gaugeOrRound(1e39, false, 1); got != 0.25 {
		t.Errorf("absent read: got %v, want the fallback 0.25", got)
	}
	if code := caught(func() float32 { return gaugeOrRound(1e39, true, 1) }); code != "CODE" {
		t.Errorf("present read: got %q, want CODE", code)
	}
}
`

// DECISIONS 534: a width change under `??` runs on the present value only: an absent read whose placeholder would overflow Float32 neither fails nor leaks into the result.
func TestFloat32CoalesceConvertsPresentOnly(t *testing.T) {
	t.Parallel()
	files := float32Files(t)
	files["go/a/absent_test.go"] = []byte(strings.ReplaceAll(strings.Replace(absentReadTest, "import \"testing\"", "import (\n\t\"testing\"\n\n\t\""+float32Mod+"/go/a/rt\"\n)", 1), "CODE", string(eF32)))
	files["go.mod"] = []byte("module " + float32Mod + "\n\ngo " + goVersion(t) + "\n")
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
