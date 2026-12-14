package cppgen

import (
	"cmp"
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The text of a data value's readers (CODEGEN.md §5.9, §7.6; ADR-0028 §6.1, §6.2, §6.8, §6.14).
var (
	//go:embed text/bin/rows_open.txt
	binRowsOpenText string
	//go:embed text/bin/rows_close.txt
	binRowsCloseText string
	//go:embed text/bin/value_open.txt
	binValueOpenText string
	//go:embed text/bin/load_open.txt
	binLoadOpenText string
	//go:embed text/bin/load_close.txt
	binLoadCloseText string
	//go:embed text/bin/coded_expect.txt
	binCodedExpectText string
	//go:embed text/bin/snapshot_file.txt
	binSnapshotFileText string
	//go:embed text/bin/snapshot_rows.txt
	binSnapshotRowsText string
	//go:embed text/bin/public_open.txt
	binPublicOpenText string
	//go:embed text/bin/public_load.txt
	binPublicLoadText string
	//go:embed text/find_order.txt
	binFindOrderText string
	//go:embed text/bin/coded_row.txt
	binCodedRowText string
	//go:embed text/bin/code_field.txt
	binCodeFieldText string
	//go:embed text/bin/expect_count.txt
	binExpectCountText string
	//go:embed text/bin/expect_decl.txt
	binExpectDeclText string
	//go:embed text/bin/expect_int.txt
	binExpectIntText string
	//go:embed text/bin/expect_kind.txt
	binExpectKindText string
	//go:embed text/bin/expect_ordinal.txt
	binExpectOrdinalText string
	//go:embed text/bin/expect_schema.txt
	binExpectSchemaText string
	//go:embed text/bin/expect_string.txt
	binExpectStringText string
	//go:embed text/bin/heads.txt
	binHeadsText string
	//go:embed text/bin/heads_hold.txt
	binHeadsHoldText string
	//go:embed text/bin/i_d_row.txt
	binIDRowText string
	//go:embed text/bin/key_field.txt
	binKeyFieldText string
	//go:embed text/bin/push_key.txt
	binPushKeyText string
	//go:embed text/bin/retired_row.txt
	binRetiredRowText string
)

// binAccess writes the data readers: each reader's detail::<T>ReadState, the helpers they call, this package's readers of other packages' classes, then the access struct with its readers' head slots, each class's Read<T>, each value's Open<V> and Load<V>, the snapshot's loader and the resolvers (CODEGEN.md §7.6).
func (g *gen) binAccess() {
	g.cState, g.binStates = writer{}, map[string]bool{}
	foreign := g.capture(g.binForeignReaders)
	body := g.capture(func() {
		g.binReaders()
		for _, v := range g.values {
			leave := g.enter(v.Name)
			g.binOpen(v)
			if !v.Reload {
				g.binLoad(v)
			}
			leave()
		}
		if g.reloads() > 0 {
			g.binSnapshot()
		}
		g.binResolvers(g.walks())
	})
	g.defineTables()
	g.c.write(g.cState.String())
	g.binHelpers()
	g.c.write(foreign)
	g.c.printf(structOpenFormat, g.pl.AccessName())
	if g.binHeads {
		g.c.textf(1, binHeadsText, len(g.values))
		g.c.blank()
	}
	g.c.write(strings.TrimSuffix(body, newline))
	g.c.line(closeClass)
	g.c.blank()
}

// binOpen writes Open<V>, which reads the chunks of a file whose head ReadHead has checked into the value: each row read whole between its row ends, then no byte left (`rowLength`), a keyed list's key field and a coded table's code field against the head; a table row's id and retired flag from the head (BINARY.md §6.2, §6.4).
func (g *gen) binOpen(v *ir.Value) {
	if v.Type.Kind == types.Record {
		g.c.textf(1, binValueOpenText, g.pl.OpenName(v), g.valueClass(v), g.binReaderOf(v.Type.Named))
		return
	}
	rec, ok := v.Type.Elem.Named.(*ir.Record)
	if !ok {
		g.malformed(dataValueKind, v.Name)
		return
	}
	s := g.containerSpec(v)
	row, decl := g.rowBase(binRowVar, rec), ""
	if g.binRowWire(v, rec) >= 0 { // reused from row to row: each read replaces its key field's text
		row += listSep + binWiresVar
		decl = fmt.Sprintf(binWireDeclFormat, fmt.Sprintf(binWireArrayFormat, binWiresVar, len(g.binWireFields(rec))))
	}
	g.c.textf(1, binRowsOpenText, g.pl.OpenName(v), s.name, g.pl.MinRowName(rec), g.blankExpr(s.elem, rec), g.binReaderOf(rec), row, decl)
	g.binRowKey(v, s, rec)
	for _, f := range s.indexed() {
		g.c.textf(binRowDepth, binPushKeyText, g.pl.FindBy(f).Keys, g.entryField(rec, f))
	}
	g.c.textAt(1, binRowsCloseText)
	for _, f := range s.indexed() {
		fb := g.pl.FindBy(f)
		g.c.linef(depthTwo, sortedIndexFormat, fb.Index, fb.Keys)
	}
	g.c.linef(depthTwo, returnTrue)
	g.c.linef(1, closeBrace)
	g.c.blank()
}

// binRowKey writes what follows a row's read: a keyed list's key field against the head (`keyField`); a table row's id and retired flag, a coded table's code field against its code (`codeField`) and its row index by id (BINARY.md §6.2 step 4, ADR-0028 §6.7).
func (g *gen) binRowKey(v *ir.Value, s containerSpec, rec *ir.Record) {
	switch {
	case v.Type.Kind == types.List:
		kf := g.keyFieldOf(v)
		if kf == nil {
			return
		}
		key, ok := g.binKeyOf(kf.Type)
		if !ok {
			g.malformed(kindText(kf.Type.Kind), g.at)
			return
		}
		cond := g.binKeyDiffers(key, binRowVar+memberAccess+g.entryField(rec, kf))
		if i := g.binRowWire(v, rec); i >= 0 {
			cond = fmt.Sprintf(binStringDiffersFormat, fmt.Sprintf(indexFormat, binWiresVar, fmt.Sprint(i)))
		}
		g.c.textf(binRowDepth, binKeyFieldText, cond)
	case s.code != nil:
		code := g.entryField(rec, s.code)
		set := v.Type.Coded
		h := g.pl.EnumHelpers(s.id)
		g.c.textf(binRowDepth, binCodeFieldText, binRowVar+memberAccess+code)
		g.c.textf(binRowDepth, binCodedRowText, detailPrefix+h.OrdinalOfCode, intType(ir.TypeRef{Kind: types.Int, Bits: set.Bits, Signed: set.Signed}), h.Members)
		g.c.textAt(binRowDepth, binRetiredRowText)
	case g.entries[rec] || rec.Pkg != g.p.Name:
		g.c.textAt(binRowDepth, binIDRowText)
		g.c.textAt(binRowDepth, binRetiredRowText)
	}
}

// binRowWire is the place among rec's binWireFields of the key field of v's rows, records rec, -1 when v is no keyed list or its key is never unset.
func (g *gen) binRowWire(v *ir.Value, rec *ir.Record) int {
	if kf := g.keyFieldOf(v); v.Type.Kind == types.List && kf != nil {
		return g.binWireField(rec, kf)
	}
	return -1
}

// binLoad writes Load<V>, which checks a file's head against what the reader expects (BINARY.md §6.1), reads its rows with Open<V>, sets the value's refs, and renders the first refusal with the file's label (§6.5).
func (g *gen) binLoad(v *ir.Value) {
	cls := g.valueClass(v)
	g.c.textf(1, binLoadOpenText, g.pl.AccessLoader(v), cls)
	g.binExpect(depthTwo, v, binWantVar)
	set := ""
	if slot := g.binSlotOf(v); slot != "" {
		set = binHeadsHoldText + fmt.Sprintf(binHeadSetFormat, slot, "") + newline
	}
	g.c.textf(depthTwo, binLoadCloseText, cls, g.blankExpr(cls, v.Type.Named), set, g.pl.OpenName(v), g.binResolveValue(v))
	g.c.linef(1, closeBrace)
	g.c.blank()
}

// binSlotOf is the head slot of value v, written only when a ref of the emit names it; "" when none does.
func (g *gen) binSlotOf(v *ir.Value) string {
	if !g.binHeads {
		return ""
	}
	for i, w := range g.values {
		if w == v {
			return fmt.Sprintf(binHeadSlotFormat, i)
		}
	}
	return ""
}

// binExpect declares want, what the reader of v expects of its head: its schema, kind, key form and key type, a coded table's id, its count refinement (BINARY.md §6.1; ADR-0028 §6.7); flags 0, data mode reading no package function (E8013).
func (g *gen) binExpect(depth int, v *ir.Value, want string) {
	g.c.textf(depth, binExpectDeclText, want)
	g.c.textf(depth, binExpectSchemaText, want, g.pl.SchemaName(v))
	g.c.textf(depth, binExpectKindText, want, binKinds[binKindOf(v)])
	if ir.IsContainer(v) {
		g.binExpectKeys(depth, v, want)
	}
	if v.Type.Kind == types.List && v.Type.Range != nil {
		lo, hi := countBounds(v.Type.Range)
		g.c.textf(depth, binExpectCountText, want, lo, hi, g.siteTemplate(binVariantElementCount), quote(v.Name), quote(ir.RangeText(&v.Type)))
	}
}

// binExpectKeys declares the key column's form and type: a table's String ids or a coded table's codes, a keyed list's key field at its chain's leaf, a String for a key held as another package's table id (BINARY.md §5.5).
func (g *gen) binExpectKeys(depth int, v *ir.Value, want string) {
	key, set, rec := ir.TypeRef{Kind: types.String}, v.Type.Coded, ir.Type(v.Type.Elem.Named)
	if kf := g.keyFieldOf(v); v.Type.Kind == types.List && kf != nil {
		k, _ := g.binKeyOf(kf.Type) // malformed where its row's key is compared, binRowKey
		key, set = k.wire, k.set
		if set != nil {
			rec = k.leaf.Ref.Elem
		}
	}
	switch {
	case set != nil:
		lo, hi, _ := codeBasic(set).Limits()
		g.c.textf(depth, binExpectIntText, want, intLit(lo), intLit(hi))
		g.binCodedExpect(depth, set, rec, want)
	case key.Kind == types.Int:
		lo, hi, _ := basicOf(key).Limits()
		g.c.textf(depth, binExpectIntText, want, intLit(lo), intLit(hi))
	case key.Kind == types.Enum:
		e, _ := key.Named.(*ir.Enum)
		g.c.textf(depth, binExpectOrdinalText, want, len(membersOf(e)))
	default:
		g.c.textf(depth, binExpectStringText, want)
	}
}

// membersOf are an enum's members, none for no enum.
func membersOf(e *ir.Enum) []*ir.EnumMember {
	if e == nil {
		return nil
	}
	return e.Members
}

// binCodedExpect declares a coded id's member count, code → position function and its members' codes and keys in code order (ADR-0028 §6.7); rec is the coded table's record, whose id it is.
func (g *gen) binCodedExpect(depth int, set *ir.IDSet, rec ir.Type, want string) {
	r, ok := rec.(*ir.Record)
	if !ok {
		g.malformed(set.Table, g.at)
		return
	}
	q := g.qualifier(r.Pkg)
	h := g.pl.EnumHelpers(g.pl.IDName(r))
	order := codeOrder(set)
	codes, keys := []string{zeroInt}, []string{quote("")}
	if len(order) > 0 {
		codes, keys = make([]string, len(order)), make([]string, len(order))
	}
	for i, m := range order {
		codes[i], keys[i] = intLit(set.Codes[m]), quote(set.Keys[m])
	}
	code := intType(ir.TypeRef{Kind: types.Int, Bits: set.Bits, Signed: set.Signed})
	g.c.textf(depth, binCodedExpectText, want, len(order), strings.Join(codes, listSep), strings.Join(keys, listSep), q+detailPrefix+h.OrdinalOfCode, code)
}

// codeOrder are a coded id's member indices in ascending code order, retired ones included.
func codeOrder(set *ir.IDSet) []int {
	out := make([]int, len(set.Codes))
	for i := range out {
		out[i] = i
	}
	slices.SortStableFunc(out, func(a, b int) int { return cmp.Compare(set.Codes[a], set.Codes[b]) })
	return out
}

// countBounds are a top-level list's count refinement as the inclusive bounds of a row count (BINARY.md §6.1 step 14).
func countBounds(b *types.Bound) (lo, hi int64) {
	lo, hi = 0, binMaxCount
	if b.HasLo && b.Lo.I > 0 {
		lo = b.Lo.I
	}
	if b.HasHi {
		hi = b.Hi.I
		if !b.HiIncluded {
			hi--
		}
	}
	return lo, hi
}

// binKindOf is a data value's file kind (BINARY.md §5.1): 0 a record value, 2 a keyed list, 3 a table.
func binKindOf(v *ir.Value) int {
	switch v.Type.Kind {
	case types.Table:
		return binKindTable
	case types.List:
		return binKindKeyed
	default:
		return 0
	}
}

// binPublic writes, out of line, a value's public Open and Load: its container's or its record's static members, or the free Open<V> and Load<V> of a value of another package's record (CODEGEN.md §5.9).
func (g *gen) binPublic(cls, open, load string, v *ir.Value) {
	g.c.printf(binPublicOpenText, cls, open, g.pl.AccessName(), g.pl.AccessLoader(v), quote(v.Name+types.BinaryDataExt))
	g.c.printf(binPublicLoadText, cls, load, g.pl.AccessName(), g.pl.AccessLoader(v))
}

// binFindDecl is a loaded container's Find: a binary search over order_, the head's order, comparing the rows' keys as the file orders them, bytes, integers, ordinals or codes; nothing is sorted (CODEGEN.md §5.9; ADR-0028 §6.8).
func (g *gen) binFindDecl(v *ir.Value, s containerSpec) {
	key, proj := idGetter+callSuffix, binViewProj // public getters: a container is no friend of its rows
	if kf := g.keyFieldOf(v); v.Type.Kind == types.List && kf != nil {
		k, _ := g.binKeyOf(kf.Type)
		key, proj = g.getterName(kf)+callSuffix, g.binKeyOrder(k, keyPlaceholder)
	}
	param := verbatim(s.keyName)
	row := func(i string) string { return fmt.Sprintf(proj, fmt.Sprintf(binRowAtFormat, i)+memberAccess+key) }
	g.h.textf(1, binFindOrderText, s.elem, lookupType(s.key), param, row(indexLocal), fmt.Sprintf(proj, binKeysVar), fmt.Sprintf(proj, param), row(binFindHit))
}
