package cppgen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// idTable is a public table value with its row record: it has an id enum (CODEGEN.md §5.3).
type idTable struct {
	v   *ir.Value
	rec *ir.Record
}

// idTables are the package's public table values, emitted or not, in declaration order (CODEGEN.md §5.3).
func (g *gen) idTables() []idTable {
	var out []idTable
	for _, v := range g.p.Values {
		if v.Type.Kind != types.Table || v.Type.Elem == nil {
			continue
		}
		if rec, ok := v.Type.Elem.Named.(*ir.Record); ok {
			out = append(out, idTable{v: v, rec: rec})
		}
	}
	return out
}

// idEnums write, after the branch enums, the id of each table that has one: a baked emit's positional id enum, its keys in entry order, retired ones included, with the declarations of ToWire and <Rec>IdFromWire, which the source defines, and the deleted to_json and from_json pair; and a coded table's id in every mode, closed or opened (CODEGEN.md §2.7, §5.3, §7.1, §7.3; DECISIONS 383, 619).
func (g *gen) idEnums() {
	for _, it := range g.idTables() {
		if !g.hasID(it.v) {
			continue
		}
		leave := g.enter(it.v.Name)
		s := g.idSpec(it)
		switch {
		case g.openID(it.v):
			g.openEnum(s)
		case it.v.Type.Coded != nil:
			g.enum(s)
		default:
			g.positionalID(it, s)
		}
		leave()
	}
}

// positionalID writes a baked table's id enum, whose underlying value is the entry position (CODEGEN.md §5.3, T15, T17).
func (g *gen) positionalID(it idTable, s enumSpec) {
	g.doc(0, fmt.Sprintf(idEnumDocFormat, it.v.Name))
	g.h.printf(enumOpenFormat, s.name, s.underlying)
	for _, m := range s.members {
		g.h.linef(1, enumMemberFormat, m.name)
	}
	g.h.line(closeClass)
	g.h.blank()
	fromWire := g.pl.EnumHelpers(s.name).FromWire
	g.h.printf(declFormat, fmt.Sprintf(nameSigFormat, ir.CppToWire, s.name))
	g.h.printf(declFormat, fmt.Sprintf(retiredSigFormat, s.name))
	g.h.printf(declFormat, fmt.Sprintf(idFromWireSigFormat, s.name, fromWire))
	g.deletedJSON(s.name, fmt.Sprintf(idJSONDocFormat, fromWire))
	g.h.blank()
}

// hasID reports a table value whose id this emit declares: every table's in a baked emit, a coded table's in every mode (CODEGEN.md §5.3, DECISIONS 619).
func (g *gen) hasID(v *ir.Value) bool { return g.baked() || v.Type.Coded != nil }

// openID reports a coded table value this types emit opens (CODEGEN.md §2.1, §5.3; DECISIONS 619).
func (g *gen) openID(v *ir.Value) bool { return v.Type.Coded != nil && ir.OpenID(g.emit, v) }

// idSpec is the id enum of a table: its keys in entry order, retired ones included; a coded table's carries each entry's code, typed as its code field, and its strategy, an opened one's keys being its wires (CODEGEN.md §5.2, §5.3; DECISIONS 619, 620).
func (g *gen) idSpec(it idTable) enumSpec {
	s := enumSpec{name: g.pl.IDName(it.rec), underlying: underlying(nil, len(it.v.IDs)), id: true}
	set := it.v.Type.Coded
	if set == nil {
		for i, id := range it.v.IDs {
			s.members = append(s.members, enumMember{name: g.pl.IDMember(id), wire: id, retired: ir.EntryRetired(it.v, i)})
		}
		return s
	}
	code := ir.TypeRef{Kind: types.Int, Bits: set.Bits, Signed: set.Signed}
	s.codes, s.underlying, s.index, s.plainWires = &code, intType(code), set.Index, g.openID(it.v)
	if !s.plainWires { // a closed coded id's T15c (CODEGEN.md §2.5)
		s.doc = fmt.Sprintf(codedIDDocFormat, it.v.Name, g.pl.EnumHelpers(s.name).Ordinal)
	}
	for i, key := range set.Keys {
		s.members = append(s.members, enumMember{name: g.pl.IDMember(key), canon: key, wire: key, code: set.Codes[i], retired: set.Retired[i]})
	}
	return s
}

// idFromWires define each id's tables and helpers in the .gen.cpp: a positional id enum's ToWire, an array of its keys by position, then <Rec>IdFromWire, a binary search of the positions sorted by key; a coded id's as a closed or an opened @codes enum's, through its ordinal (CODEGEN.md §5.2, §5.3, §7.1; DECISIONS 383, 430, 619).
func (g *gen) idFromWires() {
	for _, it := range g.idTables() {
		if !g.hasID(it.v) {
			continue
		}
		s := g.idSpec(it)
		switch {
		case g.openID(it.v):
			g.openDefinitions(s)
			continue
		case it.v.Type.Coded != nil:
			g.closedDefinitions(s)
			continue
		}
		h := g.pl.EnumHelpers(s.name)
		g.enumTables(s)
		pos := fmt.Sprintf(staticCastFormat, cppSize, enumArg)
		wires, order := detailPrefix+h.Wires, detailPrefix+h.ByWire
		g.c.printf(byOrdinalText, fmt.Sprintf(nameSigFormat, ir.CppToWire, s.name), pos, wires)
		g.c.printf(retiredText, fmt.Sprintf(retiredSigFormat, s.name), detailPrefix+h.Retired, pos)
		hit := fmt.Sprintf(staticCastFormat, s.name, fmt.Sprintf(indexFormat, order, loVar))
		g.c.write(byWireSearch(fmt.Sprintf(idFromWireSigFormat, s.name, h.FromWire), keyParam, wires, order, hit))
	}
}

// declareBakedNames declares the emit's ids and their FromWire (a coded table's in every mode), then a baked emit's value accessors (CODEGEN.md §3.5, §5.3, §5.9).
func (g *gen) declareBakedNames() {
	for _, it := range g.idTables() {
		if g.hasID(it.v) {
			name := g.pl.IDName(it.rec)
			g.declare(name, it.v.Name)
			g.declare(g.pl.EnumHelpers(name).FromWire, it.v.Name)
		}
	}
	if !g.baked() {
		return
	}
	for _, v := range g.values {
		for _, r := range g.valueReaders(v) {
			g.declare(r.name, v.Name)
		}
	}
}

// declareJSONHooks reserves the names of the deleted nlohmann hooks while a baked table has an id enum, a closed coded id exists, or any enum, kind or branch enum has positions for values (CODEGEN.md §3.5, §5.2, §5.3; DECISIONS 379, 402, 619).
func (g *gen) declareJSONHooks() {
	origin := g.pl.JSONHooksOrigin()
	for _, it := range g.idTables() {
		if origin == "" && it.v.Type.Coded != nil && !g.openID(it.v) { // a closed coded id has the pair in every mode (CODEGEN.md §5.3)
			origin = it.v.Name
		}
	}
	if origin == "" {
		return
	}
	g.declare(toJSONName, origin)
	g.declare(fromJSONName, origin)
}
