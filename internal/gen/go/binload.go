package gogen

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binTableView is the shape of text/bin.txt's container: rows in file order, the key order, the FindBy indexes, the file a snapshot's refs are checked in while it loads, and Find over the order (CODEGEN.md §5.9; D5, D8).
type binTableView struct {
	Doc, Name, Elem, Iter, Slices, Order, File, RT string
	KeyType, Parse, Search, SearchType, Compare    string
	M                                              members
	Indexes                                        []index
	Code                                           *binCodeFind
	RowOf                                          *binRowOf
}

// binCodeFind is a coded table's FindBy<F> of its code field: Get of <Rec>IDFromCode(code), with no index of its own (CODEGEN.md §5.9).
type binCodeFind struct{ Method, Type, FromCode string }

// binRowOf is a coded table's index from each id's position to its row, rowOf [<Rec>IDCount]uintN, built at open, and Get, which reads it (CODEGEN.md §5.9; ADR-0028 §5.6).
type binRowOf struct{ Store, Count, Pos, ID, Get, Position string }

// binContainers writes the class of every emitted table and keyed list (CODEGEN.md §5.9): its rows, held once in file order, and its order, copied from the file.
func (g *gen) binContainers() {
	for _, v := range g.emitted {
		rec, ok := ir.GoRootClass(v).(*ir.Record)
		if !isContainer(v) || !ok {
			continue
		}
		g.binContainer(v, rec)
	}
}

func (g *gen) binContainer(v *ir.Value, rec *ir.Record) {
	defer g.enter(v.Name)()
	name := g.names.ContainerName(v)
	table := v.Type.Kind == types.Table
	view := binTableView{
		Doc: docFor(name, v.Doc), Name: name, Elem: g.rowElem(rec, table), Iter: g.use(iterPkg, iterPkg),
		Slices: g.use(slicesPkg, slicesPkg), Order: ir.GoOrderStore, RT: g.ownRT(), M: containerMembers,
	}
	if g.names.HoldsFile(v) {
		view.File = ir.GoFileStore
	}
	row := selfDot + ir.GoRows + binRowIndex
	switch {
	case table && v.Type.Coded != nil:
		view.KeyType, view.Parse = goString, g.names.ParseName(g.idType(rec))
		g.binCodedFind(&view, v, rec)
	case table:
		view.KeyType, view.Search, view.SearchType = goString, keyArg, goString
		view.Compare = g.ownRT() + binCompareCall + goString + lparen + row + dot + ir.GoIDStore + rparen + listSep + keyArg + rparen
	default:
		kf := g.keyField(v.Type)
		view.KeyType, view.Search, view.SearchType = g.goType(kf.Type), keyArg, g.goType(kf.Type)
		view.Compare = g.binColumnCompare(kf.Type, row+dot+g.keyMember(rec, kf), keyArg)
	}
	if table {
		view.Indexes = g.indexes(v, rec)
	}
	g.exec(tmplBinTable, view)
}

// binCodedFind is a coded table's Find, Get of its key's id, and FindBy<F> of its code field, Get of its code's id (ADR-0028 D12).
func (g *gen) binCodedFind(view *binTableView, v *ir.Value, rec *ir.Record) {
	at, ok := ir.CodeField(v)
	if !ok || at >= len(rec.Fields) {
		g.failf(ErrMalformed, binNoCodeFieldFormat, v.Name)
		return
	}
	f := rec.Fields[at]
	code, id := g.goType(f.Type), g.idType(rec)
	view.Code = &binCodeFind{Method: g.names.FindByName(f), Type: code, FromCode: g.names.FromCodeName(id)}
	view.RowOf = &binRowOf{
		Store: ir.GoRowOfStore, Count: g.names.CountName(id), Pos: smallestUint(len(v.Type.Coded.Codes)), ID: id, Get: ir.GoGet, Position: positionMethod,
	}
}

