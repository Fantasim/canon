package cgen

import (
	"fmt"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// resultLiteral is a precomputed scalar result as the literal the build computed (CS-24): a constant's literal (CS-08),
// a String's pool offset and length (CL-15, CL-19), an id's enumerator or a ref's string key (CS-15); an optional one
// absent, its getter's zero (DECISIONS 750 (3)).
func (w *walker) resultLiteral(fn *ir.ExportFn) (got, error) {
	t, v := &fn.Result, fn.Value
	if t.Kind == types.Optional && t.Elem != nil {
		t = t.Elem
	}
	ret, _, err := w.g.cType(*t)
	if err != nil {
		return got{}, err
	}
	out := got{ret: ret, zero: []string{fmt.Sprintf(zeroOutFormat, cruntime.CParamOut, w.zero(ret))}}
	if _, none := v.(*value.None); none {
		out.expr, out.present = w.zero(ret), falseText
		return out, nil
	}
	switch t.Kind {
	case types.String, types.LitUnion:
		out.expr, err = w.poolString(fn.Name, v)
	case types.Ref:
		out.expr, err = w.refLiteral(fn.Name, t, ret, v)
	default:
		write, ok := constTexts[t.Kind]
		if !ok {
			return got{}, fmt.Errorf(fmtKind, ErrUnbuilt, fn.Name, t.Kind)
		}
		out.expr, err = write(w.g, &ir.Const{Name: fn.Name, Type: *t, V: v})
	}
	return out, err
}

// poolString is a String result's place in the pool (CL-15): its offset and length.
func (w *walker) poolString(name string, v value.Value) (string, error) {
	s, ok := v.(*value.Str)
	if !ok {
		return "", fmt.Errorf(fmtValue, errMalformed, name, v)
	}
	return w.pooled(name, s.V)
}

// pooled is s read from the pool, or malformed IR when the pool lacks it.
func (w *walker) pooled(name, s string) (string, error) {
	at, ok := w.g.lay.Pool.Offset(s)
	if !ok {
		return "", fmt.Errorf(fmtWrap, errMalformed, name)
	}
	return fmt.Sprintf(strFormat, w.g.pl.Pool(), fmt.Sprintf(uintMacroFormat, at), fmt.Sprintf(uintMacroFormat, len(s))), nil
}

// refLiteral is a ref result as its getter's C type (CS-15): the target's id enumerator, or its key, a string from the
// pool or an integer's or enum's constant.
func (w *walker) refLiteral(name string, t *ir.TypeRef, ret string, v value.Value) (string, error) {
	k, ok := v.(*value.Ref)
	r := ir.RefLeaf(*t).Ref
	if !ok || r == nil {
		return "", fmt.Errorf(fmtValue, errMalformed, name, v)
	}
	if rec, isRec := r.Elem.(*ir.Record); isRec && ret == w.g.planOf(r.Pkg).IDName(rec) {
		return w.g.planOf(r.Pkg).IDMember(rec, k.Key.Text()), nil
	}
	key := refKey(t)
	if key == nil {
		return w.pooled(name, k.Key.Text())
	}
	c := &ir.Const{Name: name, Type: *key, V: &value.Int{V: k.Key.I}}
	if en, isEnum := key.Named.(*ir.Enum); isEnum {
		c.V = &value.Member{Index: ir.MemberIndex(en, k.Key.S)}
	}
	write, ok := constTexts[key.Kind]
	if !ok {
		return "", fmt.Errorf(fmtKind, ErrUnbuilt, name, key.Kind)
	}
	return write(w.g, c)
}
