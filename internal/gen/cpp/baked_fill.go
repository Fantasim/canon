package cppgen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// at is where Build writes its statements: the text and their indentation.
type at struct {
	w     *writer
	depth int
}

// line writes one statement at a's indentation.
func (a at) line(format string, args ...any) { a.w.linef(a.depth, format, args...) }

// in is the block one level inside a.
func (a at) in() at { return at{a.w, a.depth + 1} }

// place is where Build writes a slot: its value or key member, its resolved entries' member, and the optional opt_t stores it as.
type place struct {
	key, ref string
	opt      *optSlot
}

// absent reports a value Build leaves as constructed: an input field's, or none.
func absent(v value.Value) bool {
	_, none := v.(*value.None)
	return v == nil || none
}

// fillSlot writes a field's, a value's or a stored result's value, and a ref's resolved entries when it resolves (CODEGEN.md §5.8, §5.9).
func (g *gen) fillSlot(a at, p place, t ir.TypeRef, optional bool, v value.Value) {
	if p.opt != nil {
		g.fillOpt(a, *p.opt, t, v)
	} else {
		g.fillValue(a, p.key, t, optional, v)
	}
	if list, isRef := refSlot(t); isRef && !absent(v) && g.pl.Resolves(t, nil) {
		g.fillResolved(a, p.ref, t, list, v)
	}
}

// fillValue writes v into lhs: one assignment for a literal, else the members of the record, variant or list it is.
func (g *gen) fillValue(a at, lhs string, t ir.TypeRef, optional bool, v value.Value) {
	switch {
	case absent(v):
	case g.literalType(t):
		a.line(assignFormat, lhs, g.literalOf(t, v))
	case optional:
		a.line(emplaceStmtFormat, lhs, g.blankExpr(g.storage(t), t.Named))
		g.fillValue(a, fmt.Sprintf(derefFormat, lhs), t, false, v)
	case t.Kind == types.Optional && t.Elem != nil: // an optional element or map value (DECISIONS 385)
		g.fillValue(a, lhs, *t.Elem, true, v)
	case t.Kind == types.Record:
		g.fillOwnRecord(a, lhs, t, v)
	case t.Kind == types.Variant:
		g.fillVariant(a, lhs, t, v)
	case t.Kind == types.List && t.Elem != nil:
		g.fillList(a, lhs, t, v)
	case isMap(t.Kind) && t.Key != nil && t.Elem != nil:
		g.fillMap(a, lhs, t, v)
	case t.Kind == types.Table && t.Elem != nil:
		g.fillTable(a, lhs, t, v)
	case t.Kind == types.TypeApp:
		g.malformed(dependentElsewhere, g.at) // E8019 DependentType
	default:
		g.refuseKind(t.Kind, g.at)
	}
}

// literalType reports a type whose value is one C++ expression: a scalar, a key, a list or map of them.
func (g *gen) literalType(t ir.TypeRef) bool {
	switch t.Kind {
	case types.Bool, types.Int, types.Float, types.String, types.Duration, types.Enum, types.VariantKind, types.LitUnion, types.Ref:
		return true
	case types.Optional:
		return t.Elem != nil && g.literalType(*t.Elem)
	case types.List:
		return t.KeyedBy == nil && t.Elem != nil && g.literalType(*t.Elem)
	case types.Map, types.DepMap:
		return t.Key != nil && t.Elem != nil && g.literalType(*t.Key) && g.literalType(*t.Elem)
	default:
		return false
	}
}

// literalOf is v as one expression; a list carries its type, so that it assigns a std::optional too;
// a long list or map is read from an array (DECISIONS 392).
func (g *gen) literalOf(t ir.TypeRef, v value.Value) string {
	held := t
	if t.Kind == types.Optional && t.Elem != nil {
		held = *t.Elem
	}
	if text, ok := g.hoistedLiteral(held, v); ok {
		return text
	}
	if t.Kind == types.List {
		return g.storage(t) + g.literal(t, v)
	}
	return g.element(t, v)
}

