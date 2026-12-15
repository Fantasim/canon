package tsgen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binCode is the TypeScript reading one value from the cursor `$c` (BINARY.md §4, §6.3): statements, then the expression of the value.
type binCode struct {
	stmts []string
	expr  string
}

// lambda is code as a reader `($c) => …`, its statements in a block.
func (c binCode) lambda() string {
	if len(c.stmts) == 0 {
		return fmt.Sprintf(binLambdaFormat, c.expr)
	}
	return fmt.Sprintf(binBlockLambdaFormat, strings.Join(c.stmts, space), c.expr)
}

// binValue reads a value of t written as its own bytes at site s, with the reader of its kind (binKinds, DECISIONS 26); a value whose type an argument read in its record makes Never is recorded for that record's end (BINARY.md §6.3).
func (g *gen) binValue(t ir.TypeRef, s binSite) binCode {
	if int(t.Kind) >= len(binKinds) || binKinds[t.Kind] == nil {
		g.failf(errUnsupported, unsupportedKind, kindText(t.Kind), g.at)
		return binCode{expr: tsUndefined}
	}
	id := binNoneID(t, s)
	code := binKinds[t.Kind](g, t, s)
	if id != "" {
		return binCode{expr: fmt.Sprintf(binDepFormat, id, code.lambda())}
	}
	return code
}

// binNoneID is the number of a value of t its record judges for an argument reading none (BINARY.md §6.3): in a dependent value's arm, its reader's next; else its record's check, "" for none.
func binNoneID(t ir.TypeRef, s binSite) string {
	if s.nest != nil && len(t.NoneArgs) > 0 {
		id, _ := s.nest.id(0)
		return id
	}
	if k, ok := s.class.noneCheck(t.NoneArgs, s); ok {
		return strconv.Itoa(k)
	}
	return ""
}

// binBool is a Bool outside a bit area: one byte (BINARY.md §4.1).
func binBool(*gen, ir.TypeRef, binSite) binCode { return binCode{expr: binScalarReads[types.Bool]} }

// binInteger is an integer within its type (intRange), past ±(2^53 - 1) refused at a number position (tsUnsafe), then within its refinement (BINARY.md §6.3).
func binInteger(g *gen, t ir.TypeRef, s binSite) binCode {
	lo, hi, _ := types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}.Limits()
	typ := quote(binBasic(t))
	wide := t.Bits >= int64Bits
	var read string
	switch {
	case wide && s.big:
		read = fmt.Sprintf(binIntBigFormat, t.Signed, typ)
	case wide:
		read = fmt.Sprintf(binIntFormat, t.Signed, typ)
	case t.Signed:
		read = fmt.Sprintf(binSFormat, intText(lo), intText(hi), typ)
	default:
		read = fmt.Sprintf(binUFormat, intText(hi), typ)
	}
	if s.big && !wide {
		read = fmt.Sprintf(callFormat, bigintFn, read)
	}
	if (s.big || !wide) && t.Range == nil {
		return binCode{expr: read}
	}
	v := g.local()
	stmts := []string{fmt.Sprintf(localFormat, v, read)}
	if wide && !s.big {
		stmts = append(stmts, g.binFail(fmt.Sprintf(binIsBigFormat, v), binAt, binTsUnsafe, s))
	}
	return binCode{stmts: append(stmts, g.binRefine(t, v, binAt, binValueVariant, s)...), expr: v}
}

// binFloat is a Float or Float32, little-endian through DataView, finite and not -0, then within its refinement.
func binFloat(g *gen, t ir.TypeRef, s binSite) binCode {
	read := binF64Read
	if t.Bits == float32Bits {
		read = binF32Read
	}
	return g.binScalar(t, read, binAt, s)
}

// binScalar is read held in a local and refined against t's range at at, or read alone when t has no refinement.
func (g *gen) binScalar(t ir.TypeRef, read, at string, s binSite) binCode {
	if t.Range == nil {
		return binCode{expr: read}
	}
	v := g.local()
	return binCode{stmts: append([]string{fmt.Sprintf(localFormat, v, read)}, g.binRefine(t, v, at, binValueVariant, s)...), expr: v}
}

