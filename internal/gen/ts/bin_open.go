package tsgen

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// Generated text of two or more lines, read from text/.
var (
	//go:embed text/binread.txt
	binTableOpenerFormat string
	//go:embed text/binvalue.txt
	binValueOpenerFormat string
)

// binKeyPlan is how an opener reads its file (BINARY.md §5.5): its keys' TypeScript type, the head's expectation of them, its row type and the read of row `$i`, the key of row `$i`, the search of a key, and the check of a row's key or code field against it.
type binKeyPlan struct {
	k, spec   string
	row, read string
	key, own  func(i string) string
	// rowKey is key read through the row's cursor, when it has a faster read.
	rowKey     func(i string) string
	search     string
	field      string
	coded      bool
	big        bool
	fromCode   string
	codesConst string
}

// binOpeners writes, per data-mode value, `export const <v>AllocPerByte` and `export function open<V>(bytes)` (CODEGEN.md §8.3, ADR-0028 §8 D1, D4).
func (g *gen) binOpeners() {
	g.binDeepFile = g.binDeepValues()
	for _, v := range g.emitted {
		eff := ir.TSEffective(v.TS, v.Name)
		alloc := g.declare(eff+binAllocSuffix, v.Name)
		g.add(fmt.Sprintf(constFormat, alloc, strconv.Itoa(g.allocPerByte(v))))
		name := g.declare(binOpenPrefix+ir.UpperCamel(eff), v.Name)
		switch {
		case v.Type.Kind == types.Table:
			g.binTableOpener(v, name)
		case v.Type.Kind == types.List && v.Type.KeyedBy != nil:
			g.binKeyedOpener(v, name)
		case v.Type.Kind == types.Record:
			g.binRecordOpener(v, name)
		default:
			g.failf(ErrMalformed, malformedDataValue, v.Name)
		}
	}
}

// binRecordOpener is open<V> of a record value: its whole file, its one chunk read at open (BINARY.md §6.4).
func (g *gen) binRecordOpener(v *ir.Value, name string) {
	rec := g.recordOf(v.Type.Named)
	g.need(rec)
	eff := ir.TSEffective(v.TS, v.Name)
	g.add(fmt.Sprintf(binValueOpenerFormat, name, g.named(rec), quote(v.Name+types.BinaryDataExt), eff+schemaSuffix, quote(v.Name), g.readerName(rec)))
}

// binTableOpener is open<V> of a table: rows CanonRow<T, K> with the head's ids and retired bits, a findBy<F> per @stable field, a coded table's code field's through its id (CODEGEN.md §5.9, §8.3).
func (g *gen) binTableOpener(v *ir.Value, name string) {
	rec := g.recordOf(g.tableElem(v))
	code := codeField(v)
	kp := g.binStringKeys(idName(rec))
	if code != nil {
		kp = g.binCodedKeys(v.Type.Coded, code.BigInt, idName(rec), g.p.Name, idName(rec))
		kp.field, kp.coded = fieldProp(code), true
	}
	kp.row = g.rowType(rec, idName(rec))
	rowKey := kp.key
	if kp.rowKey != nil {
		rowKey = kp.rowKey
	}
	kp.read = fmt.Sprintf(binRowLambdaFormat, g.binRowRead(rec, rowKey(binIParam), fmt.Sprintf(binRetiredFormat, binIParam), idName(rec)))
	g.binOpener(v, name, kp, g.binFinderValues(rec, kp.row, code, kp))
}

// binKeyedOpener is open<V> of a keyed list: its records, keyed by their key field, a findBy<F> per @stable field (CODEGEN.md §5.9, §8.3).
func (g *gen) binKeyedOpener(v *ir.Value, name string) {
	rec := g.recordOf(g.elem(v.Type).Named)
	f := g.keyField(v.Type, rec)
	kp := g.binKeyedKeys(f)
	kp.field = fieldProp(f)
	g.need(rec)
	kp.row, kp.read = g.named(rec), fmt.Sprintf(binRowLambdaFormat, fmt.Sprintf(binReadFormat, g.readerName(rec)))
	g.binOpener(v, name, kp, g.binFinderValues(rec, kp.row, nil, kp))
}

