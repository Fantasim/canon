package cgen

import (
	"fmt"
	"slices"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// ids writes, for each table of the package in declaration order, its id (CODEGEN.md §8a.4 CS-09, §2.7): a coded table's is the enum of its codes in every mode, with T15c and its helpers; a baked emit's other tables' the enum of their entry positions, with T15; in types mode another table has no enum, its id being a canon_str key.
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
				return fmt.Errorf(fmtWrap, err, v.Name)
			}
		case g.e.Mode == ir.ModeBaked:
			if err := g.positionID(v, rec); err != nil {
				return fmt.Errorf(fmtWrap, err, v.Name)
			}
		}
	}
	return nil
}

// idLayout is the id block clayout laid out for table v (CL-18).
func (g *gen) idLayout(v *ir.Value) (*clayout.IDs, error) {
	for _, ids := range g.lay.IDs {
		if ids.Table == v.Name {
			return ids, nil
		}
	}
	return nil, fmt.Errorf(fmtWrap, errMalformed, v.Name)
}

// codedID is a coded table's id: its keys in entry order at their codes, the codes' type a typedef when one lies outside int32_t, its count, its code-to-position and ToPosition, ToWire, FromWire, IsRetired and FromCode on CL-18's tables (CS-08, CS-09).
func (g *gen) codedID(v *ir.Value, rec *ir.Record) error {
	set := v.Type.Coded
	ids, err := g.idLayout(v)
	if err != nil || len(set.Codes) != len(set.Keys) {
		return fmt.Errorf(fmtWrap, errMalformed, v.Name)
	}
	name := g.pl.IDName(rec)
	doc := fmt.Sprintf(codedIDDoc, v.Name, g.pl.Helper(name, cruntime.CToPosition))
	t := enumType{name: name, doc: doc, codes: &ir.TypeRef{Kind: types.Int, Bits: set.Bits, Signed: set.Signed}}
	for i, key := range set.Keys {
		t.members = append(t.members, enumerator{name: g.pl.IDMember(rec, key), value: set.Codes[i]})
	}
	b := g.open(name)
	g.enumDecl(&b.h, t)
	b.h.line(0, countFormat, g.pl.IDCount(rec), len(t.members))
	tab := &table{typ: name, ordinal: g.pl.IDOrdinalOfCode(rec), n: len(t.members), codes: t.codes, codeCol: ids.Codes}
	tab.wires, tab.retired, tab.find, tab.ofCode = ids.Keys, ids.Retired, ids.Find, ids.OfCode
	g.own(b, arraysOf([]*clayout.Column{ids.Keys, ids.Retired}, ids.Find))
	g.own(b, arraysOf([]*clayout.Column{ids.Codes}, ids.OfCode))
	if err := g.tableHelpers(b, tab, len(t.members)); err != nil {
		return err
	}
	g.exposeIDs(b, ids)
	g.close(b)
	if g.e.Mode == ir.ModeData {
		g.codeReads[rec], err = codeInOrder(b, tab, set.Codes)
	}
	return err
}

// codeInOrder is how a data emit's reader reads the i-th of a coded table's codes, ascending, from the closed id block b (CODEGEN.md §8a.12 CBR-02): by position when the entries are in that order, else through the index its code-to-position searches; "" when b holds no such order.
func codeInOrder(b *block, t *table, codes []int64) (string, error) {
	at, err := cruntime.CParamIndex, error(nil)
	if !slices.IsSorted(codes) {
		if t.ofCode.Form == clayout.FormDirect {
			return "", nil
		}
		at, err = lookupAt(b, t.ofCode, at, false)
	}
	if t.n == 0 || err != nil {
		return "", err
	}
	code, err := read(b, t.codeCol, at, false)
	if err != nil {
		return "", err
	}
	return code[0], nil
}

// exposeIDs marks, in a baked emit, the id block's arrays its table value's accessors read: keys, retired bits, the key index, the codes (CL-18); the keys' arrays but their lengths hold the pool's places, never merged in the header (DECISIONS 757).
func (g *gen) exposeIDs(b *block, ids *clayout.IDs) {
	if g.e.Mode != ir.ModeBaked {
		return
	}
	g.expose(b, arraysOf([]*clayout.Column{ids.Keys, ids.Retired, ids.Codes}, ids.Find))
	for _, a := range ids.Keys.Arrays {
		if ca, ok := b.byName[a.Name]; ok && a.Kind != clayout.ArrayLengths {
			ca.pooled = true
		}
	}
}

// positionID is a baked table's id: its keys in entry order at their positions and its count, a type block (CS-09), with ToWire, FromWire and IsRetired on CL-18's tables, its retired bits the value's own column.
func (g *gen) positionID(v *ir.Value, rec *ir.Record) error {
	name := g.pl.IDName(rec)
	t := enumType{name: name, doc: fmt.Sprintf(positionIDDoc, v.Name, g.pl.Helper(name, cruntime.CToWire))}
	for i, key := range v.IDs {
		t.members = append(t.members, enumerator{name: g.pl.IDMember(rec, key), value: int64(i)})
	}
	ids, err := g.idLayout(v)
	if err != nil {
		return err
	}
	b := g.open(name)
	g.enumDecl(&b.h, t)
	b.h.line(0, countFormat, g.pl.IDCount(rec), len(t.members))
	tab := &table{typ: name, n: len(t.members), wires: ids.Keys, retired: ids.Retired, find: ids.Find}
	g.own(b, arraysOf([]*clayout.Column{ids.Keys, ids.Retired}, ids.Find))
	if err := g.tableHelpers(b, tab, len(t.members)); err != nil {
		return err
	}
	g.exposeIDs(b, ids)
	g.close(b)
	return nil
}
