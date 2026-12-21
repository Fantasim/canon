package cgen

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// cType is the C type of a getter of t and its alignment on LP64, which orders a view's members (CODEGEN.md §8a.4 CS-07, §8a.5 CS-14, CS-15, §8a.6 CS-20): a scalar's, an enum's or kind's type, a ref's key, a nested view by value, a collection's handle; another package's type is GEN-C-FOREIGN's.
func (g *gen) cType(t ir.TypeRef) (string, int, error) {
	if t.Named != nil && ir.PkgOf(t.Named) != g.p.Name {
		return "", 0, fmt.Errorf(fmtForeign, ErrUnbuilt, t.Named.QName(), t.Named.QName(), ir.PkgOf(t.Named))
	}
	if d, ok := t.Named.(*ir.Dependent); ok {
		align, err := g.viewAlign(d)
		return g.pl.ViewName(d), align, err
	}
	if fixed, ok := fixedCTypes[t.Kind]; ok {
		return fixed.typ, fixed.align, nil
	}
	if t.Kind == types.Int || t.Kind == types.Float {
		typ, align := numberCType(t)
		return typ, align, nil
	}
	write, ok := cTypes[t.Kind]
	if !ok {
		return "", 0, fmt.Errorf(fmtKindOf, ErrUnbuilt, t.Kind)
	}
	return write(g, t)
}

// fixedCType is a kind's one C type and its alignment.
type fixedCType struct {
	typ   string
	align int
}

// numberCType is an integer's type, int64_t for Int, a sized one's own, or a float's, float or double (CS-07).
func numberCType(t ir.TypeRef) (string, int) {
	switch {
	case t.Kind == types.Float && width(t) == bits32:
		return floatType, bits32 / bitsPerByte
	case t.Kind == types.Float:
		return doubleType, alignPointer
	}
	return intType(width(t), t.Signed || t.Bits == 0), width(t) / bitsPerByte
}

// enumCType is an enum's C type: a C enum's int, or the code type its typedef takes (CS-08).
func enumCType(g *gen, t ir.TypeRef) (string, int, error) {
	e, ok := t.Named.(*ir.Enum)
	if !ok {
		return "", 0, fmt.Errorf(fmtKindOf, errMalformed, t.Kind)
	}
	et := enumType{codes: e.Codes}
	for _, m := range e.Members {
		et.members = append(et.members, enumerator{value: m.Code})
	}
	return g.pl.EnumName(e), enumAlign(et), nil
}

func kindCType(g *gen, t ir.TypeRef) (string, int, error) {
	v, ok := t.Named.(*ir.Variant)
	if !ok {
		return "", 0, fmt.Errorf(fmtKindOf, errMalformed, t.Kind)
	}
	return g.pl.KindName(v), alignEnum, nil
}

// viewCType is a nested record's or variant's view, held by value (CS-12, CS-20).
func viewCType(g *gen, t ir.TypeRef) (string, int, error) {
	if !viewed(t.Named) {
		return "", 0, fmt.Errorf(fmtKindOf, errMalformed, t.Kind)
	}
	align, err := g.viewAlign(t.Named)
	return g.pl.ViewName(t.Named), align, err
}

// refCType is a ref's key (CS-15): the id enum of a coded table, or of a table in a baked emit; else the key, a string, or a keyed list's key field's type.
func refCType(g *gen, t ir.TypeRef) (string, int, error) {
	r := t.Ref
	if r == nil || r.Pkg != g.p.Name {
		return "", 0, fmt.Errorf(fmtKindOf, ErrUnbuilt, t.Kind)
	}
	i := slices.IndexFunc(g.p.Values, func(v *ir.Value) bool { return v.Name == r.Value })
	if r.Coll != types.CollLet || len(r.Path) > 0 || i < 0 || g.p.Values[i].Type.Elem == nil {
		return strType, alignPointer, nil
	}
	v := g.p.Values[i]
	rec, _ := v.Type.Elem.Named.(*ir.Record)
	switch {
	case rec == nil:
	case v.Type.Kind == types.Table && (v.Type.Coded != nil || g.e.Mode == ir.ModeBaked):
		return g.pl.IDName(rec), g.idAlign(v), nil
	case v.Type.KeyedBy != nil:
		if k := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == v.Type.KeyedBy.Name }); k >= 0 {
			return g.cType(rec.Fields[k].Type)
		}
	}
	return strType, alignPointer, nil
}

// idAlign is the alignment of a table's id: a C enum's, or its typedef's (CS-09).
func (g *gen) idAlign(v *ir.Value) int {
	if v.Type.Coded == nil {
		return enumAlign(enumType{members: make([]enumerator, len(v.IDs))})
	}
	et := enumType{codes: &ir.TypeRef{Kind: types.Int, Bits: v.Type.Coded.Bits, Signed: v.Type.Coded.Signed}}
	for _, c := range v.Type.Coded.Codes {
		et.members = append(et.members, enumerator{value: c})
	}
	return enumAlign(et)
}

// enumAlign is a C enum's alignment, or its typedef's code type's (CS-08).
func enumAlign(t enumType) int {
	if len(t.members) == 0 || wide(t) {
		if t.codes == nil {
			return positionBits / bitsPerByte
		}
		return width(*t.codes) / bitsPerByte
	}
	return alignEnum
}

// viewAlign is a view's alignment, from the members its view holds: a record's or case's widest, a variant's or dependent view's at least its tag's (CS-20).
func (g *gen) viewAlign(t ir.Type) (int, error) {
	switch x := t.(type) {
	case *ir.Record:
		return g.classAlign(class{x, x.QName(), x.Doc, x.Fields, x.Methods}, 1)
	case *ir.Variant:
		align := alignEnum
		for _, c := range x.Cases {
			var err error
			if align, err = g.classAlign(class{c, x.QName() + qnameSep + c.Name, c.Doc, c.Fields, c.Methods}, align); err != nil {
				return 0, err
			}
		}
		return align, nil
	}
	return g.dependentAlign(t.(*ir.Dependent))
}

// classAlign is the widest of align and the alignments of the members a class's view holds.
func (g *gen) classAlign(c class, align int) (int, error) {
	ms, _, err := g.members(c)
	for _, m := range ms {
		align = max(align, m.align)
	}
	return align, err
}

// dependentAlign is a dependent view's alignment: its branch's, its arms' and their define values'.
func (g *gen) dependentAlign(d *ir.Dependent) (int, error) {
	align := alignEnum
	for _, br := range d.Branches {
		if br.Type.Kind == types.Never {
			continue
		}
		_, a, err := g.cType(br.Type)
		if err != nil {
			return 0, err
		}
		if br.Type.Kind == types.Ref && ir.DefineTarget(br.Type) != nil {
			a = alignPointer
		}
		align = max(align, a)
	}
	return align, nil
}
