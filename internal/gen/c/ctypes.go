package cgen

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// cType is the C type of a getter of t and its alignment on LP64, which orders a view's members (CODEGEN.md §8a.4 CS-07, §8a.5 CS-14, CS-15, CS-16, §8a.6 CS-20): a scalar's, an enum's or kind's type, a ref's key, a nested view by value, a collection's handle; another package's type by its owner's name.
func (g *gen) cType(t ir.TypeRef) (string, int, error) {
	if d, ok := t.Named.(*ir.Dependent); ok {
		align, err := g.viewAlign(d)
		return g.plan(d).ViewName(d), align, err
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
	return g.plan(e).EnumName(e), enumAlign(et), nil
}

func kindCType(g *gen, t ir.TypeRef) (string, int, error) {
	v, ok := t.Named.(*ir.Variant)
	if !ok {
		return "", 0, fmt.Errorf(fmtKindOf, errMalformed, t.Kind)
	}
	return g.plan(v).KindName(v), alignEnum, nil
}

// viewCType is a nested record's or variant's view, held by value (CS-12, CS-20).
func viewCType(g *gen, t ir.TypeRef) (string, int, error) {
	if !viewed(t.Named) {
		return "", 0, fmt.Errorf(fmtKindOf, errMalformed, t.Kind)
	}
	name := g.plan(t.Named).ViewName(t.Named) // first: it reads the graph of the class's own package, whose cuts end its alignment
	align, err := g.viewAlign(t.Named)
	return name, align, err
}

// refCType is a ref's key (CS-15): the id enum of a coded table, or of a table in a baked emit; else its key's type (keyCType).
func refCType(g *gen, t ir.TypeRef) (string, int, error) {
	r := t.Ref
	switch {
	case r == nil:
		return "", 0, fmt.Errorf(fmtKindOf, ErrUnbuilt, t.Kind)
	case r.Pkg != g.p.Name:
		return g.foreignRefCType(t)
	}
	i := slices.IndexFunc(g.p.Values, func(v *ir.Value) bool { return v.Name == r.Value && v.Type.Kind == types.Table })
	if r.Coll != types.CollLet || len(r.Path) > 0 || i < 0 || g.p.Values[i].Type.Elem == nil {
		return g.keyCType(t)
	}
	v := g.p.Values[i]
	if rec, ok := v.Type.Elem.Named.(*ir.Record); ok && (v.Type.Coded != nil || g.e.Mode == ir.ModeBaked) {
		return g.pl.IDName(rec), g.idAlign(v), nil
	}
	return strType, alignPointer, nil
}

// keyCType is the C type of a ref held by its key (CL-04, CS-15): a keyed list's key field's type, whatever let path or field names the list; a string for a table's or a define's.
func (g *gen) keyCType(t ir.TypeRef) (string, int, error) {
	if t.Key != nil && t.Key.Kind != types.String {
		return g.cType(*t.Key)
	}
	return strType, alignPointer, nil
}

// refKey is the key type of a ref held by a key that is no string (CL-04, CS-15), at the leaf of a chain of refs; nil for a string key and for any other type.
func refKey(t *ir.TypeRef) *ir.TypeRef {
	if leaf := ir.RefLeaf(*t); leaf.Kind == types.Ref && leaf.Key != nil && leaf.Key.Kind != types.String {
		return leaf.Key
	}
	return nil
}

// idAlign is the alignment of a table's id: a C enum's, or its typedef's (CS-09).
func (g *gen) idAlign(v *ir.Value) int {
	if v.Type.Coded == nil {
		return enumAlign(enumType{members: make([]enumerator, len(v.IDs))})
	}
	return codedAlign(v.Type.Coded)
}

// codedAlign is the alignment of a coded table's id: a C enum's, or its code type's typedef's (CS-08, CS-09).
func codedAlign(set *ir.IDSet) int {
	et := enumType{codes: &ir.TypeRef{Kind: types.Int, Bits: set.Bits, Signed: set.Signed}}
	for _, c := range set.Codes {
		et.members = append(et.members, enumerator{value: c})
	}
	return enumAlign(et)
}

// foreignRefCType is a ref into another package's collection (CS-15, CS-16): a coded table's id, or a table's of an owner
// whose emit c is baked, sized by its entries (CS-09; DECISIONS 752 (1)); else its key's type.
func (g *gen) foreignRefCType(t ir.TypeRef) (string, int, error) {
	r, set := t.Ref, ir.RefLeaf(t).Coded
	rec, _ := r.Elem.(*ir.Record)
	table := rec != nil && r.Coll == types.CollLet && !r.Keyed && !r.Local && len(r.Path) == 0
	switch {
	case ir.DefinesRef(t):
		return strType, alignPointer, nil
	case table && set != nil:
		return g.planOf(r.Pkg).IDName(rec), codedAlign(set), nil
	case table && g.foreignTable(r) != nil:
		v := g.foreignTable(r)
		return g.planOf(r.Pkg).IDName(rec), enumAlign(enumType{members: make([]enumerator, len(v.IDs))}), nil
	}
	return g.keyCType(t)
}

// foreignTable is the table let r names in another package whose emit c is baked, whose id is the enum of its entry
// positions (CS-09, CS-15); nil otherwise.
func (g *gen) foreignTable(r *ir.RefTarget) *ir.Value {
	ref, e := g.importOf(r.Pkg)
	if ref == nil || e == nil || ref.Package == nil || e.Mode != ir.ModeBaked {
		return nil
	}
	i := slices.IndexFunc(ref.Package.Values, func(v *ir.Value) bool { return v.Name == r.Value && v.Type.Kind == types.Table })
	if i < 0 {
		return nil
	}
	return ref.Package.Values[i]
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