// binExpect is the head a value's reader expects (BINARY.md §6.1): its schema and kind, its key column's form, and its row count's refinement with its elementCount template (step 14), copied from diag.
func (g *gen) binExpect(v *ir.Value) string {
	rt := g.ownRT()
	fields := []string{binExpectField(binSchemaField, g.names.SchemaName(v)), binExpectField(binKindField, rt+dot+binKindName(v))}
	fields = append(fields, g.binKeyColumn(v)...)
	if (v.Type.Kind == types.List) && v.Type.Range != nil {
		lo, hi := intBounds(ir.TypeRef{Kind: types.Int, Bits: int64Bits, Signed: true})
		r := v.Type.Range
		if r.HasLo {
			lo = r.Lo.I
		}
		if r.HasHi {
			hi = r.Hi.I
			if !r.HiIncluded {
				hi--
			}
		}
		fields = append(fields, binExpectField(binCountField, g.binTemplate(binElementCountVariant)),
			binExpectField(binCountMinField, intLit(lo)), binExpectField(binCountMaxField, intLit(hi)),
			binExpectField(binSiteField, strconv.Quote(v.Name)), binExpectField(binBoundField, strconv.Quote(ir.RangeText(&v.Type))))
	}
	return rt + binExpectType + lbrace + strings.Join(fields, listSep) + rbrace
}

func binExpectField(name, value string) string { return name + keyValueSep + value }

// binKindName is the rt constant of a value's kind (BINARY.md §5.1): a record value, a keyed list or a table (E8015 refuses the others in data mode).
func binKindName(v *ir.Value) string {
	switch {
	case v.Type.Kind == types.Table:
		return binKindTable
	case v.Type.Kind == types.List && v.Type.KeyedBy != nil:
		return binKindKeyed
	case v.Type.Kind == types.List:
		return binKindList
	}
	return binKindValue
}

// binKeyColumn are the key column's fields of BinExpect (BINARY.md §5.5): String ids or keys, integer keys within their type, enum ordinals below the member count, or a coded table's codes within their type, with each code's entry key.
func (g *gen) binKeyColumn(v *ir.Value) []string {
	if !isContainer(v) {
		return nil
	}
	rt := g.ownRT()
	set, kt := g.binKeyForm(v.Type)
	switch {
	case set != nil:
		return g.binCodedColumn(set)
	case kt.Kind == types.Int:
		lo, hi := intBounds(kt)
		return []string{binExpectField(binKeyField, rt+dot+binKeyInt), binExpectField(binKeyMinField, intLit(lo)), binExpectField(binKeyMaxField, intLit(hi))}
	case kt.Kind == types.Enum:
		n := 0
		if e, ok := kt.Named.(*ir.Enum); ok {
			n = len(e.Members)
		}
		return []string{binExpectField(binKeyField, rt+dot+binKeyEnum), binExpectField(binMembersField, strconv.Itoa(n))}
	}
	return []string{binExpectField(binKeyField, rt+dot+binKeyString)}
}

// binKeyForm is a container's key column: a coded table's or coded ref key's id block, else the key's type at its chain's leaf, a table's ids being Strings.
func (g *gen) binKeyForm(t ir.TypeRef) (*ir.IDSet, ir.TypeRef) {
	if t.Kind == types.Table {
		return t.Coded, ir.TypeRef{Kind: types.String}
	}
	kf := g.keyField(t)
	if kf.Type.Kind != types.Ref {
		return nil, kf.Type
	}
	return ir.RefLeaf(kf.Type).Coded, g.binKeyType(kf.Type)
}

// binCodedColumn are the fields of a column of codes: within their type, each a member's, named by its entry key; written in ascending code order, which OpenBin then copies none of (BINARY.md §5.5, §7).
func (g *gen) binCodedColumn(set *ir.IDSet) []string {
	lo, hi := intBounds(ir.TypeRef{Kind: types.Int, Bits: set.Bits, Signed: set.Signed})
	byCode := ir.Identity(len(set.Codes))
	slices.SortStableFunc(byCode, func(a, b int) int { return cmp.Compare(set.Codes[a], set.Codes[b]) })
	codes, keys := make([]string, len(byCode)), make([]string, len(byCode))
	for i, at := range byCode {
		codes[i], keys[i] = intLit(set.Codes[at]), strconv.Quote("")
		if at < len(set.Keys) {
			keys[i] = strconv.Quote(set.Keys[at])
		}
	}
	return []string{
		binExpectField(binKeyField, g.ownRT()+dot+binKeyInt), binExpectField(binKeyMinField, intLit(lo)), binExpectField(binKeyMaxField, intLit(hi)),
		binExpectField(binCodesField, binCodesType+lbrace+strings.Join(codes, listSep)+rbrace),
		binExpectField(binCodeKeysField, binCodeKeysType+lbrace+strings.Join(keys, listSep)+rbrace),
	}
}

