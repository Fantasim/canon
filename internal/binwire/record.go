package binwire

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// record is a record value: its bit area, its fields, its stored functions (BINARY.md §4.5); a record type applied to arguments binds them, read where the record stands, for the dependent types of its fields (member.go).
func (e *encoder) record(t *ir.TypeRef, v value.Value) error {
	r, ok := v.(*value.Record)
	rec, isRec := t.Named.(*ir.Record)
	if !ok || !isRec || !sameClass(r.T, rec.Pkg, rec.Name, "") {
		return mismatch(t, v)
	}
	params, err := e.argsOf(t.Args)
	if err != nil {
		return err
	}
	return e.class(rec, rec.Fields, rec.Methods, r, scope{rec: r, params: params})
}

// variant is the uvarint of its case's ordinal, retired cases counted, then the case's fields (BINARY.md §4.6).
func (e *encoder) variant(t *ir.TypeRef, v value.Value) error {
	r, ok := v.(*value.Record)
	vt, isVariant := t.Named.(*ir.Variant)
	if _, isCase := caseOf(r); !ok || !isVariant || !isCase {
		return mismatch(t, v)
	}
	for i, c := range vt.Cases {
		if sameClass(r.T, vt.Pkg, vt.Name, c.Name) {
			e.uvarint(uint64(i))
			return e.class(c, c.Fields, c.Methods, r, scope{rec: r})
		}
	}
	return mismatch(t, v)
}

// caseValue is a value of a case type: the case's fields, no ordinal (BINARY.md §4.6).
func (e *encoder) caseValue(t *ir.TypeRef, v value.Value) error {
	r, ok := v.(*value.Record)
	vt, isVariant := t.Named.(*ir.Variant)
	if !ok || !isVariant || t.Case == nil || !sameClass(r.T, vt.Pkg, vt.Name, t.Case.Name) {
		return mismatch(t, v)
	}
	return e.class(t.Case, t.Case.Fields, t.Case.Methods, r, scope{rec: r})
}

// caseOf is the case a record value of a variant is.
func caseOf(r *value.Record) (*types.CaseType, bool) {
	if r == nil || r.T == nil {
		return nil, false
	}
	c, ok := r.T.Base().(*types.CaseType)
	return c, ok
}

// sameClass reports a record value of the record pkg.name, or, with a case name, of that case of the variant pkg.name.
func sameClass(t types.Type, pkg, name, kase string) bool {
	if t == nil {
		return false
	}
	switch d := t.Base().(type) {
	case *types.RecordType:
		return kase == "" && d.Pkg == pkg && d.Name == name
	case *types.AppliedRecord:
		return kase == "" && d.Rec.Pkg == pkg && d.Rec.Name == name
	case *types.CaseType:
		return d.Name == kase && d.Variant.Pkg == pkg && d.Variant.Name == name
	}
	return false
}

// class writes the bit area, then the body, of record value r of a class with fields and fns, in scope sc.
func (e *encoder) class(class any, fields []*ir.Field, fns []*ir.ExportFn, r *value.Record, sc scope) error {
	if len(r.Fields) != len(fields) {
		return mismatch(&ir.TypeRef{Kind: types.Record}, r)
	}
	stored := storedFns(fns)
	res, err := e.results(r, stored)
	if err != nil {
		return err
	}
	for i, fn := range stored {
		if res[i].Name != fn.Name {
			return fmt.Errorf(fmtAt, ErrInternal, whyStored)
		}
	}
	plan := e.plans.of(class, fields, fns)
	e.bits(bitArea(plan, r, fields, stored, res))
	outer := e.sc
	e.sc = sc
	e.sc.home = r
	defer func() { e.sc = outer }()
	if err := e.fields(fields, r); err != nil {
		return err
	}
	return e.stored(stored, res)
}

// bitArea is the plan's bits for r: a presence bit set for a present value, a value bit for a true Bool (BINARY.md §4.5).
func bitArea(plan *Plan, r *value.Record, fields []*ir.Field, stored []*ir.ExportFn, res []wire.Fn) []bool {
	bits := make([]bool, plan.Bits)
	at, fn := 0, 0
	for _, s := range plan.Slots {
		if s.Field != nil {
			at += slices.Index(fields[at:], s.Field)
			setBits(bits, s, r.Fields[at])
			continue
		}
		fn += slices.Index(stored[fn:], s.Fn)
		setBits(bits, s, res[fn].Result)
	}
	return bits
}

// setBits sets s's presence bit for a present v and its value bit for a true Bool v.
func setBits(bits []bool, s Slot, v value.Value) {
	if s.Presence >= 0 {
		bits[s.Presence] = !isNone(v)
	}
	if b, ok := v.(*value.Bool); ok && s.Value >= 0 {
		bits[s.Value] = b.V
	}
}

// fields writes each non-input field in declaration order but a Bool and a none, one level below (BINARY.md §4.5).
func (e *encoder) fields(fields []*ir.Field, r *value.Record) error {
	for i, f := range fields {
		if err := e.field(f, r.Fields[i]); err != nil {
			return err
		}
	}
	return nil
}

// field writes the value v of a non-input field one level below; an input, an optional field's none and a Bool, which the bit area holds, write nothing, a Bool its type made Never by a none argument being ErrInternal (noneIn). A required field whose type is optional (an expansion `T?`) writes its none (BINARY.md §4.3).
func (e *encoder) field(f *ir.Field, v value.Value) error {
	var err error
	switch {
	case f.Input != nil || isNone(v) && f.Optional:
		return nil
	case f.Type.Kind == types.Bool:
		err = e.noneIn(f.Type.NoneArgs)
	case f.Enc == types.EncBits:
		return e.below(fieldStep(f.Name), func() error { return e.bitsMask(&f.Type, v) })
	default:
		err = e.child(&f.Type, v, fieldStep(f.Name))
	}
	if err != nil {
		return fmt.Errorf(fmtAt, err, f.Name)
	}
	return nil
}

// stored writes each stored fn in declaration order but a Bool or none result without parameter, which the bit area holds: a result as its type's value, its outer `?` removed, a lookup per §4.12 (BINARY.md §4.5).
func (e *encoder) stored(fns []*ir.ExportFn, res []wire.Fn) error {
	for i, fn := range fns {
		if len(fn.Params) > 0 {
			if err := e.below(fnStep(fn.Name), func() error { return e.lookup(fn, res[i]) }); err != nil {
				return err
			}
			continue
		}
		_, base := optionalOf(&fn.Result)
		if base.Kind == types.Bool || isNone(res[i].Result) {
			continue
		}
		if err := e.child(base, res[i].Result, fnStep(fn.Name)); err != nil {
			return err
		}
	}
	return nil
}

// bitsMask is an `enc=bits` list of members: the uvarint of their codes' OR, WIRE.md §5.3's integer (BINARY.md §4.2).
func (e *encoder) bitsMask(t *ir.TypeRef, v value.Value) error {
	if err := e.judgeDepth(t); err != nil {
		return err
	}
	l, ok := v.(*value.List)
	if !ok || t.Elem == nil {
		return mismatch(t, v)
	}
	en, isEnum := t.Elem.Named.(*ir.Enum)
	if !isEnum {
		return mismatch(t, v)
	}
	var mask int64
	for _, x := range l.Elems {
		m, ok := x.(*value.Member)
		if !ok || m.Index < 0 || m.Index >= len(en.Members) || en.Members[m.Index].Code < 0 {
			return mismatch(t.Elem, x)
		}
		mask |= en.Members[m.Index].Code
	}
	e.uvarint(uint64(mask))
	return nil
}