// fillOwnRecord writes a record value: this package's member by member, another package's through its owner's make hook (CODEGEN.md §2.8, §5.14).
func (g *gen) fillOwnRecord(a at, lhs string, t ir.TypeRef, v value.Value) {
	rec, ok := t.Named.(*ir.Record)
	r, isRecord := v.(*value.Record)
	if !ok || !isRecord {
		g.malformed(fmt.Sprintf(valueFormat, v), g.at)
		return
	}
	if rec.Pkg != g.p.Name {
		h := g.written(g.pl.RecordHook(rec))
		g.fillForeign(a, lhs, class{rec: rec}, r, foreignHook{rec.Pkg, h.Name, h.Members})
		return
	}
	g.fillRecord(a, lhs, class{rec: rec}, r)
}

// fillRecord writes a record's or case's members: a table row's id and retired flag, each field, then each stored fn's results for this receiver (CODEGEN.md §5.3, §5.4, §5.10).
func (g *gen) fillRecord(a at, lhs string, c class, r *value.Record) {
	g.fillRecordExcept(a, lhs, c, r, nil)
}

// fillRecordExcept is fillRecord but for the members done, which a container's column loop wrote (DECISIONS 392).
func (g *gen) fillRecordExcept(a at, lhs string, c class, r *value.Record, done map[any]bool) {
	fields, fns := c.shape()
	if c.rec != nil && !done[c.rec] && g.entries[c.rec] && g.rowOfTable(c.rec, r) {
		a.line(assignFormat, lhs+memberAccess+idMember, g.pl.IDName(c.rec)+scopeSep+g.pl.IDMember(r.Ident.Key.S))
		if r.Ident.Retired {
			a.line(assignFormat, lhs+memberAccess+retiredMember, strconv.FormatBool(true))
		}
	}
	for _, f := range fields {
		if !done[f] {
			g.fillField(a, lhs, fields, f, r)
		}
	}
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated && !done[fn] {
			g.fillStored(a, lhs, fn, r)
		}
	}
}

// rowOfTable reports r as an entry of a table value of rec's that the emit selects.
func (g *gen) rowOfTable(rec *ir.Record, r *value.Record) bool {
	if r.Ident == nil || r.Ident.Coll == nil || r.Ident.Coll.Kind != types.CollLet {
		return false
	}
	v := g.valueNamed(r.Ident.Coll.Name)
	return v != nil && v.Type.Kind == types.Table && v.Type.Elem.Named == rec
}

// fillField writes one field: a boxed optional through its std::unique_ptr, a dependent value in the branch its discriminant selects, a define ref's values beside its keys.
func (g *gen) fillField(a at, lhs string, fields []*ir.Field, f *ir.Field, r *value.Record) {
	if f.Input != nil || f.Optional && f.Type.Kind == types.Never {
		return
	}
	leave := g.enter(g.at + qnameSep + f.Name)
	defer leave()
	v := g.fieldOf(r, f.Name)
	m, err := g.member(f.Name)
	g.fail(err)
	p := place{key: lhs + memberAccess + m, ref: lhs + memberAccess + g.pl.RefMember(f.Name), opt: g.optOf(lhs, f)}
	switch {
	case absent(v) && p.opt == nil:
	case g.boxed[f]:
		a.line(makeUniqueFormat, p.key, g.storage(f.Type), g.blankExpr(g.storage(f.Type), f.Type.Named))
		g.fillValue(a, fmt.Sprintf(derefFormat, p.key), f.Type, false, v)
	case ir.HeldApp(f.Type) != nil:
		g.fillDependent(a, p, fields, f, r)
	default:
		g.fillSlot(a, p, f.Type, f.Optional, v)
		g.fillDefine(a, lhs, f, v)
	}
}

// fillStored writes a stored method's result for this receiver: one value, or a lookup's cells in domain order (CODEGEN.md §5.10).
func (g *gen) fillStored(a at, lhs string, fn *ir.ExportFn, r *value.Record) {
	in := g.instanceOf(fn, r)
	m, err := g.member(fn.Name)
	g.fail(err)
	p := place{key: lhs + memberAccess + m, ref: lhs + memberAccess + g.pl.RefMember(fn.Name)}
	t, optional := resultType(fn.Result)
	if optFn(fn) {
		p.opt = &optSlot{target: lhs, canon: fn.Name, named: t.Named}
	}
	if fn.Kind == ir.FnPrecomputed {
		g.fillSlot(a, p, t, optional, in.Result)
		return
	}
	g.fillCells(a, p, fn, in.Table)
}

