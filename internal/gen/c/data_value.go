package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// A data value's block (CODEGEN.md §8a.12 CBR-01-CBR-04): its container, its open, its accessors and their wrappers.
var (
	//go:embed text/bin/open.txt
	binOpenText string
	//go:embed text/bin/open_row.txt
	binOpenRowText string
	//go:embed text/bin/open_key.txt
	binOpenKeyText string
	//go:embed text/bin/open_first.txt
	binOpenFirstText string
	//go:embed text/bin/refuse_head.txt
	binRefuseHeadText string
	//go:embed text/bin/open_id.txt
	binOpenIDText string
	//go:embed text/bin/member_at.txt
	binMemberAtText string
	//go:embed text/bin/codes.txt
	binCodesText string
	//go:embed text/bin/keys_of.txt
	binKeysOfText string
	//go:embed text/bin/wrapper.txt
	binWrapperText string
	//go:embed text/bin/wrapper_void.txt
	binWrapperVoidText string
	//go:embed text/bin/container.txt
	binContainerText string
	//go:embed text/bin/len.txt
	binLenText string
	//go:embed text/bin/row_at.txt
	binRowAtText string
	//go:embed text/bin/read_row.txt
	binReadRowText string
	//go:embed text/bin/read_value.txt
	binReadValueText string
	//go:embed text/bin/open_doc.txt
	binOpenDocText string
	//go:embed text/bin/open_head.txt
	binOpenHeadText string
	//go:embed text/bin/open_locals.txt
	binOpenLocalsText string
	//go:embed text/bin/open_rows.txt
	binOpenRowsText string
	//go:embed text/bin/open_scratch.txt
	binOpenScratchText string
	//go:embed text/bin/check_file.txt
	binCheckFileText string
	//go:embed text/bin/scratch_size.txt
	binScratchSizeText string
	//go:embed text/bin/scratch_doc.txt
	binScratchDocText string
	//go:embed text/bin/size_doc.txt
	binSizeDocText string
	//go:embed text/bin/stack_doc.txt
	binStackDocText string
	//go:embed text/bin/levels_doc.txt
	binLevelsDocText string
)

// dataValue is one value of a data emit being written: its names, its row's record, its key column, whether it takes a scratch (CBR-08), its header text and the bases of the names it stamps (CS-04); once closed, the types it reaches and its block as a stamp hashes it.
type dataValue struct {
	r         *reader
	v         *ir.Value
	rec       *ir.Record
	root, typ string
	column    keyForm // the head's key column, its wire type Bool for none
	field     *ir.Field
	members   []contextMember
	scratch   bool
	checked   int // the words of a level of its recursive values as its open checks them, 0 for none (CBR-07)
	passed    int // and as its accessors step over them
	stack     int // the most stack its open takes (CBR-07)
	h, inl    writer
	bases     []string
	reached   string
	text      string
}

// contextMember is one member of a container (CBR-03): its name and the head's place it holds.
type contextMember struct{ name, from string }

// value writes value v's block, its open and its accessors.
func (r *reader) value(v *ir.Value) error {
	d := &dataValue{r: r, v: v, root: r.g.pl.RootPosition(v), typ: r.g.pl.Container(v), scratch: r.g.pl.TakesScratch(v)}
	t := &v.Type
	if ir.IsContainer(v) {
		t = v.Type.Elem
	}
	rec, ok := t.Named.(*ir.Record)
	if !ok {
		return fmt.Errorf(fmtKindOf, errMalformed, t.Kind)
	}
	d.rec = rec
	d.keyColumn()
	d.members = d.context()
	if v.Reload {
		d.openTogether()
	} else {
		d.open()
	}
	if ir.IsContainer(v) {
		d.words()
	}
	d.read()
	(&dataWalk{d: d, segments: map[ir.Type]bool{}}).root(rec)
	d.close(t)
	return r.g.err
}

// container reports a table or a keyed list, whose rows its accessors name.
func (d *dataValue) container() bool { return ir.IsContainer(d.v) }

// table reports a table, whose key column holds its entries' keys or codes.
func (d *dataValue) table() bool { return d.v.Type.Kind == types.Table }

// keyColumn is what the head's key column holds (BINARY.md §5.5): a table's keys, a coded table's codes, a keyed list's key field at its chain's leaf; and the row's field judged against it (`keyField`, `codeField`).
func (d *dataValue) keyColumn() {
	switch {
	case !d.container():
	case d.v.Type.Kind == types.List:
		i := slices.IndexFunc(d.rec.Fields, func(f *ir.Field) bool { return f.Name == d.v.Type.KeyedBy.Name })
		if i < 0 {
			d.r.fail(d.v.Name)
			return
		}
		d.field = d.rec.Fields[i]
		d.column = d.r.g.keyOf(&d.field.Type)
	case d.v.Type.Coded != nil:
		set := d.v.Type.Coded
		d.column = keyForm{wire: ir.TypeRef{Kind: types.Int, Bits: set.Bits, Signed: set.Signed}, set: set, pl: d.r.g.pl, rec: d.rec}
		if i, ok := ir.CodeField(d.v); ok {
			d.field = d.rec.Fields[i]
		}
	default:
		d.column = keyForm{wire: ir.TypeRef{Kind: types.String}}
	}
}

