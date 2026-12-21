package cgen

import (
	"fmt"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// ids writes, for each table of the package in declaration order, its id (CODEGEN.md §8a.4 CS-09, §2.7): a coded table's is the enum of its codes in every mode, with T15c; a baked emit's other tables' the enum of their entry positions, with T15; in types mode another table has no enum, its id being a canon_str key.
func (g *gen) ids() error {
	for _, v := range g.p.Values {
		if v.Type.Kind != types.Table || v.Type.Elem == nil {
			continue
		}
		rec, ok := v.Type.Elem.Named.(*ir.Record)
		switch {
		case !ok:
		case v.Type.Coded != nil:
			if err := g.codedID(v, rec); err != nil {
				return err
			}
		case g.e.Mode == ir.ModeBaked:
			if err := g.positionID(v, rec); err != nil {
				return err
			}
		}
	}
	return nil
}

// codedID is a coded table's id: its keys in entry order at their codes, the codes' type a typedef when one lies outside int32_t (CS-08, CS-09).
func (g *gen) codedID(v *ir.Value, rec *ir.Record) error {
	set := v.Type.Coded
	if len(set.Codes) != len(set.Keys) {
		return fmt.Errorf(fmtWrap, errMalformed, v.Name)
	}
	name := g.pl.IDName(rec)
	t := enumType{name: name, doc: fmt.Sprintf(codedIDDoc, v.Name, g.pl.Helper(name, cruntime.CToPosition)),
		codes: &ir.TypeRef{Kind: types.Int, Bits: set.Bits, Signed: set.Signed}}
	for i, key := range set.Keys {
		t.members = append(t.members, enumerator{name: g.pl.IDMember(rec, key), value: set.Codes[i]})
	}
	return g.idBlock(t, rec)
}

// positionID is a baked table's id: its keys in entry order at their positions (CS-09).
func (g *gen) positionID(v *ir.Value, rec *ir.Record) error {
	name := g.pl.IDName(rec)
	t := enumType{name: name, doc: fmt.Sprintf(positionIDDoc, v.Name, g.pl.Helper(name, cruntime.CToWire))}
	for i, key := range v.IDs {
		t.members = append(t.members, enumerator{name: g.pl.IDMember(rec, key), value: int64(i)})
	}
	return g.idBlock(t, rec)
}

// idBlock writes an id's enum and its count, pfx_k<Rec>IdCount (CS-09).
func (g *gen) idBlock(t enumType, rec *ir.Record) error {
	if err := g.enumBlock(t); err != nil {
		return err
	}
	g.h.line(0, countFormat, g.pl.IDCount(rec), len(t.members))
	g.h.blank()
	return nil
}