// fillCells writes a lookup table's cells into the arrays of p (CODEGEN.md §5.10: dense, row-major in domain order).
func (g *gen) fillCells(a at, p place, fn *ir.ExportFn, table *ir.LookupTable) {
	t, optional := resultType(fn.Result)
	cells, ok := g.tableCells(fn, table)
	if !ok || g.hoistCells(a, p.key, t, optional, cells) {
		return
	}
	for i, cell := range cells {
		at := strconv.Itoa(i)
		g.fillSlot(a, place{key: fmt.Sprintf(indexFormat, p.key, at), ref: fmt.Sprintf(indexFormat, p.ref, at)}, t, optional, cell)
	}
}

// tableCells are a lookup's cells, false unless they fill its domains (CODEGEN.md §5.10).
func (g *gen) tableCells(fn *ir.ExportFn, table *ir.LookupTable) ([]value.Value, bool) {
	if table == nil || len(table.Cells) != cellCount(g.fnDomains(fn)) {
		g.malformed(bakedCells, g.at+qnameSep+fn.Name)
		return nil, false
	}
	return table.Cells, true
}

// fillResolved points a resolved ref at its entries in Data, which allocate gave every container first (CODEGEN.md §5.8).
func (g *gen) fillResolved(a at, lhs string, t ir.TypeRef, list bool, v value.Value) {
	if !list {
		r, ok := v.(*value.Ref)
		if !ok {
			g.malformed(fmt.Sprintf(valueFormat, v), g.at)
			return
		}
		a.line(assignFormat, lhs, g.entryAddr(t, r.Key))
		return
	}
	l, ok := v.(*value.List)
	if !ok {
		g.malformed(fmt.Sprintf(valueFormat, v), g.at)
		return
	}
	storage, _ := g.refStorageOf(t, true, false)
	if text, ok := g.hoistedEntries(storage, *t.Elem, l); ok {
		a.line(assignFormat, lhs, text)
		return
	}
	items := make([]string, len(l.Elems))
	for i, e := range l.Elems {
		r, isRef := e.(*value.Ref)
		if !isRef {
			g.malformed(fmt.Sprintf(valueFormat, e), g.at)
			return
		}
		items[i] = g.entryAddr(*t.Elem, r.Key)
	}
	a.line(assignFormat, lhs, storage+openBrace+strings.Join(items, listSep)+closeBrace)
}

// entryAddr is the address of the entry keyed k in the container a ref of type t resolves into.
func (g *gen) entryAddr(t ir.TypeRef, k value.Key) string {
	target := t.Ref.Value
	i, ok := g.bk.index[target][k]
	if !ok {
		g.malformed(bakedEntryKey, g.at)
	}
	return fmt.Sprintf(entryAddrFormat, dataPrefix+g.pl.DataMember(target), i)
}

// fillVariant writes a variant value: the case's alternative, then its fields (CODEGEN.md §5.5).
func (g *gen) fillVariant(a at, lhs string, t ir.TypeRef, v value.Value) {
	vt, ok := t.Named.(*ir.Variant)
	r, isRecord := v.(*value.Record)
	var ct *types.CaseType
	if isRecord {
		ct, _ = ir.CaseOf(r)
	}
	if !ok || ct == nil || ct.Index < 0 || ct.Index >= len(vt.Cases) {
		g.malformed(fmt.Sprintf(valueFormat, v), g.at)
		return
	}
	cs := vt.Cases[ct.Index]
	if vt.Pkg != g.p.Name {
		g.fillForeignCase(a, lhs, vt, cs, r)
		return
	}
	if len(cs.Fields) == 0 {
		a.line(emplaceCaseFormat, lhs, ct.Index)
		return
	}
	local := rowVar(a.depth + 1)
	var body writer
	g.fillRecord(at{&body, a.depth + 1}, local, class{variant: vt, cs: cs}, r)
	if body.size() == 0 { // every field is absent: the alternative alone
		a.line(emplaceBranchFormat, lhs, ct.Index, g.blankExpr(g.caseName(vt, cs), cs))
		return
	}
	a.line(openBrace)
	a.in().line(caseRefFormat, local, lhs, ct.Index, g.blankExpr(g.caseName(vt, cs), cs))
	a.w.write(body.String())
	a.line(closeBrace)
}

