package cppgen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// recordLit builds a record through its make hook, detail::<P>Make::R(…), by value (CONFORMANCE.md §2.6; DECISIONS 527 (D-RECRESULT)): each written field computed in the order written and checked when written, bound to a const local first when it can signal or is checked (§2.3's C++ rule), then the hook called with every member in declaration order, an unwritten field taking its constant default or none; a copy checks nothing.
func (t *tr) recordLit(x *ir.RecordLit, b *block) string {
	rec, ok := x.T.Named.(*ir.Record)
	if x.T.Kind != types.Record || !ok {
		t.g.fail(fmt.Errorf("%w: a record literal of no record in %s", ErrMalformed, t.g.at))
		return cppInvalid
	}
	h := t.g.pl.RecordHook(rec)
	if !h.Written {
		t.g.malformed(noHookText, rec.QName())
		return cppInvalid
	}
	vals := map[*ir.Field]string{}
	for _, f := range x.Fields {
		if f.Index < 0 || f.Index >= len(rec.Fields) || f.X == nil {
			t.g.malformed(stmtNilText, t.g.at)
			return cppInvalid
		}
		field := rec.Fields[f.Index]
		vals[field] = t.fieldValue(field, f.X, x.Copy, b)
	}
	args := make([]string, 0, len(h.Members))
	for _, m := range h.Members {
		if v, written := vals[m.Field]; written && m.Field != nil {
			args = append(args, v)
			continue
		}
		args = append(args, t.g.defaultArg(m))
	}
	return t.g.makeCall(rec.Pkg, h.Name, args)
}

// slotType is a field's type as a value stored into it: optional for an optional field.
func slotType(f *ir.Field) ir.TypeRef {
	if !f.Optional {
		return f.Type
	}
	elem := f.Type
	return ir.TypeRef{Kind: types.Optional, Elem: &elem}
}

// fieldValue is the hook argument of one written field: computed, checked unless copied, then as its member holds it.
func (t *tr) fieldValue(f *ir.Field, x ir.PExpr, copied bool, b *block) string {
	slot := slotType(f)
	t.g.sameWidth(slot, x)
	v := unparen(t.expr(x, b))
	owns := ownsString(x)
	if !copied {
		checked := unparen(t.store(slot, f.Type.Range, x, v, b))
		if checked != v || signals(x) {
			tmp := t.temp()
			t.local(b, slot, tmp, checked)
			checked, owns = tmp, true
		}
		v = checked
	} else {
		v = t.owned(slot, x, v) // a copied optional String owns its bytes, as its member does
	}
	return t.toMember(f, slot, v, owns)
}

// toMember converts a pure value v to what a member of field f holds: a sized integer narrowed, a Duration in milliseconds, a String built, an optional of a member type built from the pure one.
func (t *tr) toMember(f *ir.Field, slot ir.TypeRef, v string, owns bool) string {
	member := t.g.memberType(f.Type, f.Optional)
	switch {
	case f.Optional && member != t.localType(slot):
		return fmt.Sprintf(helperFormat, member, v)
	case f.Optional:
		return v
	case f.Type.Kind == types.String && !owns:
		return fmt.Sprintf(stringOfFormat, v)
	}
	return t.g.fromPure(f.Type, v)
}

// defaultArg is an unwritten member's argument: its field's constant default, or none (CONFORMANCE.md §2.6).
func (g *gen) defaultArg(m ir.CppHookMember) string {
	f := m.Field
	if f == nil || f.Default == nil && !f.Optional {
		g.malformed(noHookText, g.at) // E9004 `stored`, E9001 `default`: a buildable record has no stored fn, a literal writes every field without a constant default
		return cppInvalid
	}
	return g.memberConst(f, f.Default)
}

// recordValue is a constant record, a field's default, built through its hook from its fields' constants.
func (g *gen) recordValue(t ir.TypeRef, r *value.Record) string {
	rec, ok := t.Named.(*ir.Record)
	if !ok {
		g.malformed(noHookText, g.at)
		return cppInvalid
	}
	h := g.pl.RecordHook(rec)
	return g.makeCall(rec.Pkg, h.Name, g.hookArgs(h.Members, r, rec.QName()))
}

// hookArgs are a hook's arguments building constant r, each member from its field's constant; a member r holds no constant of (a stored result) is malformed IR, at what.
func (g *gen) hookArgs(members []ir.CppHookMember, r *value.Record, what string) []string {
	args := make([]string, 0, len(members))
	for _, m := range members {
		var v value.Value
		ok := m.Field != nil
		if ok {
			v, ok = ir.FieldValue(r, m.Field.Name)
		}
		if !ok {
			g.malformed(noHookText, what)
			return nil
		}
		args = append(args, g.memberConst(m.Field, v))
	}
	return args
}

// memberConst is a constant as a hook argument of field f.
func (g *gen) memberConst(f *ir.Field, v value.Value) string { return g.builtValue(f.Type, v) }
