package gogen

import (
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// recordLit builds the record of a literal or a copy through its make hook and returns a pointer to it (CONFORMANCE.md §2.6; DECISIONS 527 (D-RECRESULT)): each written field is computed and stored, checked, in the order written, then the hook takes every field in declaration order, an unwritten one its constant default or none.
func (t *tr) recordLit(x *ir.RecordLit, b *lines) string {
	rec, ok := x.T.Named.(*ir.Record)
	if !ok || x.T.Kind != types.Record {
		t.g.failf(ErrMalformed, recordFormat, kindText(x.T.Kind), t.g.at)
		return nilLit
	}
	hook := t.g.names.RecordHook(rec)
	if !hook.Written {
		t.g.failf(ErrMalformed, noHookFormat, rec.QName(), t.g.at)
		return nilLit
	}
	written := map[int]optVal{}
	for _, f := range x.Fields {
		if f.Index < 0 || f.Index >= len(rec.Fields) {
			t.g.failf(ErrMalformed, fieldIndexFormat, f.Index, rec.QName(), t.g.at)
			return nilLit
		}
		written[f.Index] = t.field(rec.Fields[f.Index], f.X, x.Copy, b)
	}
	args := t.hookArgs(rec, hook, written)
	r := t.p.temp(t.g, tempRaw)
	b.add(defineFormat, r, t.g.qualify(rec.Pkg, hook.Name)+callArgs(args))
	return ampersand + r
}

// field is the value of field f, computed and stored at f's type: a copy checks nothing, a record is its own pointer, an optional is stored only when present (EVALUATION.md §4.3).
func (t *tr) field(f *ir.Field, x ir.PExpr, copied bool, b *lines) optVal {
	v := t.val(x, b)
	switch {
	case copied || f.Type.Kind == types.Record:
		return v
	case v.ok == "":
		tmp := t.p.temp(t.g, tempLocal)
		b.put(t.decl(tmp, x, t.g.storeChecks(f.Type, v.v)))
		return optVal{v: tmp}
	}
	tmp, ok := t.p.temp(t.g, tempLocal), t.p.temp(t.g, tempLocal)
	b.add(varFormat, tmp, t.g.pureType(f.Type))
	b.add(varFormat, ok, goBool)
	b.add(assignPairFormat, tmp, ok, v.v, v.ok)
	t.checkPresent(tmp, ok, t.g.storeChecks(f.Type, tmp), b)
	return optVal{tmp, ok}
}

// hookArgs are the arguments of rec's make hook, one group per stored field in the hook's order (CODEGEN.md §5.14).
func (t *tr) hookArgs(rec *ir.Record, hook ir.GoHook, written map[int]optVal) []string {
	var args []string
	for _, hs := range hook.Slots {
		if hs.Field == nil {
			t.g.failf(ErrMalformed, storedFnFormat, rec.QName(), t.g.at)
			continue
		}
		i := slices.Index(rec.Fields, hs.Field)
		s := viewSlot(t.g.newSlot(rec.QName()+dot+hs.Field.Name, hs.Slot))
		v, isWritten := written[i]
		args = append(args, t.slotArgs(s, hs.Field, v, isWritten)...)
	}
	return args
}

// slotArgs are one field's hook arguments: the written value as the slot stores it, else the field's constant default, else none.
func (t *tr) slotArgs(s *slot, f *ir.Field, v optVal, written bool) []string {
	var parts []pair
	switch {
	case written && s.OK:
		parts = []pair{{s.Store, t.g.fromPure(f.Type, v.v)}, {s.OKStore, v.ok}}
	case written:
		parts = []pair{{s.Store, t.g.fromPure(f.Type, v.v)}}
	case f.Default != nil:
		parts = t.g.assign(s, f.Default)
	}
	ms := t.g.storage(s)
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = t.g.hookZero(s, m)
		if j := slices.IndexFunc(parts, func(p pair) bool { return p.name == m.name }); j >= 0 {
			out[i] = parts[j].expr
		}
	}
	return out
}