// aliased writes what fill writes of an element under a local naming it, in a block; an element that writes nothing gets no block, so no local is left unused under -Werror (CODEGEN.md §9).
func (a at) aliased(local, elem string, fill func(at)) {
	var body writer
	fill(at{&body, a.depth + 1})
	if body.size() == 0 {
		return
	}
	a.line(openBrace)
	a.in().line(rowAliasFormat, local, elem)
	a.w.write(body.String())
	a.line(closeBrace)
}

// fillList writes a list of records or variants element by element; a keyed list gets its rows and keys first (CODEGEN.md §4.2).
func (g *gen) fillList(a at, lhs string, t ir.TypeRef, v value.Value) {
	l, ok := v.(*value.List)
	if !ok {
		g.malformed(fmt.Sprintf(valueFormat, v), g.at)
		return
	}
	elem := g.storage(*t.Elem)
	elemAt := func(i int) string { return fmt.Sprintf(indexFormat, lhs, strconv.Itoa(i)) }
	if t.KeyedBy != nil {
		g.keyedRows(a, lhs, t, l)
		elemAt = func(i int) string { return fmt.Sprintf(keyedElemFormat, elem, lhs, strconv.Itoa(i)) }
	} else {
		a.line(resizeFormat, lhs, g.resizeArgs(len(l.Elems), elem, t.Elem.Named))
	}
	for i, e := range l.Elems {
		if absent(e) { // a none element stays std::nullopt (DECISIONS 385)
			continue
		}
		local := rowVar(a.depth + 1)
		a.aliased(local, elemAt(i), func(in at) { g.fillValue(in, local, *t.Elem, false, e) })
	}
}

// fillMap writes a map whose values are records or variants: its entries in insertion order, each value filled, then the FlatMap built from them (CODEGEN.md §4.2).
func (g *gen) fillMap(a at, lhs string, t ir.TypeRef, v value.Value) {
	m, ok := v.(*value.Map)
	if !ok || len(m.Keys) != len(m.Vals) {
		g.malformed(fmt.Sprintf(valueFormat, v), g.at)
		return
	}
	local, storage := rowVar(a.depth+1), g.storage(t)
	a.line(openBrace)
	a.in().line(entriesFormat, storage, local, g.entriesArgs(len(m.Keys), *t.Elem))
	for i, k := range m.Keys {
		entry := fmt.Sprintf(indexFormat, local, strconv.Itoa(i))
		a.in().line(assignFormat, entry+entryFirst, g.element(*t.Key, k))
		g.fillValue(a.in(), entry+entrySecond, *t.Elem, false, m.Vals[i])
	}
	a.in().line(assignFormat, lhs, fmt.Sprintf(fromEntriesMoveFormat, storage, local))
	a.line(closeBrace)
}

// fillTable writes a table field: its rows keyed by their ids, a string here, each with its retired flag (CODEGEN.md §4.2, §5.3).
func (g *gen) fillTable(a at, lhs string, t ir.TypeRef, v value.Value) {
	tab, ok := v.(*value.Table)
	if !ok {
		g.malformed(fmt.Sprintf(valueFormat, v), g.at)
		return
	}
	rec := g.nestedRecord(t)
	elem := g.rowClass(rec)
	keys := make([]string, len(tab.Entries))
	for i, r := range tab.Entries {
		if r.Ident == nil {
			g.malformed(bakedEntryKey, g.at)
			return
		}
		keys[i] = stringLit(r.Ident.Key.S)
	}
	key := func(i int) string { return g.strLit(tab.Entries[i].Ident.Key.S) }
	g.keyedFrom(a, lhs, keyedSpec{ir.TypeRef{Kind: types.String}, cppString, elem, rec}, len(keys), key)
	for i, r := range tab.Entries {
		local := rowVar(a.depth + 1)
		a.line(openBrace)
		a.in().line(rowAliasFormat, local, fmt.Sprintf(keyedElemFormat, elem, lhs, strconv.Itoa(i)))
		if owner := g.owner(); owner != g.p.Name {
			g.fillHeldRow(a.in(), local, rec, r, keys[i])
			a.line(closeBrace)
			continue
		}
		if rec.Pkg != g.p.Name {
			g.fillRow(a.in(), local, rec, r, keys[i])
			a.line(closeBrace)
			continue
		}
		a.in().line(assignFormat, local+memberAccess+idMember, keys[i])
		if r.Ident.Retired {
			a.in().line(assignFormat, local+memberAccess+retiredMember, strconv.FormatBool(true))
		}
		g.fillRecord(a.in(), local, class{rec: rec}, r)
		a.line(closeBrace)
	}
}

