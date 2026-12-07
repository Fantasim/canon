package cppgen

import (
	"cmp"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// member is a private storage member of a class: its declaration and its alignment (CODEGEN.md §7.2).
type member struct {
	decl  string
	align int
}

// storageOrder orders a class's or its opt_t's members by alignment, 8, 4, 2, then 1 byte, declaration order within one (CODEGEN.md §7.2).
func storageOrder(members []member) []member {
	out := slices.Clone(members)
	slices.SortStableFunc(out, func(a, b member) int { return cmp.Compare(b.align, a.align) })
	return out
}

// alignKinds is the alignment of each storage kind (CODEGEN.md §4, §7.2): a pointer's for a string, a container and a Duration; a width's for a number or an enum; a class's its widest member's. It is filled in init: its handlers recurse through alignOf.
var alignKinds map[types.Kind]func(*gen, ir.TypeRef) int

func init() {
	alignKinds = map[types.Kind]func(*gen, ir.TypeRef) int{
		types.Bool:        func(*gen, ir.TypeRef) int { return alignByte },
		types.Int:         func(_ *gen, t ir.TypeRef) int { return t.Bits / bitsPerByte },
		types.Float:       func(_ *gen, t ir.TypeRef) int { return t.Bits / bitsPerByte },
		types.Enum:        (*gen).enumAlign,
		types.VariantKind: (*gen).kindAlign,
		types.Ref:         (*gen).refAlign,
		types.Record:      (*gen).namedAlign,
		types.Variant:     (*gen).namedAlign,
		types.TypeApp:     (*gen).namedAlign,
		types.Optional:    (*gen).elemAlign,
	}
}

// alignOf is the alignment of the storage of t (alignKinds); a pointer's for the kinds a pointer-sized handle holds.
func (g *gen) alignOf(t ir.TypeRef) int {
	if f, ok := alignKinds[t.Kind]; ok {
		return f(g, t)
	}
	return alignWord
}

// enumBytes is the width of an enum's underlying type (underlying): its @codes type's, else the smallest of uint8_t, uint16_t, uint32_t holding n positions; its alignment too.
func enumBytes(codes *ir.TypeRef, n int) int {
	switch {
	case codes != nil:
		return codes.Bits / bitsPerByte
	case n <= maxUint8Members:
		return alignByte
	case n <= maxUint16Members:
		return alignTwo
	}
	return alignFour
}

// enumAlign is an enum's underlying width, an opened enum's class holding a string.
func (g *gen) enumAlign(t ir.TypeRef) int {
	e, ok := t.Named.(*ir.Enum)
	if !ok || g.open(e) {
		return alignWord
	}
	return enumBytes(e.Codes, len(e.Members))
}

// kindAlign is a variant kind enum's width.
func (g *gen) kindAlign(t ir.TypeRef) int {
	v, ok := t.Named.(*ir.Variant)
	if !ok {
		return alignWord
	}
	return enumBytes(nil, len(v.Cases))
}

// refAlign is a ref's key's: a table id enum's width, its entry count known for a table of this package only (another package's taken as uint32_t's), else its key type's.
func (g *gen) refAlign(t ir.TypeRef) int {
	if _, id := g.idEnum(t); id {
		if v := g.ownTable(t.Ref.Value); v != nil && t.Ref.Pkg == g.p.Name {
			return enumBytes(nil, len(v.IDs))
		}
		return alignFour
	}
	if t.Key == nil {
		return alignWord
	}
	return g.alignOf(*t.Key)
}

// ownTable is the table value of this package named name, nil for none.
func (g *gen) ownTable(name string) *ir.Value {
	for _, it := range g.idTables() {
		if it.v.Name == name {
			return it.v
		}
	}
	return nil
}

// elemAlign is an optional element's: its element's.
func (g *gen) elemAlign(t ir.TypeRef) int {
	if t.Elem == nil {
		return alignWord
	}
	return g.alignOf(*t.Elem)
}

// namedAlign is a class's: its widest member's, computed once per class; a class reached again while computed holds itself through a std::unique_ptr.
func (g *gen) namedAlign(t ir.TypeRef) int {
	if a, ok := g.aligns[t.Named]; ok {
		return a
	}
	g.aligns[t.Named] = alignWord
	a := alignByte
	switch x := t.Named.(type) {
	case *ir.Record:
		a = g.shapeAlign(class{rec: x})
	case *ir.Variant:
		for _, cs := range x.Cases {
			a = max(a, g.shapeAlign(class{variant: x, cs: cs}))
		}
	case *ir.Dependent:
		a = g.dependentAlign(x)
	}
	g.aligns[t.Named] = a
	return a
}

// dependentAlign is a dependent type's class's: its branches' storage, and its define value's.
func (g *gen) dependentAlign(d *ir.Dependent) int {
	a := alignByte
	for _, b := range d.Branches {
		if b.Type.Kind != types.Never {
			a = max(a, g.alignOf(b.Type))
		}
	}
	if g.pl.Dependent(d).DefineValue != "" {
		a = alignWord
	}
	return a
}

// shapeAlign is the widest alignment among a record's or case's members: its fields, a ref's resolved entries, its stored results, a table row's id.
func (g *gen) shapeAlign(c class) int {
	fields, fns := c.shape()
	a := alignByte
	for _, f := range fields {
		switch {
		case f.Input != nil || f.Optional && f.Type.Kind == types.Never:
		case g.boxed[f] || g.pl.Resolves(f.Type, c.key()):
			a = alignWord
		default:
			a = max(a, g.alignOf(f.Type))
		}
	}
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated {
			t, _ := resultType(fn.Result)
			a = max(a, g.alignOf(t))
		}
	}
	if c.rec != nil && g.entries[c.rec] {
		a = max(a, g.idAlign(c.rec))
	}
	return a
}

// idAlign is a table row's id member's: a coded id's code width in every mode, its id enum's width in a baked emit, else a String's.
func (g *gen) idAlign(rec *ir.Record) int {
	if v := g.codedTable(rec); v != nil { // its code's width (CODEGEN.md §5.3)
		return v.Type.Coded.Bits / bitsPerByte
	}
	if !g.baked() || g.pl.NestedRow(rec) {
		return alignWord
	}
	for _, it := range g.idTables() {
		if it.rec == rec {
			return enumBytes(nil, len(it.v.IDs))
		}
	}
	return alignWord
}
