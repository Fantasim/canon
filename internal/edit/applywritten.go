package edit

import (
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// writtenWhole is a value a diff writes, declared t or nil and read in fr, and the frame of each applied record in it, found
// once a field of one asks: its arguments with each field they leave out at its default (TYPES.md 11.1).
type writtenWhole struct {
	v  value.Value
	t  types.Type
	fr depFrame
	in map[*value.Record]depFrame
}

// frameOf is the frame of rec, an applied record of w's value; false for one elsewhere.
func (w *writtenWhole) frameOf(rec *value.Record) (depFrame, bool) {
	if w == nil {
		return depFrame{}, false
	}
	if w.in == nil {
		w.in = map[*value.Record]depFrame{}
		w.visit(w.v, w.t, w.fr)
	}
	fr, ok := w.in[rec]
	return fr, ok
}

// visit notes the frames of the applied records of v, a value declared t or nil and read in fr, the type a type function gives
// computed there (TYPES.md 11.2).
func (w *writtenWhole) visit(v value.Value, t types.Type, fr depFrame) {
	if t != nil {
		if ct, inner, ok := fr.computedIn(t); ok {
			t, fr = ct, inner
		}
	}
	rec, isRec := v.(*value.Record)
	if !isRec {
		for i, c := range childValues(v) {
			in, et := fr.itemIn(v, t, i)
			w.visit(c, et, in)
		}
		return
	}
	in := fr.enter(rec, t)
	if ps := recordParams(rec.T); len(ps) > 0 {
		for _, p := range ps {
			if arg, known := in.params[p]; known {
				in.params[p] = fr.a.filledIn(arg, fr)
			}
		}
		w.in[rec] = in
	}
	for i, f := range fieldsOf(rec.T) {
		if i < len(rec.Fields) {
			w.visit(rec.Fields[i], f.Type, in)
		}
	}
}