// binOpener writes the opener: the head checked with its expectation, the value's row count against its refinement (elementCount at byte 20, the value its site), then the container.
func (g *gen) binOpener(v *ir.Value, name string, kp binKeyPlan, finders string) {
	label := quote(v.Name + types.BinaryDataExt)
	count := ""
	if cond := g.binRefineCond(v.Type, binRowsExpr, binElementCount, false); cond != "" {
		count = fmt.Sprintf(binOpenCountFormat, cond, label, g.binTemplate(binElementCount), quote(v.Name), quote(ir.RangeText(&v.Type)))
	}
	same := ""
	if kp.field != "" {
		own := kp.key
		if kp.own != nil {
			own = kp.own
		}
		same = fmt.Sprintf(binSameFormat, kp.field, own(binIParam), kp.coded)
	}
	finds, _ := g.finders(g.recordOf(rowRecordOf(v)), kp.row, codeField(v))
	ret := fmt.Sprintf(binDataTypeFormat, kp.k, kp.row) + finds
	spec := fmt.Sprintf(binSpecFormat, binKindOf(v), kp.spec, quote(v.Name))
	g.add(fmt.Sprintf(binTableOpenerFormat, name, ret, label, ir.TSEffective(v.TS, v.Name)+schemaSuffix, spec, count, kp.k, kp.row, kp.read, kp.search, same, finders))
}

// rowRecordOf is the record of a table's or keyed list's rows.
func rowRecordOf(v *ir.Value) ir.Type {
	if v.Type.Elem == nil {
		return nil
	}
	return v.Type.Elem.Named
}

// binKindOf is the kind of BINARY.md §5.1 a data-mode value's file has.
func binKindOf(v *ir.Value) int {
	if v.Type.Kind == types.Table {
		return binwire.KindTable
	}
	return binwire.KindKeyed
}

// binStringKeys are a table's String ids, k its id type.
func (g *gen) binStringKeys(k string) binKeyPlan {
	return binKeyPlan{
		k: k, spec: fmt.Sprintf(binSpecKeysFormat, binFormString, 0, 0, false, emptyString),
		key:    func(i string) string { return fmt.Sprintf(binKeyStrFormat, i) + asKw + k },
		rowKey: func(i string) string { return fmt.Sprintf(binKeyCursorFormat, i) + asKw + k },
		search: binFindKeyLambda,
	}
}

// binCodedKeys are a coded table's codes, i64 within the code type of set, bigints when big, their ids, of type k, through pkg's `<id>FromCode` (BINARY.md §5.5, CODEGEN.md §5.3).
func (g *gen) binCodedKeys(set *ir.IDSet, big bool, id, pkg, k string) binKeyPlan {
	lo, hi, _ := types.Basic{K: types.Int, Bits: set.Bits, Signed: set.Signed}.Limits()
	kp := binKeyPlan{k: k, big: big}
	kp.fromCode, kp.codesConst = ir.TSFromCodeName(id), id+codesSuffix
	if pkg != g.p.Name {
		kp.fromCode, kp.codesConst = g.importValue(pkg, kp.fromCode), g.importValue(pkg, kp.codesConst)
	}
	read := binKeyIntFormat
	if kp.big {
		read = binKeyBigFormat
	}
	kp.own = func(i string) string { return fmt.Sprintf(read, i) }
	kp.key = func(i string) string {
		return fmt.Sprintf(callFormat, kp.fromCode, kp.own(i)) + asKw + k
	}
	kp.spec = fmt.Sprintf(binSpecKeysFormat, binFormInt, intText(lo), intText(hi), kp.big, g.binUnsafe(kp.big)) + fmt.Sprintf(binSpecCodedFormat, kp.fromCode, kp.codesConst)
	kp.search = fmt.Sprintf(binCodedSearchFormat, kp.codesConst, kp.codesConst)
	return kp
}