// binString is a String: its length, then UTF-8, then its byte length within its refinement (byteLength).
func binString(g *gen, t ir.TypeRef, s binSite) binCode {
	if t.Range == nil {
		return binCode{expr: binScalarReads[types.String]}
	}
	v := g.local()
	return binCode{stmts: append([]string{fmt.Sprintf(localFormat, v, binScalarReads[types.String])}, g.binRefine(t, binSizeExpr, binAt, binByteLength, s)...), expr: v}
}

// binDuration is a Duration's milliseconds, then within its refinement; a bigint for a @ts(bigint) fn's (CODEGEN.md §4.1).
func binDuration(g *gen, t ir.TypeRef, s binSite) binCode {
	code := g.binScalar(t, binScalarReads[types.Duration], binAt, s)
	if s.dur {
		code.expr = fmt.Sprintf(callFormat, bigintFn, code.expr)
	}
	return code
}

// binEnum is a member's ordinal: the member of the enum's Members (BINARY.md §4.2).
func binEnum(g *gen, t ir.TypeRef, _ binSite) binCode {
	e, ok := t.Named.(*ir.Enum)
	if !ok {
		g.failf(ErrMalformed, malformedDecl, g.at)
		return binCode{expr: tsUndefined}
	}
	return binCode{expr: fmt.Sprintf(binMemberFormat, g.membersConst(e), len(e.Members), quote(binTypeName(t)))}
}

// binClassValue is a record's or variant's value, read by this file's reader of its class (CODEGEN.md §2.8).
func binClassValue(g *gen, t ir.TypeRef, _ binSite) binCode {
	g.need(t.Named)
	return binCode{expr: fmt.Sprintf(binReadFormat, g.readerName(t.Named))}
}

// binCase is a case type's value: the case's fields, no ordinal (BINARY.md §4.6); a case without them is its kind alone.
func binCase(g *gen, t ir.TypeRef, _ binSite) binCode {
	v, ok := t.Named.(*ir.Variant)
	if !ok || t.Case == nil {
		g.failf(ErrMalformed, malformedDecl, g.at)
		return binCode{expr: tsUndefined}
	}
	if !hasInterface(t.Case) {
		return binCode{expr: fmt.Sprintf(binFrozenFormat, fmt.Sprintf(bareLitFormat, quote(t.Case.Wire)))}
	}
	g.need(v)
	return binCode{expr: fmt.Sprintf(binReadFormat, g.caseReaderName(v, t.Case))}
}

// binOptional is an optional value outside a bit set: a presence byte, then the value (BINARY.md §4.3); it adds no level.
func binOptional(g *gen, t ir.TypeRef, s binSite) binCode {
	return binCode{expr: fmt.Sprintf(binOptFormat, g.binValue(g.elem(t), s).lambda())}
}

// binUnion is a literal union: its selector, then its base, refused when its wire is one of the literals (BINARY.md §4.10); its type is the union's.
func binUnion(g *gen, t ir.TypeRef, s binSite) binCode {
	base := g.elem(t)
	lits := make([]string, len(t.Literals))
	for i, l := range t.Literals {
		lits[i] = quote(l)
	}
	read := fmt.Sprintf(binUnionFormat, joinArgs(lits), quote(binTypeName(t)), binWired(base), g.binValue(base, s).lambda())
	return binCode{expr: read + asKw + g.tsType(t, s.big)}
}

// binWired reports a union base whose JSON wire is a string, which a literal may equal (TYPES.md §13.2): a String, an enum without @json(codes), a ref whose leaf key is one of these.
func binWired(t ir.TypeRef) bool {
	if t.Kind == types.Ref {
		leaf := ir.RefLeaf(t)
		if leaf.Coded != nil {
			return true
		}
		if leaf.Key == nil {
			return false
		}
		t = *leaf.Key
	}
	e, isEnum := t.Named.(*ir.Enum)
	return t.Kind == types.String || isEnum && !e.JSONCodes
}