// binOpenView is the shape of text/bin.txt's openers: open<V>, Open<V>, Load<V> and a value's rows read chunk by chunk.
type binOpenView struct {
	Doc, Name, Open, Func, Load, Type, Label, File, Expect, RT, Schema string
	Record, Reload                                                     bool
	Rows, Alloc                                                        string
	L                                                                  binLocals
}

// binAllocView is the shape of text/bin.txt's allocation of a container's rows: all of them at once only when the bytes after the head can hold them, else one chunk's, which the next chunk reuses and the reader certainly refuses (D5).
type binAllocView struct {
	Record                    bool
	ChunkRows, RowEnd, MinRow int
	Rows, Elem                string
	L                         binLocals
}

// binOpens writes open<V> of each emitted value, then Open<V> and Load<V> of each that is not @reload (CODEGEN.md §5.9; D2): a @reload value loads through its snapshot (R7).
func (g *gen) binOpens() {
	for _, v := range g.emitted {
		if !isContainer(v) && v.Type.Kind != types.Record {
			g.fail(newDetail(ErrMalformed, v.Name, dataValueFormat, v.Name)) // E8015
			continue
		}
		g.binOpen(v)
	}
}

func (g *gen) binOpen(v *ir.Value) {
	defer g.enter(v.Name)()
	g.temps = 0
	view := binOpenView{
		Doc: docFor(g.names.OpenName(v), v.Doc), Name: g.names.ContainerName(v), Open: g.names.OpenName(v), Func: g.names.OpenFunc(v),
		Load: g.names.LoaderName(v), Type: g.valueType(v), Label: strconv.Quote(v.Name + types.BinaryDataExt), File: v.Name + types.BinaryDataExt, Expect: g.names.ExpectVar(v),
		RT: g.ownRT(), Schema: g.names.SchemaName(v), Record: !isContainer(v), Reload: v.Reload, L: g.bl,
	}
	if !v.Reload {
		view.Rows = g.binRowsText(v, g.bl.Out, g.bl.Out, g.bl.F)
	}
	view.Alloc = g.binAlloc(v)
	g.printf(binExpectVarFormat, view.Expect, g.binExpect(v))
	g.exec(tmplBinOpen, view)
}

// binAlloc is the text allocating a container's rows on out, "" for a record value.
func (g *gen) binAlloc(v *ir.Value) string {
	rec, _ := ir.GoRootClass(v).(*ir.Record)
	if rec == nil || !isContainer(v) {
		return ""
	}
	var sb strings.Builder
	g.execTo(&sb, tmplBinAlloc, binAllocView{
		ChunkRows: binChunkRows, RowEnd: binRowEndBytes, MinRow: g.minRow(g.bodyOf(rec), map[any]bool{}),
		Rows: ir.GoRows, Elem: g.rowElem(rec, v.Type.Kind == types.Table), L: g.bl,
	})
	return sb.String()
}

// binRowsText reads a value's chunks in ascending order into out, its rows built and checked one chunk at a time; a table's rows also take their ids and retired bits, a keyed list's or coded table's key field is judged against the head (BINARY.md §6.2), then the order, copied, the FindBy indexes, or for a coded table its rowOf from each row's id: rows stay in file order (CODEGEN.md §5.9; D5, D8). ctx is the context a row's reader takes.
func (g *gen) binRowsText(v *ir.Value, out, ctx, file string) string {
	var sb strings.Builder
	rec, _ := ir.GoRootClass(v).(*ir.Record)
	if rec == nil {
		return ""
	}
	bl := g.bl
	row := g.temp(tempEntry)
	if !isContainer(v) {
		fmt.Fprintf(&sb, binRowsOpenFormat, file, zeroLit, bl.R, g.ownRT(), bl.I, bl.Err)
		g.binRowRead(&sb, rec, out, binRowArgs{ctx: ctx, holder: strconv.Quote(v.Name)})
		fmt.Fprintf(&sb, binRowsCloseFormat, bl.Err)
		return sb.String()
	}
	fmt.Fprintf(&sb, binChunksOpenFormat, bl.C, file)
	fmt.Fprintf(&sb, binRowsOpenFormat, file, bl.C, bl.R, g.ownRT(), bl.I, bl.Err)
	fmt.Fprintf(&sb, binRowAtFormat, row, out, ir.GoRows, bl.I)
	wires, text := g.binRowWires(&sb, v, rec)
	if v.Type.Kind == types.Table && rec.Pkg != g.p.Name {
		g.binRowRead(&sb, rec, ampersand+row+dot+rowRecordStore, binRowArgs{ctx: ctx})
	} else {
		g.binRowRead(&sb, rec, row, binRowArgs{ctx: ctx, holder: strconv.Quote(v.Name), wires: wires})
	}
	g.binRowKey(&sb, v, row, file, text)
	fmt.Fprintf(&sb, binRowsCloseFormat, bl.Err)
	sb.WriteString(closeBrace)
	if v.Type.Kind != types.Table || v.Type.Coded == nil {
		fmt.Fprintf(&sb, binOrderFormat, out, ir.GoOrderStore, file)
	}
	if v.Type.Kind == types.Table {
		for _, x := range g.indexes(v, rec) {
			fmt.Fprintf(&sb, binIndexFormat, out, x.Member, x.Type, ir.GoRows, bl.I, x.Store)
		}
	}
	if v.Type.Kind == types.Table && v.Type.Coded != nil {
		fmt.Fprintf(&sb, binRowOfFormat, out, ir.GoRows, bl.I, ir.GoRowOfStore, ir.GoIDStore, positionMethod, smallestUint(len(v.Type.Coded.Codes)))
	}
	return sb.String()
}