// binUnsafe is the tsUnsafe template of a key column's integers, "" when they are bigints (BINARY.md §6.4).
func (g *gen) binUnsafe(big bool) string {
	if big {
		return emptyString
	}
	return g.binTemplate(binTsUnsafe)
}

// binKeyedKeys are a keyed list's keys, as its key field f holds them at its chain's leaf: a String, an integer, an enum's ordinal, or a coded table's code (BINARY.md §5.5).
func (g *gen) binKeyedKeys(f *ir.Field) binKeyPlan {
	k := g.tsType(f.Type, f.BigInt)
	kt, big := f.Type, f.BigInt
	if f.Type.Kind == types.Ref {
		leaf := ir.RefLeaf(f.Type)
		if leaf.Coded != nil && leaf.Ref != nil && leaf.Ref.Elem != nil {
			rec, _ := leaf.Ref.Elem.(*ir.Record)
			kp := g.binCodedKeys(leaf.Coded, codeFieldBig(rec), idName(leaf.Ref.Elem), leaf.Ref.Pkg, k)
			kp.own = nil
			return kp
		}
		if leaf.Key != nil {
			kt = *leaf.Key
		}
		big = f.Type.Ref != nil && f.Type.Ref.BigInt
	}
	switch kt.Kind {
	case types.Int:
		return g.binIntKeys(k, kt, big)
	case types.Enum:
		if e, ok := kt.Named.(*ir.Enum); ok {
			members := g.membersConst(e)
			return binKeyPlan{
				k: k, spec: fmt.Sprintf(binSpecKeysFormat, binFormOrd, 0, len(e.Members), false, emptyString),
				key:    func(i string) string { return fmt.Sprintf(binKeyOrdFormat, members, i) },
				search: fmt.Sprintf(binFindOrdLambda, members),
			}
		}
	default:
	}
	kp := g.binStringKeys(k)
	if k == tsString {
		kp.key = func(i string) string { return fmt.Sprintf(binKeyStrFormat, i) }
		kp.rowKey = func(i string) string { return fmt.Sprintf(binKeyCursorFormat, i) }
	}
	return kp
}

// binIntKeys are integer keys of type kt, k their TypeScript type, bigints when big.
func (g *gen) binIntKeys(k string, kt ir.TypeRef, big bool) binKeyPlan {
	lo, hi, _ := types.Basic{K: types.Int, Bits: kt.Bits, Signed: kt.Signed}.Limits()
	read := binKeyIntFormat
	if big {
		read = binKeyBigFormat
	}
	return binKeyPlan{
		k: k, spec: fmt.Sprintf(binSpecKeysFormat, binFormInt, intText(lo), intText(hi), big, g.binUnsafe(big)),
		key:    func(i string) string { return fmt.Sprintf(read, i) },
		search: binFindIntLambda, big: big,
	}
}

// binFinderValues are the findBy<F> of a container of rec's rows, row their type: each @stable field's index built from all on first call, a coded table's code field's the row of its id (CODEGEN.md §5.9).
func (g *gen) binFinderValues(rec *ir.Record, row string, code *ir.Field, kp binKeyPlan) string {
	var finds []string
	for _, f := range rec.Fields {
		switch {
		case !f.Stable:
		case f == code:
			finds = append(finds, fmt.Sprintf(binCodedFindFormat, ir.TSFinderName(f), g.tsType(f.Type, f.BigInt), row, kp.fromCode))
		default:
			finds = append(finds, fmt.Sprintf(binFindByFormat, ir.TSFinderName(f), quote(fieldProp(f))))
		}
	}
	if len(finds) == 0 {
		return emptyObject
	}
	return lbrace + space + strings.Join(finds, listSep) + space + rbrace
}