// context are the container's members after the bytes (CBR-03): the offsets its accessors read.
func (d *dataValue) context() []contextMember {
	out := []contextMember{{cruntime.CMemberHead, cruntime.BinHeadHead}}
	if !d.container() {
		return out
	}
	out = append(out, contextMember{cruntime.CMemberRows, cruntime.BinHeadRows}, contextMember{cruntime.CMemberDir, cruntime.BinHeadDir})
	if d.column.wire.Kind == types.String {
		out = append(out, contextMember{cruntime.CMemberKeyEnds, cruntime.BinHeadKeys}, contextMember{cruntime.CMemberKeyBytes, cruntime.BinHeadText})
	} else {
		out = append(out, contextMember{cruntime.CMemberKeys, cruntime.BinHeadKeys})
	}
	out = append(out, contextMember{cruntime.CMemberOrder, cruntime.BinHeadOrder})
	if d.table() {
		out = append(out, contextMember{cruntime.CMemberRetired, cruntime.BinHeadRetired})
	}
	return out
}

// word is an out-of-line accessor (CBR-01): defined in .gen.c under its stamped name, behind a static inline wrapper of its public name.
type word struct{ doc, ret, name, params, args, body string }

// levelsIn declares the levels, of words each, that an accessor's body steps over a recursive value in, held the bytes they take; "" and 0 for a body that takes none.
func levelsIn(body string, words int) (decls string, held int) {
	if _, names := usedIn(body, binLevelsParameter); names == "" {
		return "", 0
	}
	decls = fmt.Sprintf("    uint32_t words[CANON_BIN_LEVELS * %du];\n", words)
	if _, names := usedIn(body, binLeftParameter); names != "" {
		decls += fmt.Sprintf("    const %s = CANON_BIN_LEVELS;\n", binLeftParam)
	}
	return decls, binwire.MaxDepth * words * binWordBytes
}

// levelsDoc is doc and the held bytes of levels an accessor takes, which make it take more than its value's open: its own bound beside it where doc states none, the open's figure standing for what else it takes (CBR-07, DECISIONS 787 (6); TestCBinStack measures it).
func (d *dataValue) levelsDoc(doc string, held int) string {
	if held == 0 {
		return doc
	}
	if doc == "" {
		doc = fmt.Sprintf(binStackDocText, d.stack+held)
	}
	return doc + newline + fmt.Sprintf(binLevelsDocText, held)
}

// add declares accessor w in the header and defines it in .gen.c; the wrapper of the value's open reads the stamps in place of cruntime.BinReadsMark.
func (d *dataValue) add(w word, reads string) {
	g, words := d.r.g, d.passed
	if w.name == g.pl.Accessor(d.root, cruntime.CScratchSize) {
		words = d.checked
	}
	decls, held := levelsIn(w.body, words)
	w.body, w.doc = decls+w.body, d.levelsDoc(w.doc, held)
	d.bases = append(d.bases, w.name)
	stamped := g.pl.Stamped(w.name, zeroStamp)
	d.inl.line(0, prototypeFormat, w.ret, stamped, w.params)
	d.inl.doc(0, w.doc)
	wrapper := binWrapperText
	if w.ret == voidType {
		wrapper = binWrapperVoidText
	}
	d.inl.write(fmt.Sprintf(wrapper, w.ret, w.name, w.params, reads, stamped, w.args))
	d.r.defs.blank()
	d.r.defs.write(fmt.Sprintf(definedFnFormat, w.ret, stamped, w.params, w.body))
}

// close writes the value's header block, its container, its row type, then its accessors; those of an @reload value read no stamp, its snapshot's open does (CBR-14).
func (d *dataValue) close(t *ir.TypeRef) {
	g := d.r.g
	d.reached = g.reached(t) // a coded table's own id is named by its Get, in the text
	externs, reads := "", ""
	if !d.v.Reload {
		externs, reads = g.stampReads(d.reached)
	}
	var members writer
	for _, m := range d.members {
		members.line(1, memberFormat, countType, m.name)
	}
	d.h.doc(0, d.v.Doc)
	d.h.write(fmt.Sprintf(binContainerText, d.typ, members.String(), cruntime.CMemberBytes))
	if d.container() {
		d.h.line(0, rowTypeFormat, g.pl.Row(d.root))
	}
	d.h.write(externs)
	d.h.write(strings.ReplaceAll(d.inl.String(), cruntime.BinReadsMark, reads))
	d.seal("")
}