// binDependent is a dependent value: its tag, then the arm's value, read by this file's reader of its type with the site of the value and, when its arms hold values its record judges, the number they start at; its tag is compared, at its record's end, with a discriminant in that record (BINARY.md §4.11, §6.3).
func binDependent(g *gen, t ir.TypeRef, s binSite) binCode {
	d, ok := t.Named.(*ir.Dependent)
	if !ok {
		g.failf(ErrMalformed, malformedDecl, g.at)
		return binCode{expr: tsUndefined}
	}
	g.need(d)
	size := binNestSize(d)
	var id, base string
	switch k, judged := s.class.depCheck(t, s); {
	case s.nest != nil:
		id, base = s.nest.id(size)
	case judged:
		id, base = strconv.Itoa(k), strconv.Itoa(k+1)
	}
	args := []string{binCursorArg, s.expr()}
	if size > 0 {
		args = append(args, base)
	}
	if id == "" {
		return binCode{expr: fmt.Sprintf(callFormat, g.readerName(d), joinArgs(args))}
	}
	return binCode{expr: fmt.Sprintf(binDepReaderFormat, id, g.readerName(d), joinArgs(args[1:]))}
}

// binRefine is the statement refusing v, at at, outside t's range or length refinement (variant, site s) (CODEGEN.md §5.15).
func (g *gen) binRefine(t ir.TypeRef, v, at, variant string, s binSite) []string {
	cond := g.binRefineCond(t, v, variant, s.big && t.Kind == types.Int)
	if cond == "" {
		return nil
	}
	return []string{g.binFail(cond, at, variant, s, quote(ir.RangeText(&t)))}
}

// binRefineCond is the condition that v is outside t's refinement, each side the stored type does not imply, "" for none: a value's bounds of t's kind (bigints when big), a length's or count's integers.
func (g *gen) binRefineCond(t ir.TypeRef, v, variant string, big bool) string {
	r := t.Range
	if r == nil {
		return ""
	}
	limit := func(l types.Limit) string {
		if variant != binValueVariant {
			return intText(l.I)
		}
		return g.limitText(t, l, big)
	}
	var conds []string
	if !ir.Implied(&t, false) {
		conds = append(conds, v+binLess+limit(r.Lo))
	}
	if !ir.Implied(&t, true) {
		op := binMore
		if !r.HiIncluded {
			op = binMoreEq
		}
		conds = append(conds, v+op+limit(r.Hi))
	}
	return strings.Join(conds, orSep)
}

// binCounted is a collection: its count, a local, its first byte in another when its refinement is checked (one that admits every count writes neither), the elements elems reads, then the count within its refinement (elementCount at the count's first byte, BINARY.md §6.3).
func (g *gen) binCounted(t ir.TypeRef, s binSite, bits bool, elems func(n string) string) binCode {
	n, v := g.local(), g.local()
	stmts := []string{fmt.Sprintf(localFormat, n, fmt.Sprintf(binCountFormat, bits))}
	at := binAt
	if g.binRefineCond(t, n, binElementCount, false) != "" {
		at = g.local()
		stmts = append(stmts, fmt.Sprintf(localFormat, at, binAt))
	}
	stmts = append(stmts, fmt.Sprintf(localFormat, v, elems(n)))
	return binCode{stmts: append(stmts, g.binRefine(t, n, at, binElementCount, s)...), expr: v}
}

// binList is a list or keyed list inside a value: its count, times 8 for Bool or optional elements, its elements one level down (a keyed list's keys none repeated), then its count refinement (BINARY.md §4.7, §6.3).
func binList(g *gen, t ir.TypeRef, s binSite) binCode {
	elem := g.elem(t)
	bits := elem.Kind == types.Bool || elem.Kind == types.Optional
	return g.binCounted(t, s, bits, func(n string) string {
		return g.binElems(t, elem, n, s.down(binwire.LevelElem))
	})
}