// binRowArgs are what a row's reader is passed when it takes them: the context, the name of the value read, and the wire texts it fills (binWireFields), nil when "".
type binRowArgs struct{ ctx, holder, wires string }

// binRowRead reads one row's record into p with its reader, passing it the arguments it takes.
func (g *gen) binRowRead(sb *strings.Builder, rec *ir.Record, p string, a binRowArgs) {
	if rec.Pkg != g.p.Name {
		fmt.Fprintf(sb, binStatementFormat, g.names.BinReaderName(rec)+lparen+g.bl.R+listSep+p+rparen)
		return
	}
	args := []string{g.bl.R, p}
	if g.binCtxType(rec) != "" {
		args = append(args, a.ctx)
	}
	if g.names.TakesHolder(rec) {
		args = append(args, a.holder)
	}
	if g.binTakesWires(rec) {
		args = append(args, cmp.Or(a.wires, nilLit))
	}
	fmt.Fprintf(sb, binStatementFormat, g.names.BinFunc(rec)+lparen+strings.Join(args, listSep)+rparen)
}

// binRowWires declares the wire texts a keyed list's row reader fills when its key field is one of binWireFields (binwires.go): the local, and the text of the row's key in it, its head's key judged against that text; "" and "" for any other value.
func (g *gen) binRowWires(sb *strings.Builder, v *ir.Value, rec *ir.Record) (string, string) {
	if v.Type.Kind != types.List || v.Type.KeyedBy == nil {
		return "", ""
	}
	i := g.binWireIndex(rec, g.keyField(v.Type))
	if i < 0 {
		return "", ""
	}
	w := g.binWiresLocal(sb, rec)
	return w, w + lbracket + strconv.Itoa(i) + rbracket
}

// binRowKey sets a table row's id and retired flag from the head, and judges a keyed list's key field or a coded table's code field against its key (BINARY.md §6.2 step 4): the key's wire text, wire, when its reader may leave the field holding no member (binwires.go).
func (g *gen) binRowKey(sb *strings.Builder, v *ir.Value, row, file, wire string) {
	rec, _ := ir.GoRootClass(v).(*ir.Record)
	bl := g.bl
	if v.Type.Kind == types.Table {
		id := g.idType(rec) + lparen + file + binKeyCall + bl.I + rparen + rparen
		if v.Type.Coded != nil {
			from := g.names.FromCodeName(g.idType(rec))
			code := codeType(v.Type.Coded) + lparen + file + binIntKeyCall + bl.I + rparen + rparen
			id = g.temp(tempValue)
			fmt.Fprintf(sb, binFindFormat, id, blankLocal, from+lparen+code+rparen)
			if at, ok := ir.CodeField(v); ok && at < len(rec.Fields) {
				fmt.Fprintf(sb, binCheckKeyFormat, bl.R, binCheckIntKey, goInt64+lparen+row+dot+g.fieldRead(rec, rec.Fields[at])+rparen)
			}
		}
		fmt.Fprintf(sb, setRowFormat, row, ir.GoIDStore, ir.GoRetiredStore, id, file+binRetiredCall+bl.I+rparen)
		return
	}
	kf := g.keyField(v.Type)
	key := row + dot + g.keyMember(rec, kf)
	kt := kf.Type
	text := goString + lparen + key + rparen
	if kt.Kind == types.Ref {
		leaf := ir.RefLeaf(kt)
		text = cmp.Or(wire, g.binKeyText(kt, key))
		if leaf.Coded != nil {
			fmt.Fprintf(sb, binCheckKeyFormat, bl.R, binCheckIntKey, goInt64+lparen+key+dot+ir.GoCode+callSuffix+rparen)
			return
		}
		kt = g.binKeyType(kt)
	}
	switch kt.Kind {
	case types.Int:
		fmt.Fprintf(sb, binCheckKeyFormat, bl.R, binCheckIntKey, goInt64+lparen+key+rparen)
	case types.Enum:
		fmt.Fprintf(sb, binCheckKeyFormat, bl.R, binCheckEnumKey, strings.TrimPrefix(strings.TrimSuffix(g.binOrdinalOf(kt, key), rparen), goInt64+lparen))
	default:
		fmt.Fprintf(sb, binCheckKeyFormat, bl.R, binCheckStringKey, text)
	}
}