// seal writes the block under the hash of its text and of beside, with the blocks of every type they name or fill (CBR-01).
func (d *dataValue) seal(beside string) {
	g, text, defs := d.r.g, d.h.String(), d.r.defs.String()
	d.text = g.zeroed(text)
	stamp := stampOf(d.text + beside + g.namedTypes(text+beside+space+d.reached))
	var pairs []string
	for _, base := range d.bases {
		pairs = append(pairs, g.pl.Stamped(base, zeroStamp), g.pl.Stamped(base, stamp))
	}
	stamped := strings.NewReplacer(pairs...)
	g.h.write(stamped.Replace(text))
	g.h.blank()
	d.r.defs = writer{}
	d.r.defs.write(stamped.Replace(defs))
}

// reached are the C names of the types a value of type t holds, at any depth: what a reader of it names or fills.
func (g *gen) reached(t *ir.TypeRef) string {
	var names []string
	g.reach(t, map[ir.Type]bool{}, &names)
	return strings.Join(names, space)
}

// reach appends the names of the types under t to names, the classes met so far left out.
func (g *gen) reach(t *ir.TypeRef, met map[ir.Type]bool, names *[]string) {
	if t.Kind == types.LitUnion {
		g.reach(t.Elem, met, names)
		return
	}
	if t.Kind == types.Ref {
		if k := g.keyOf(t); k.rec != nil {
			*names = append(*names, k.id())
		} else {
			g.reach(&k.wire, met, names)
		}
		return
	}
	if t.Named == nil || met[t.Named] {
		return
	}
	met[t.Named] = true
	if rec, ok := t.Named.(*ir.Record); ok && g.pl.Viewless(rec) {
		return // it has no C name and holds no type that has one
	}
	switch x := t.Named.(type) {
	case *ir.Enum:
		*names = append(*names, g.plan(x).EnumName(x))
	case *ir.Variant:
		*names = append(*names, g.plan(x).ViewName(x), g.plan(x).KindName(x))
	case *ir.Dependent:
		*names = append(*names, g.plan(x).ViewName(x), g.plan(x).BranchName(x))
	default:
		*names = append(*names, g.plan(x).ViewName(x))
	}
	for _, part := range partsOf(t.Named) {
		g.reach(part, met, names)
	}
}

// open writes the value's open (CBR-01, CBR-02, CBR-09): the container left empty, the head and every row checked, and only then the container. One that takes a scratch checks them in a function its ScratchSize calls too (CBR-08).
func (d *dataValue) open() {
	empty, kept := d.filled(cruntime.CParamBytes)
	rows := d.head(binOpenLocalsText) + d.chunks(&columns{values: []*ir.Value{d.v}})
	d.checked, d.passed = d.r.levelsOf(d.rowType())
	d.stack = d.r.stackOf(d)
	w := word{ret: boolType, name: d.r.g.pl.Accessor(d.root, cruntime.COpen), params: fmt.Sprintf(cruntime.BinOpenParams, d.typ), args: cruntime.BinOpenArgs}
	w.doc = fmt.Sprintf(binOpenDocText, d.v.Name, d.stack)
	if !d.scratch {
		w.body = fmt.Sprintf(binOpenText, empty, rows, kept)
		d.add(w, cruntime.BinReadsMark)
		return
	}
	u := d.r.scratchOf(d.checked, binScratchVar)
	check, size := d.r.name("check_"+d.root), d.r.g.pl.Accessor(d.root, cruntime.CScratchSize)
	d.r.fns.blank()
	d.r.fns.write(fmt.Sprintf(binCheckFileText, check, d.v.Name, rows))
	w.doc += fmt.Sprintf(binScratchDocText, size, u.bound)
	w.params, w.args = fmt.Sprintf(cruntime.BinOpenScratchParams, d.typ), cruntime.BinOpenScratchArgs
	w.body = fmt.Sprintf(binOpenScratchText, empty, check, kept, u.held, u.own)
	d.add(w, cruntime.BinReadsMark)
	d.add(word{
		doc: fmt.Sprintf(binSizeDocText, w.name, d.stack+u.bytes), ret: boolType, name: size,
		params: "const uint8_t *bytes, size_t len, size_t *need, canon_bin_error *err", args: "bytes, len, need, err",
		body: fmt.Sprintf(binScratchSizeText, check, u.measured, u.own),
	}, "")
}

