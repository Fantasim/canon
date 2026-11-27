package eval

import (
	"cmp"
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// site is the declaration a stored value relates, zero for none (ERRORS.md §1.5).
type site struct {
	decl source.Span
	has  bool
}

// store converts v at a storage point of declared type t (EVALUATION.md §4.3); nil: aborted.
func (r *run) store(v value.Value, t types.Type, s site, at *vpath) value.Value {
	if v == nil || t == nil || r.failed {
		return nil
	}
	if len(r.ev.written) > 0 && !r.ev.dependent(t) {
		delete(r.ev.written, v) // stored as declared: no longer kept as written
	}
	if !r.ev.needsCheck(t) {
		return v
	}
	outer := r.conv
	r.conv = conversion{root: v}
	w := r.walk(v, t, s, at)
	r.conv = outer
	if w == nil {
		return nil
	}
	return r.ev.carry(w, retype(w, unwrapOptional(t)))
}

// retype gives a scalar the type it is stored as, an optional's element when present (value.Int and Float carry it; EVALUATION.md §4.3, STDLIB.md §9.1).
func retype(v value.Value, t types.Type) value.Value {
	switch x := v.(type) {
	case *value.Int:
		if x.T != t {
			return &value.Int{V: x.V, T: t, P: x.P}
		}
	case *value.Float:
		if x.T != t {
			return &value.Float{V: x.V, T: t, P: x.P}
		}
	}
	return v
}

func (r *run) walk(v value.Value, t types.Type, s site, at *vpath) value.Value {
	if !r.ev.needsCheck(t) || isNone(v) {
		return v
	}
	switch x := t.(type) {
	case *types.Alias:
		return r.walk(v, x.Def, s, at)
	case *types.Refined:
		if v = r.walk(v, x.Of, s, at); v == nil || r.conv.widths {
			return v
		}
		return r.refine(v, x, s, at)
	case types.Basic:
		if r.conv.widths && x.K != types.Float {
			return v
		}
		return r.scalar(v, x, s, at)
	case *types.OptionalType:
		return r.walk(v, x.Elem, s, at)
	case *types.LitUnionType:
		if str, ok := v.(*value.Str); ok && slices.Contains(x.Literals, str.V) {
			return v
		}
		return r.walk(v, x.Of, s, at)
	case *types.ListType, *types.MapType, *types.PairType:
		return r.convertOnce(v, x, s, at)
	}
	return v
}

// scalar checks a sized range (E3201) and rounds a Float32, E3202 on overflow (TYPES.md §7.2).
func (r *run) scalar(v value.Value, b types.Basic, s site, at *vpath) value.Value {
	lo, hi, limited := b.Limits()
	switch x := v.(type) {
	case *value.Int:
		if limited && (x.V < lo || x.V > hi) {
			r.soft(r.related(diag.E3201.At(located(v, s.decl), v, b), s), v, at)
		}
	case *value.Dur:
		if limited && (x.Ms < lo || x.Ms > hi) {
			r.soft(r.related(diag.E3201.At(located(v, s.decl), v, b), s), v, at)
		}
	case *value.Float:
		if b.Bits == types.Float32Type.Bits && !r.roundedAlready(x) {
			return r.round32(x, b, s, at)
		}
	}
	return v
}

// roundedAlready reports an overflow its FloatRound conversion already reported as E3202 (TYPES.md §6.2).
func (r *run) roundedAlready(x *value.Float) bool {
	return math.Abs(x.V) >= float32Max && r.ev.Invalid(x)
}

// round32 rounds x to binary32, E3202 on overflow, keeping a rounded Float32 of b (DECISIONS 513).
func (r *run) round32(x *value.Float, b types.Basic, s site, at *vpath) value.Value {
	if math.Abs(x.V) >= float32Max {
		r.soft(r.related(diag.E3202.AtFloat32(located(x, s.decl), x), s), x, at)
		return x
	}
	rounded := float64(float32(x.V))
	if rounded == x.V && x.T == types.Type(b) {
		return x
	}
	return r.ev.carry(x, &value.Float{V: rounded, T: b, P: x.P})
}

// related relates the declaration the value was stored against.
func (r *run) related(b *diag.Builder, s site) *diag.Builder {
	if s.has {
		b.Related(s.decl, diag.NoteSource(s.decl))
	}
	return b
}

// refine checks one written refinement, related to the holder s, else where it is written (TYPES.md §7.4, API.md F12).
func (r *run) refine(v value.Value, x *types.Refined, s site, at *vpath) value.Value {
	w := r.ev.index.written.of(x)
	rel := s
	if !s.has && w.has {
		rel = site{decl: w.decl, has: true}
	}
	loc := located(v, s.decl)
	if x.Range != nil && !within(v, x.Range) {
		r.soft(r.related(diag.E3204.At(loc, v, w.arg), rel), v, at)
	}
	if str, ok := v.(*value.Str); ok && x.Pattern != nil && !x.Pattern.MatchString(str.V) {
		r.soft(r.related(diag.E3205.At(loc, v, x.Pattern.String()), rel), v, at)
	}
	if x.Where == nil {
		return v
	}
	r.conv.busy++ // a visit running a where is never reused
	holds, ok := r.where(x.Where, v, at)
	if !ok {
		return nil
	}
	if !holds {
		r.soft(r.related(diag.E3206.At(loc, v, w.arg), rel), v, at)
	}
	return v
}

// within reports a number, a Duration, a string's byte length or a collection's size inside a
// bound: lo inclusive, hi inclusive only for `..=`.
func within(v value.Value, b *types.Bound) bool {
	m, ok := measure(v)
	if !ok {
		return true
	}
	if b.HasLo && m.cmp(b.Lo) < 0 {
		return false
	}
	if !b.HasHi {
		return true
	}
	c := m.cmp(b.Hi)
	return c < 0 || c == 0 && b.HiIncluded
}

// size is what a range refinement measures: an integer (a count, ms) or a Float.
type size struct {
	n       int64
	f       float64
	isFloat bool
}

func measure(v value.Value) (size, bool) {
	switch x := v.(type) {
	case *value.Int:
		return size{n: x.V}, true
	case *value.Dur:
		return size{n: x.Ms}, true
	case *value.Float:
		return size{f: x.V, isFloat: true}, true
	case *value.Str:
		return size{n: int64(len(x.V))}, true
	case *value.List:
		return size{n: int64(len(x.Elems))}, true
	case *value.Map:
		return size{n: int64(len(x.Keys))}, true
	}
	return size{}, false
}

// cmp is the sign of s minus the limit.
func (s size) cmp(l types.Limit) int {
	if s.isFloat {
		return cmp.Compare(s.f, l.F)
	}
	return cmp.Compare(s.n, l.I)
}
