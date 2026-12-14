package cppgen

import (
	_ "embed"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// nestedRecord is the record a table field holds, its holder's own or another package's, whose rows are then the holder's row class (CODEGEN.md §4.2, §5.9).
func (g *gen) nestedRecord(t ir.TypeRef) *ir.Record {
	if t.Elem != nil {
		if rec, ok := t.Elem.Named.(*ir.Record); ok {
			return rec
		}
	}
	g.malformed(tableFieldText, g.at)
	return &ir.Record{}
}

// tableStorage is a table field's storage, a canon::KeyedList of its rows by id, a string in every mode this generator writes (CODEGEN.md §4.2, §5.3).
func (g *gen) tableStorage(t ir.TypeRef) string {
	return fmt.Sprintf(keyedListFormat, cppString, g.rowClass(g.nestedRecord(t)))
}

// nestedRows marks the records a table field holds as entries (an id and a retired flag) and befriends the classes decoding them, which set both (CODEGEN.md §4.2, §5.3).
func (g *gen) nestedRows() {
	for _, c := range g.declared() {
		fields, _ := c.shape()
		for _, f := range fields {
			walkTypeRef(f.Type, func(t ir.TypeRef) { g.markRow(c, t) })
		}
	}
	for _, t := range g.pl.Foreign().Tables {
		g.entries[t.Record] = true // a row of another package's table: its reader checks $id and $retired (WIRE.md §5.7)
	}
}

// markRow marks the row record of t when it is a table field of class c.
func (g *gen) markRow(c class, t ir.TypeRef) {
	if t.Kind != types.Table || t.Elem == nil {
		return
	}
	rec, ok := t.Elem.Named.(*ir.Record)
	if ok && rec.Pkg != g.p.Name {
		g.entries[rec] = true // its reader checks $id and $retired (WIRE.md §5.7)
		if friend := g.className(c); !slices.Contains(g.rowFriends[rec], friend) {
			g.rowFriends[rec] = append(g.rowFriends[rec], friend)
		}
		return
	}
	if !ok || !g.pl.NestedRow(rec) {
		return
	}
	g.entries[rec] = true
	if friend := g.className(c); friend != g.typeName(rec) && !slices.Contains(g.pairsFriends[rec], friend) {
		g.pairsFriends[rec] = append(g.pairsFriends[rec], friend)
	}
}

// walkTypeRef calls visit on t and the types it is made of.
func walkTypeRef(t ir.TypeRef, visit func(ir.TypeRef)) {
	visit(t)
	for _, part := range []*ir.TypeRef{t.Elem, t.Key} {
		if part != nil {
			walkTypeRef(*part, visit)
		}
	}
}

// The text a nested table's read opens with, and closes with once its rows are decoded (WIRE.md §5.7).
var (
	//go:embed text/nested_table.txt
	nestedTableText string
	//go:embed text/nested_table_close.txt
	nestedTableCloseText string
)

// decodeNested reads a nested table: an object keyed by entry id, each row decoded as its record, with its key as its id and its `$retired` its retired flag (WIRE.md §5.7).
func (g *gen) decodeNested(depth int, src, key string, l leaf) {
	rec := g.nestedRecord(l.t)
	elem, d := g.rowClass(rec), depth
	// the rows built without their opt_t() defaults (CODEGEN.md §5.14)
	g.c.textf(depth, nestedTableText, key, d, src, elem, g.decodeFunc(*l.t.Elem), g.blankArg(elem, l.t.Elem.Named))
	if owner := g.owner(); owner != g.p.Name { // another package's table: its rows through their holder's hook (§5.14)
		row := fmt.Sprintf(tableRowFormat, d)
		base := fmt.Sprintf(moveFormat, g.rowBase(row, rec))
		args := []string{base, fmt.Sprintf(tableKeyFormat, d), fmt.Sprintf(tableRetiredExprFormat, d)}
		g.c.linef(depth+depthTwo, assignFormat, row, g.makeCall(owner, g.tableHook(owner, rec), args))
	} else {
		g.c.linef(depth+depthTwo, tableIDFormat, d)
		g.c.linef(depth+depthTwo, tableRetiredFormat, d)
	}
	g.c.textf(depth, nestedTableCloseText, d, l.dst, elem)
}

// tableLit is the literal of a table field's empty default; a row needs a record literal, which E8019 RecordConstant refuses (CODEGEN.md §5.1).
func (g *gen) tableLit(t ir.TypeRef, v *value.Table) string {
	if len(v.Entries) > 0 {
		g.malformed(fmt.Sprintf(valueFormat, v), g.at) // E8019 RecordConstant
	}
	return g.storage(t) + openBrace + closeBrace
}
