package clayout

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// IDs is a table's id block (CL-18): its keys, its codes when coded (frame of reference from the smallest),
// its retired bits, its sorted key index and its code-to-position (CL-17). A baked value reads the same
// block, its retired bits being the value's own column; a coded table whose value is not baked has one too.
type IDs struct {
	Table   string
	Keys    *Column
	Codes   *Column
	Retired *Column
	Find    *Lookup
	OfCode  *Lookup
	value   *Value
}

// Enum is an enum's or a variant kind's tables (CS-08): names and wires by position, retired bits, an
// enum's codes under @codes, its FromWire index and its code-to-position (CL-17).
type Enum struct {
	Name     string
	Names    *Column
	Wires    *Column
	Retired  *Column
	Codes    *Column
	FromWire *Lookup
	OfCode   *Lookup
}

// idBlocks are the id blocks of p's table values, in declaration order.
func idBlocks(p *ir.Package, values []*Value) []*IDs {
	var out []*IDs
	for _, v := range p.Values {
		if v.Type.Kind != types.Table {
			continue
		}
		set := v.Type.Coded
		var b *IDs
		if i := slices.IndexFunc(values, func(x *Value) bool { return x.Name == v.Name }); i >= 0 {
			b = values[i].IDs
		} else if set != nil {
			b = &IDs{Table: v.Name, Keys: stringColumn(RoleKey, set.Keys), Retired: boolColumn(set.Retired)}
		}
		if b == nil {
			continue
		}
		if set != nil {
			b.Codes = codeColumn(set.Codes, set.Signed)
		}
		out = append(out, b)
	}
	return out
}

// Declared is what another package's type blocks read of p (DECISIONS 756 (1)): its class graph, its enums' tables and
// its tables' id blocks from their entries, pooled with nothing else; no value and no stored result is laid out, so an
// importer's output does not depend on whether the run selects p.
func Declared(p *ir.Package) *Package {
	out := &Package{Classes: newGraph(p).classes(), IDs: declaredIDs(p), Enums: enumTables(p)}
	out.Pool = newPool(poolStrings(p, out))
	(&encoder{pool: out.Pool}).tables(out)
	return out
}

// declaredIDs are the id blocks of p's tables: a coded table's from its declaration, another's from its entries' keys
// and retired bits (CL-18).
func declaredIDs(p *ir.Package) []*IDs {
	var out []*IDs
	for _, v := range p.Values {
		switch {
		case v.Type.Kind != types.Table:
		case v.Type.Coded != nil:
			set := v.Type.Coded
			out = append(out, &IDs{Table: v.Name, Keys: stringColumn(RoleKey, set.Keys), Retired: boolColumn(set.Retired), Codes: codeColumn(set.Codes, set.Signed)})
		case v.V != nil:
			rows, _ := elements(&v.Type, v.V)
			out = append(out, &IDs{Table: v.Name, Keys: keysColumn(rows), Retired: boolColumn(retiredBits(rows))})
		}
	}
	return out
}

// retiredBits are a table's entries' retired bits, in entry order.
func retiredBits(rows []value.Value) []bool {
	out := make([]bool, 0, len(rows))
	for _, x := range rows {
		e, ok := x.(*value.Record)
		out = append(out, ok && e.Ident != nil && e.Ident.Retired)
	}
	return out
}