// binColumnCompare compares a and b, keys of type t, in the key column's order (BINARY.md §5.5): strings by bytes, integers by value, enums by ordinal, a coded id by its code, another package's closed id by its key.
func (g *gen) binColumnCompare(t ir.TypeRef, a, b string) string {
	c := g.ownRT() + binCompareCall
	if t.Kind == types.Ref {
		leaf := ir.RefLeaf(t)
		switch {
		case leaf.Coded != nil && g.idRef(leaf):
			return c + a + dot + ir.GoCode + callSuffix + listSep + b + dot + ir.GoCode + callSuffix + rparen
		case g.idRef(leaf):
			return c + a + dot + ir.GoString + callSuffix + listSep + b + dot + ir.GoString + callSuffix + rparen
		case ir.IsTableRef(leaf.Ref), isFieldRef(leaf.Ref):
			return c + a + listSep + b + rparen
		}
		return g.binColumnCompare(g.binKeyType(t), a, b)
	}
	if t.Kind == types.Enum {
		return c + g.binOrdinalOf(t, a) + listSep + g.binOrdinalOf(t, b) + rparen
	}
	return c + a + listSep + b + rparen
}

// binSnapshot writes <P>Snapshot, Load<P>Snapshot over `.cbin` files, <P>Store and Store (CODEGEN.md §5.11; D9): each value's file read and its head checked in turn, in declaration order, then each value's chunks in that order, so a ref into another value of the snapshot is checked against that value's key column as its row is read.
func (g *gen) binSnapshot() {
	var vals []binSnapValue
	for _, v := range g.emitted {
		if !v.Reload {
			continue
		}
		getter := g.names.ContainerName(v)
		sv := binSnapValue{
			Doc: docFor(getter, v.Doc), Store: g.names.ValueStore(v), Type: g.valueType(v), Getter: getter, Open: g.names.OpenFunc(v),
			File: strconv.Quote(pathSep + v.Name + types.BinaryDataExt), F: g.temp(localFile), B: g.temp(binBytesLocal),
		}
		if g.names.HoldsFile(v) {
			sv.FileStore = ir.GoFileStore
		}
		out := g.bl.S + dot + sv.Store
		if !isContainer(v) {
			out = ampersand + out
		}
		sv.Rows = g.binRowsText(v, out, g.bl.S, sv.F)
		vals = append(vals, sv)
	}
	if len(vals) == 0 {
		return
	}
	names := g.names.Snapshot()
	g.exec(tmplBinSnapshot, binSnapView{
		Snap: names.Type, StoreType: names.Store, Pkg: g.p.Name, GoPkg: g.e.GoPackage, RT: g.ownRT(),
		Atomic: g.use(atomicPath, atomicName), Values: vals, L: g.bl,
	})
}

// binSnapValue is one @reload value of the snapshot: its storage, opener, file and the text reading its rows.
type binSnapValue struct {
	Doc, Store, Type, Getter, Open, File, F, B, FileStore, Rows string
}

// binSnapView is the shape of text/bin.txt's snapshot.
type binSnapView struct {
	Snap, StoreType, Pkg, GoPkg, RT, Atomic string
	Values                                  []binSnapValue
	L                                       binLocals
}