// filled are the assignments leaving the container empty, and those giving it the bytes and the places of a checked head (CBR-03).
func (d *dataValue) filled(bytes string) (empty, kept string) {
	var none, all writer
	none.line(1, assignFormat, cruntime.BinMemberPrefix+cruntime.CMemberBytes, nullText)
	all.line(1, assignFormat, cruntime.BinMemberPrefix+cruntime.CMemberBytes, bytes)
	for _, m := range d.members {
		none.line(1, assignFormat, cruntime.BinMemberPrefix+m.name, zeroRow)
		all.line(1, assignFormat, cruntime.BinMemberPrefix+m.name, m.from)
	}
	return none.String(), all.String()
}

// head checks a file's head, then its row count's refinement at offset 20; locals are those of what follows it.
func (d *dataValue) head(locals string) string {
	id, idArg := d.id()
	lo, hi := d.keyRange()
	expect := fmt.Sprintf(cruntime.BinExpectFormat, lo, hi, len(d.v.Schema), d.fileKind(), d.keysForm())
	return fmt.Sprintf(binOpenHeadText, expect, quote(d.v.Schema, true), locals, id, idArg, d.count())
}

// chunks checks every row of every chunk, its refs looked up in the key columns of refs.
func (d *dataValue) chunks(refs *columns) string { return fmt.Sprintf(binOpenRowsText, d.row(refs)) }

// fileKind and keysForm are what the head says of the value (BINARY.md §5.1, §5.5).
func (d *dataValue) fileKind() string { return binFileKinds[d.v.Type.Kind] }

func (d *dataValue) keysForm() string {
	if !d.container() {
		return binKeysForms[types.Never]
	}
	return binKeysForms[d.column.wire.Kind]
}

// keyRange is the range of an integer, a code or an ordinal key (BINARY.md §5.5): its type's, or 0 to the member count less one.
func (d *dataValue) keyRange() (lo, hi string) {
	least, most := int64(0), int64(0)
	switch t := d.column.wire; {
	case !d.container() || t.Kind == types.String:
	case t.Kind == types.Enum:
		if en, ok := t.Named.(*ir.Enum); ok {
			most = int64(len(en.Members)) - 1
		}
	default:
		least, most, _ = types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed || t.Bits == 0}.Limits()
	}
	return intMacro(bits64, true, least), intMacro(bits64, true, most)
}

// count refuses a row count outside a keyed list's refinement, at the count's own offset (`elementCount`; BINARY.md §6.1 step 14).
func (d *dataValue) count() string {
	t := &d.v.Type
	if t.Kind != types.List || t.Range == nil {
		return ""
	}
	cond := lengthOutside(t, cruntime.BinHeadRows)
	if cond == "" {
		return ""
	}
	return indented(fmt.Sprintf(binRefuseHeadText, cond, d.r.refuser(binStemRefuse), d.r.refusal(cruntime.BinVariantElementCount, d.v.Name, ir.RangeText(t))), 1)
}

// row checks one row: its record, that no byte of it is left (`rowLength`), then its key field or its code field against the head (`keyField`, `codeField`; BINARY.md §6.2).
func (d *dataValue) row(refs *columns) string {
	t := d.rowType()
	o := judged{refs: refs, key: d.field, deep: deepType(t), scratch: d.scratch}
	if !holdAny([]*ir.TypeRef{t}, d.r.refsInto(refs)) {
		o.refs = nil
	}
	first, call, own := "", "", ""
	if !ir.ZeroSize(t) {
		if o.deep {
			call = cruntime.BinEnterRow // a row is level 1
		}
		call += fmt.Sprintf(cruntime.BinJudgeRowFormat, d.r.judge(t, o), o.args(map[string]string{binKeysVar: cruntime.BinHeadKeysArg, binFirstVar: cruntime.BinRowFirstArg}))
	}
	if d.field != nil {
		first, own = binOpenFirstText, d.sameKey()
	}
	return fmt.Sprintf(binOpenRowText, first, call, own)
}

// rowType is the type of the value's rows, its own for a record value.
func (d *dataValue) rowType() *ir.TypeRef {
	if d.container() {
		return d.v.Type.Elem
	}
	return &d.v.Type
}

// sameKey refuses a row whose key field, read again where the row's checks left it, is not its key in the head.
func (d *dataValue) sameKey() string {
	code := cruntime.BinVariantKeyField
	if d.table() {
		code = cruntime.BinVariantCodeField
	}
	differs := binKeyDiffers[types.Int]
	switch t := d.column.wire; {
	case t.Kind == types.String:
		differs = binKeyDiffers[types.String]
	case t.Kind == types.Enum || !t.Signed && t.Bits != 0:
		differs = binKeyDiffers[types.Enum]
	}
	return fmt.Sprintf(binOpenKeyText, differs, d.r.use(binStemRefuseRow), code)
}