// enumTables are the tables of p's enums and variants, in declaration order.
func enumTables(p *ir.Package) []*Enum {
	var out []*Enum
	for _, t := range p.Types {
		switch x := t.(type) {
		case *ir.Enum:
			e := &Enum{Name: x.QName()}
			var names, wires []string
			var retired []bool
			var codes []int64
			for _, m := range x.Members {
				names, wires, retired, codes = append(names, m.Name), append(wires, m.Wire), append(retired, m.Retired), append(codes, m.Code)
			}
			e.Names, e.Wires, e.Retired = stringColumn(RoleName, names), stringColumn(RoleWire, wires), boolColumn(retired)
			if x.Codes != nil {
				e.Codes = codeColumn(codes, x.Codes.Signed)
			}
			out = append(out, e)
		case *ir.Variant:
			var names, wires []string
			var retired []bool
			for _, c := range x.Cases {
				names, wires, retired = append(names, c.Name), append(wires, c.Wire), append(retired, c.Retired)
			}
			out = append(out, &Enum{Name: x.QName(), Names: stringColumn(RoleName, names), Wires: stringColumn(RoleWire, wires), Retired: boolColumn(retired)})
		}
	}
	return out
}

func stringColumn(role Role, strs []string) *Column {
	c := &Column{Role: role, Kind: CellString, Elem: ElemString, Segment: -1}
	for _, s := range strs {
		c.cells = append(c.cells, cell{present: true, str: s})
	}
	return c
}

func boolColumn(bs []bool) *Column {
	c := &Column{Role: RoleRetired, Kind: CellCode, Elem: ElemBool, Segment: -1}
	for _, b := range bs {
		c.cells = append(c.cells, codeCell(boolCode(b)))
	}
	return c
}

// codeColumn is a code table, frame of reference from the smallest code alone (CL-18).
func codeColumn(codes []int64, signed bool) *Column {
	c := &Column{Role: RoleCode, Kind: CellCode, Elem: ElemCode, Segment: -1, signed: signed, noDict: true}
	for _, x := range codes {
		c.cells = append(c.cells, codeCell(twos(x)))
	}
	return c
}

// tables writes the package's id blocks and enum tables and their lookups, each block its own bitmaps.
func (e *encoder) tables(lay *Package) {
	for _, b := range lay.IDs {
		sh := &shared{}
		e.column(b.Table, b.Keys, sh)
		if b.value == nil {
			e.column(b.Table, b.Retired, sh)
		}
		b.Find = sortedIndex(columnKeys(b.Keys), "", fmt.Sprintf(fmtLookup, b.Table, "", nameFind))
		if b.Codes != nil {
			e.column(b.Table, b.Codes, sh)
			// CL-17's "bytes of the table's value" (DECISIONS 737): the array bytes of the value's segment
			// columns, its keys and its codes; no pool byte, no other index, no retired bit beyond the value's.
			others := arrayBytes(b.Keys) + arrayBytes(b.Codes) + valueBytes(b.value)
			b.OfCode = codeIndex(columnKeys(b.Codes), b.Codes.flip(), others, fmt.Sprintf(fmtLookup, b.Table, "", nameOfCode))
		}
	}
	for _, en := range lay.Enums {
		sh := &shared{}
		for _, c := range []*Column{en.Names, en.Wires, en.Retired} {
			e.column(en.Name, c, sh)
		}
		en.FromWire = sortedIndex(columnKeys(en.Wires), "", fmt.Sprintf(fmtLookup, en.Name, nameEnum, nameFind))
		if en.Codes != nil {
			e.column(en.Name, en.Codes, sh)
			en.OfCode = codeIndex(columnKeys(en.Codes), en.Codes.flip(), arrayBytes(en.Codes), fmt.Sprintf(fmtLookup, en.Name, nameEnum, nameOfCode))
		}
	}
}

func columnKeys(c *Column) []key {
	out := make([]key, len(c.cells))
	for r := range out {
		out[r] = c.keyOf(count(r))
	}
	return out
}

func arrayBytes(c *Column) uint64 {
	total := 0
	for _, a := range c.Arrays {
		total += a.Size()
	}
	return count(total)
}

// valueBytes are the bytes of a baked value's segments, 0 for none.
func valueBytes(v *Value) uint64 {
	if v == nil {
		return 0
	}
	total := uint64(0)
	for _, c := range valueColumns(v) {
		total += arrayBytes(c)
	}
	return total
}