// binElems are n elements of type elem: a bit set of Bools, a presence bit set then each present value, or each value; a keyed list's by key, none repeated. An element of no byte (ir.ZeroSize) is read at its list's level, which depth never refuses (BINARY.md §6.3, §7), as binwire's decoder reads it.
func (g *gen) binElems(t, elem ir.TypeRef, n string, s binSite) string {
	switch elem.Kind {
	case types.Bool:
		id := binNoneID(elem, s)
		if id == "" {
			id = binNoNone
		}
		return fmt.Sprintf(binElemReads[types.Bool], n, id)
	case types.Optional:
		inner := g.elem(elem)
		return fmt.Sprintf(binElemReads[types.Optional], n, g.binRead(g.binValue(inner, s)), binZeroArg(inner))
	default:
	}
	read := g.binRead(g.binValue(elem, s))
	rec, ok := elem.Named.(*ir.Record)
	if t.KeyedBy == nil || !ok {
		return fmt.Sprintf(binEachFormat, n, read, binZeroArg(elem))
	}
	return fmt.Sprintf(binKeyedFormat, n, read, fieldProp(g.keyField(t, rec)))
}

// binZeroArg is the argument telling an element reader that its elements, of type t, are of no byte (ir.ZeroSize), "" for any other.
func binZeroArg(t ir.TypeRef) string {
	if ir.ZeroSize(&t) {
		return binZeroFlag
	}
	return ""
}

// binMapValue is a map or dependent map: its count, its keys (none repeated), its values as list elements, then its count refinement (BINARY.md §4.8).
func binMapValue(g *gen, t ir.TypeRef, s binSite) binCode {
	if t.Key == nil {
		g.failf(ErrMalformed, malformedNoKey, g.at)
		return binCode{expr: tsUndefined}
	}
	key := g.binValue(*t.Key, s.down(binwire.LevelKey)).lambda()
	return g.binCounted(t, s, false, func(n string) string {
		vals := g.binElems(ir.TypeRef{}, g.elem(t), binN, s.down(binwire.LevelValue))
		return fmt.Sprintf(binMapFormat, n, key, vals)
	})
}

// binNestedTable is a table inside a value: its count, retired bits, keys and rows, each a CanonRow with its key as its id (BINARY.md §4.7, CODEGEN.md §4.2).
func binNestedTable(g *gen, t ir.TypeRef, _ binSite) binCode {
	rec, ok := g.elem(t).Named.(*ir.Record)
	if !ok {
		g.failf(ErrMalformed, malformedDecl, g.at)
		return binCode{expr: tsUndefined}
	}
	row := g.binRowRead(rec, rowIDLocal+asKw+g.idTypeOf(rec), binRetiredParam, g.idTypeOf(rec))
	return g.binCounted(ir.TypeRef{}, binSite{}, false, func(n string) string { return fmt.Sprintf(binNestedFormat, n, row) })
}

// binRowRead is the expression of a row of record rec with this id and retired flag, a CanonRow<rec, idType>: this package's row record's reader takes them, the row literal holding them first; another package's record is read alone, they then lead a copy (CODEGEN.md §5.9).
func (g *gen) binRowRead(rec *ir.Record, id, retired, idType string) string {
	g.need(rec)
	row := g.rowType(rec, idType)
	if g.copiedRow(rec) {
		return fmt.Sprintf(binForeignRowFormat, id, retired, g.readerName(rec), row)
	}
	return fmt.Sprintf(binOwnRowFormat, g.readerName(rec), id, retired, row)
}

// copiedRow reports a row of rec built as a copy of the record its reader returns, its id and retired first (binForeignRowFormat): another package's record, or one of this package without its own row reader.
func (g *gen) copiedRow(rec *ir.Record) bool { return rec.Pkg != g.p.Name || !g.entries[rec] }
