package cgen

import (
	_ "embed"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The accessors of a data value's container (CODEGEN.md §8a.12 CBR-04).
var (
	//go:embed text/bin/find.txt
	binFindText string
	//go:embed text/bin/find_id.txt
	binFindIDText string
	//go:embed text/bin/scan.txt
	binScanText string
	//go:embed text/bin/get.txt
	binGetText string
	//go:embed text/bin/row_word.txt
	binRowWordText string
	//go:embed text/bin/key_guard.txt
	binKeyGuardText string
)

// words writes a container's accessors: Len and At in the header, Find, then a table's Key, Retired, a coded one's Get and GetId, and its FindBy<F>.
func (d *dataValue) words() {
	pl := d.r.g.pl
	row := pl.Row(d.root)
	d.inl.write(fmt.Sprintf(binLenText, pl.Accessor(d.root, cruntime.CLen), d.typ))
	d.inl.write(fmt.Sprintf(binRowAtText, pl.Accessor(d.root, cruntime.CAt), d.typ, row))
	d.find()
	if d.table() {
		d.tableWords()
	}
	code := -1
	if i, ok := ir.CodeField(d.v); ok {
		code = i
	}
	for i, f := range d.rec.Fields {
		if !f.Stable || f.Input != nil {
			continue
		}
		if i == code {
			d.findCode(f)
			continue
		}
		d.scan(i, f)
	}
}

// keys is the function giving the container's key column as the runtime searches it, written once.
func (d *dataValue) keys() string {
	key := fnKey{word: binStemKeys, of: d.v}
	if name, ok := d.r.made[key]; ok {
		return name
	}
	name := d.r.name(binStemKeys + underscore + d.root)
	d.r.made[key] = name
	ends, text := binMemberKeys, zeroRow
	if d.column.wire.Kind == types.String {
		ends, text = binMemberKeyEnds, binMemberPrefix+binMemberKeyBytes
	}
	d.r.fns.blank()
	d.r.fns.write(fmt.Sprintf(binKeysOfText, name, d.typ, ends, text, d.keysForm()))
	return name
}

// param is a key parameter's C type and how the accessor turns it into the column's key: a guard refusing an id outside its table, "" for none, and the key.
func (d *dataValue) param(t *ir.TypeRef) (typ, guard, key string) {
	typ, _, err := d.r.g.cType(*t)
	if err != nil {
		d.r.fail(d.v.Name)
	}
	k := d.r.g.keyOf(t)
	switch en, _ := k.wire.Named.(*ir.Enum); {
	case k.set != nil:
		return typ, "", fmt.Sprintf(castFormat, intType(bits64, true), cruntime.CParamKey) // the id as it was passed (DECISIONS 781 (1))
	case k.rec != nil:
		guard = fmt.Sprintf(binKeyGuardText, k.pl.IDCount(k.rec))
		return typ, guard, fmt.Sprintf(callFormat, k.helper(cruntime.CToWire), cruntime.CParamKey)
	case en != nil && en.Codes != nil:
		return typ, "", fmt.Sprintf(binOrdinalOfFormat, d.r.enumHelper(en, cruntime.CToPosition), cruntime.CParamKey)
	}
	return typ, "", columnKey(k.wire, cruntime.CParamKey)
}

// enumHelper is the public helper word of enum en.
func (r *reader) enumHelper(en *ir.Enum, word string) string {
	pl := r.g.plan(en)
	return pl.Helper(pl.EnumName(en), word)
}

// find writes Find: a binary search over the head's order; on a coded table the key's id by FromWire, then as Get finds it; the handle 0 and false for none.
func (d *dataValue) find() {
	pl := d.r.g.pl
	w := word{ret: boolType, name: pl.Accessor(d.root, cruntime.CFind), args: binFindArgs}
	if d.table() {
		w.params = fmt.Sprintf(findParams, d.typ, strType, pl.Row(d.root))
		w.body = fmt.Sprintf(binFindText, d.keys(), "", binFindStr, cruntime.CParamKey)
		if d.v.Type.Coded != nil {
			w.body = fmt.Sprintf(binFindIDText, d.keys(), d.column.id(), d.column.helper(cruntime.CFromWire))
		}
		d.add(w, "")
		return
	}
	typ, guard, key := d.param(&d.field.Type)
	w.params = fmt.Sprintf(findParams, d.typ, typ, pl.Row(d.root))
	w.body = fmt.Sprintf(binFindText, d.keys(), guard, finder(d.column.wire), key)
	d.add(w, "")
}

// tableWords writes a table's Key and Retired, and a coded one's Get and GetId, each trapping on a row past Len and Get on an id no row has.
func (d *dataValue) tableWords() {
	pl := d.r.g.pl
	params := fmt.Sprintf(rowParams, d.typ, pl.Row(d.root))
	key := binRowKeyStr
	if d.v.Type.Coded != nil {
		key = fmt.Sprintf(callFormat, d.column.helper(cruntime.CToWire), d.column.idOf(binRowKeyInt))
	}
	d.add(word{ret: strType, name: pl.Accessor(d.root, cruntime.CKey), params: params, args: rowArgs, body: d.rowWord(key)}, "")
	d.add(word{ret: boolType, name: pl.Accessor(d.root, cruntime.CRetired), params: params, args: rowArgs, body: fmt.Sprintf(binRowWordText, "", "", binRowRetired)}, "")
	if d.v.Type.Coded == nil {
		return
	}
	id := d.column.id()
	d.add(word{
		ret: pl.Row(d.root), name: pl.Accessor(d.root, cruntime.CGet), params: fmt.Sprintf(idParams, d.typ, id), args: binGetArgs,
		body: fmt.Sprintf(binGetText, pl.Row(d.root), d.keys()),
	}, "")
	d.add(word{ret: id, name: pl.Accessor(d.root, cruntime.CGetID), params: params, args: rowArgs, body: d.rowWord(d.column.idOf(binRowKeyInt))}, "")
}

// rowWord is the body of an accessor giving x, read from the key column at its row.
func (d *dataValue) rowWord(x string) string {
	var set writer
	set.line(1, binKeysSetFormat, d.keys())
	return fmt.Sprintf(binRowWordText, binKeysDecl, set.String(), x)
}

// findCode writes a coded table's FindBy<F> of its code field: its key column's own search, false and the handle 0 for a code no row has.
func (d *dataValue) findCode(f *ir.Field) {
	typ, _, key := d.param(&f.Type)
	d.add(word{
		ret: boolType, name: d.r.g.pl.FindByName(d.v, f), params: fmt.Sprintf(findParams, d.typ, typ, d.r.g.pl.Row(d.root)), args: binFindArgs,
		body: fmt.Sprintf(binFindText, d.keys(), "", finder(d.column.wire), key),
	}, "")
}

// scan writes FindBy<F> of any other @stable field, a String or an integer: the rows in file order, each read up to the field, the first that holds the key.
func (d *dataValue) scan(i int, f *ir.Field) {
	typ, _, err := d.r.g.cType(f.Type)
	if err != nil {
		d.r.fail(f.Name)
		return
	}
	plan := binwire.PlanOf(d.rec.Fields, d.rec.Methods)
	at := slices.IndexFunc(plan.Slots, func(s binwire.Slot) bool { return s.Field == d.rec.Fields[i] })
	var steps writer
	d.r.skipSlots(&steps, plan, at)
	same := fmt.Sprintf(strEqFormat, binGetStr, cruntime.CParamKey)
	if f.Type.Kind == types.Int {
		read := binGetSigned
		if f.Type.Bits != 0 && !f.Type.Signed {
			read = binGetUnsigned
		}
		same = fmt.Sprintf(binSameFormat, fmt.Sprintf(castFormat, typ, read), cruntime.CParamKey)
	}
	d.add(word{
		ret: boolType, name: d.r.g.pl.FindByName(d.v, f), params: fmt.Sprintf(findParams, d.typ, typ, d.r.g.pl.Row(d.root)), args: binFindArgs,
		body: fmt.Sprintf(binScanText, indented(fillArea(areaBytes(plan), steps.String())+steps.String(), 1), same),
	}, "")
}

// read writes Read: the row's checked bytes decoded into the caller's view; none for a record that holds nothing (DECISIONS 780).
func (d *dataValue) read() {
	c := class{d.rec, d.rec.QName(), d.rec.Doc, d.rec.Fields, d.rec.Methods}
	if d.r.g.viewless(c) {
		return
	}
	pl, view := d.r.g.pl, d.r.g.plan(d.rec).ViewName(d.rec)
	w := word{ret: voidType, name: pl.Accessor(d.root, cruntime.CRead)}
	if d.container() {
		w.params = fmt.Sprintf(outParam, fmt.Sprintf(rowParams, d.typ, pl.Row(d.root)), view)
		w.args = rowArgs + argSep + cruntime.CParamOut
		w.body = fmt.Sprintf(binReadRowText, d.r.filler(d.rec))
	} else {
		w.params = fmt.Sprintf(outParam, fmt.Sprintf(containerParam, d.typ), view)
		w.args = cruntime.CParamView + argSep + cruntime.CParamOut
		w.body = fmt.Sprintf(binReadValueText, d.r.filler(d.rec))
	}
	d.add(w, "")
}

// id is what an open tells the runtime of a coded key (CBR-02): the codes a member has and, for a coded table, each member's code and key in the codes' order; its declaration, and the argument naming it.
func (d *dataValue) id() (decl, arg string) {
	if d.column.set == nil {
		return "", nullText
	}
	member, n := nullText, 0
	if d.table() && len(d.column.set.Codes) > 0 {
		member, n = d.memberAt(), len(d.column.set.Codes)
	}
	return fmt.Sprintf(binOpenIDText, d.r.held(d.column), member, n), binIDArg
}

// memberAt is the function giving a coded table's i-th member, codes ascending: its code and its key, read from the id's own tables, or from the codes in that order where those hold none (codeInOrder).
func (d *dataValue) memberAt() string {
	k, name := d.column, d.r.name(binStemMember+underscore+d.rec.QName())
	d.r.fns.blank()
	code := d.r.g.codeReads[d.rec]
	if code == "" {
		codes := make([]string, 0, len(k.set.Codes))
		for _, c := range slices.Sorted(slices.Values(k.set.Codes)) {
			codes = append(codes, codeText(k.set, c))
		}
		table := d.r.name(binStemCodes + underscore + d.rec.QName())
		d.r.fns.write(fmt.Sprintf(binCodesText, k.codeType(), table, valueLines(codes)))
		code = fmt.Sprintf(elemFormat, table, cruntime.CParamIndex)
	}
	d.r.fns.write(fmt.Sprintf(binMemberAtText, name, k.codeType(), code, k.helper(cruntime.CToWire), k.id()))
	return name
}

// codeText is a code as a constant of its set's type.
func codeText(set *ir.IDSet, code int64) string {
	return intMacro(width(ir.TypeRef{Bits: set.Bits}), set.Signed, code)
}
