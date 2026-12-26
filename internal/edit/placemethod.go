package edit

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// methodHost is the optional capability of a wire.Host that runs the method an @files template names,
// free (API.md N2; EVALUATION.md 12.2), as IMPLEMENTATION-PLAN 4.8's LoadMemo is optional: the value,
// the code of the run's first finding or "", and why it gave no value. build.EditHost has it.
type methodHost interface {
	Method(ctx context.Context, fn check.Object, self *value.Record) (value.Value, string, error)
}

// templateMethods are the methods the `{m}` names of lit name, by name, as the checker recorded them
// in Uses (DECISIONS 570; IMPLEMENTATION-PLAN 4.7).
func (s *Snapshot) templateMethods(lit *syntax.StringLit) map[string]check.Object {
	out := map[string]check.Object{}
	for _, p := range lit.Parts {
		if p.Interp == nil {
			continue
		}
		if id, isName := p.Interp.X.(*syntax.IdentExpr); isName && isMethod(s.info.Uses[id]) {
			out[id.Name] = s.info.Uses[id]
		}
	}
	return out
}

func isMethod(o check.Object) bool { return o != nil && o.Kind() == check.ObjMethod }

// templateMethod is the text the method fn, named name by an @files template, gives rec, its left-out fields at
// their defaults (API.md N2, E6); never run, a broken method is ErrBadValue `broken`, and an entry leaving out a
// field with no default ErrBadValue as a poisoned read; a value no segment holds is named (DECISIONS 570).
func (x *opCtx) templateMethod(rec *value.Record, name string, fn check.Object) (string, error) {
	ctx, called := x.a.ctx, name+methodCall
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case x.a.snap.info.Broken[fn]:
		return "", &ValueError{Expected: pathSegment, Got: called, Detail: detailBroken}
	}
	h, ok := x.a.host.(methodHost)
	if !ok {
		return "", errNoMethodHost
	}
	self := x.a.filled(depFrame{rec: rec, a: x.a})
	if slices.Contains(self.Fields, nil) {
		return "", &ValueError{Expected: pathSegment, Got: called}
	}
	v, code, err := h.Method(ctx, fn, self)
	if err := runFailure(ctx, called, code, err); err != nil {
		return "", err
	}
	text, err := templateText(v)
	if err != nil {
		return "", &ValueError{Expected: pathSegment, Got: called + methodValue + strconv.Quote(segmentWord(v)), Detail: errTemplate.Error()}
	}
	return text, nil
}

// runFailure is why the run of called gave no segment (API.md N2, X2): a cancelled one the context's error; ErrBadValue
// `budget`, its first finding's code, or "" for a poisoned read (AllowErrors); ErrInternal for an evaluator fault.
func runFailure(ctx context.Context, called, code string, err error) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err == nil && code == "":
		return nil
	case errors.Is(err, eval.ErrMethodBudget):
		return &ValueError{Expected: pathSegment, Got: called, Detail: detailBudget}
	case err == nil, errors.Is(err, eval.ErrMethodFailed):
		return &ValueError{Expected: pathSegment, Got: called, Detail: code}
	}
	return fmt.Errorf(fmtWrapped, ErrInternal, err)
}

// segmentWord is v as a refused segment names it: its text, none for no value.
func segmentWord(v value.Value) string {
	if v == nil {
		return noneWord
	}
	return v.CanonText()
}

// filled is fr's record with each field it leaves out at its default, computed once from the fields before it and fr's
// parameters (TYPES.md 11.1), and so each record in it (API.md E6, N2): the entry a template's method runs on, the record
// another field's default reads (`h: Int = g.i`).
func (a *applier) filled(fr depFrame) *value.Record {
	rec := fr.rec
	full := &value.Record{T: rec.T, Fields: slices.Clone(rec.Fields), Set: slices.Clone(rec.Set), Ident: rec.Ident, P: rec.P}
	fr.rec, fr.full = full, &fullRecord{of: full, rec: full}
	for i, f := range fieldsOf(rec.T) {
		switch v := full.Fields[i]; {
		case v != nil:
			full.Fields[i] = a.filledIn(v, fr)
		case hasDefault(f):
			full.Fields[i], _ = a.host.Default(a.ctx, f, wire.Instance{Record: full, Params: fr.params}, nil)
		}
	}
	return full
}

// filledIn is v, read in fr, with every record it holds filled: v itself when none leaves out a field.
func (a *applier) filledIn(v value.Value, fr depFrame) value.Value {
	if !leavesOut(v) {
		return v
	}
	switch x := v.(type) {
	case *value.Record:
		return a.filled(fr.enter(x, nil))
	case *value.List:
		return &value.List{T: x.T, Elems: a.filledAll(x.Elems, func(int) depFrame { return fr }), P: x.P}
	case *value.Map:
		return &value.Map{T: x.T, Keys: x.Keys, Vals: a.filledAll(x.Vals, func(i int) depFrame { return fr.at(x, nil, x.Keys[i]) }), P: x.P}
	}
	return v
}

// filledAll is each of vs filled, read in the frame at gives its position.
func (a *applier) filledAll(vs []value.Value, at func(int) depFrame) []value.Value {
	out := make([]value.Value, len(vs))
	for i, v := range vs {
		out[i] = a.filledIn(v, at(i))
	}
	return out
}

// leavesOut reports a record in v without a value for one of its fields.
func leavesOut(v value.Value) bool {
	return slices.ContainsFunc(childValues(v), func(c value.Value) bool { return c == nil || leavesOut(c) })
}