// keyedRows gives a keyed list its default rows and their keys (canon::KeyedList::FromRows).
func (g *gen) keyedRows(a at, lhs string, t ir.TypeRef, l *value.List) {
	kf := g.keyField(t)
	if kf == nil {
		return
	}
	recs := make([]*value.Record, len(l.Elems))
	for i, e := range l.Elems {
		r, ok := e.(*value.Record)
		if !ok {
			g.malformed(fmt.Sprintf(valueFormat, e), g.at)
			return
		}
		recs[i] = r
	}
	key := func(i int) string { return g.element(kf.Type, g.fieldOf(recs[i], kf.Name)) }
	g.keyedFrom(a, lhs, keyedSpec{kf.Type, g.storage(kf.Type), g.storage(*t.Elem), t.Elem.Named}, len(recs), key)
}

// keyedSpec is a keyed list's key type, its storage and the storage of its rows.
type keyedSpec struct {
	keyType   ir.TypeRef
	key, elem string
	named     any // the rows' class, which they are built as (resizeArgs)
}

// keyedFrom gives the keyed list lhs default rows and their keys, a long run of keys read from an array (DECISIONS 392).
func (g *gen) keyedFrom(a at, lhs string, s keyedSpec, n int, key func(int) string) {
	if from := g.hoistedKeys(s.keyType, s.key, n, key); from != "" {
		a.line(keyedFromFormat, lhs, s.key, s.elem, s.elem, g.resizeArgs(n, s.elem, s.named), from)
		return
	}
	keys := make([]string, n)
	for i := range keys {
		keys[i] = key(i)
	}
	a.line(keyedRowsFormat, lhs, s.key, s.elem, s.elem, g.resizeArgs(n, s.elem, s.named), strings.Join(keys, listSep))
}

// fnCellMembers is a stored package fn's member of Data: its result, or a lookup's cells, a resolved ref's entries instead of its keys (CODEGEN.md §5.10: a package fn has no key getter).
func (g *gen) fnCellMembers(w *writer, fn *ir.ExportFn) {
	t, optional := resultType(fn.Result)
	storage, init := g.memberType(t, optional), g.memberInit(t, optional)
	if list, isRef := refSlot(t); isRef && g.pl.Resolves(t, nil) {
		storage, init = g.refStorageOf(t, list, optional)
	}
	cells := cellCount(g.fnDomains(fn))
	if cells > 0 {
		storage, init = fmt.Sprintf(arrayFormat, storage, cells), initBraces
	}
	if e := g.blankValueExpr(g.storage(t), t, cells); !optional && e != "" { // built without opt_t()'s defaults (CODEGEN.md §5.14)
		init = fmt.Sprintf(initValueFormat, e)
	}
	w.linef(depthTwo, memberFormat, storage, g.pl.DataMember(fn.Name), init)
}

// fnDomains are a lookup's domains, nil for a precomputed fn.
func (g *gen) fnDomains(fn *ir.ExportFn) []domain {
	if fn.Kind != ir.FnLookup {
		return nil
	}
	return g.domains(fn)
}

// fillFnCells writes a stored package fn's result or cells into Data, a resolved ref as its entries.
func (g *gen) fillFnCells(w *writer, fn *ir.ExportFn) {
	m := dataPrefix + g.pl.DataMember(fn.Name)
	t, optional := resultType(fn.Result)
	cell := func(lhs string, v value.Value) {
		list, isRef := refSlot(t)
		switch {
		case absent(v):
		case isRef && g.pl.Resolves(t, nil):
			g.fillResolved(at{w, 1}, lhs, t, list, v)
		default:
			g.fillValue(at{w, 1}, lhs, t, optional, v)
		}
	}
	if fn.Kind == ir.FnPrecomputed {
		cell(m, fn.Value)
		return
	}
	cells, ok := g.tableCells(fn, fn.Table)
	if !ok || g.hoistCells(at{w, 1}, m, t, optional, cells) {
		return
	}
	for i, v := range cells {
		cell(fmt.Sprintf(indexFormat, m, strconv.Itoa(i)), v)
	}
}
