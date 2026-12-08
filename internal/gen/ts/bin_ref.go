package tsgen

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binRef is a ref (BINARY.md §4.9, §6.3): its key at its chain's leaf, a coded table's code taken through its id; then a ref into the file's own value names a key of its head (noEntry), and a ref held as another package's closed id is one of its ids (unknownValue). Any other ref is a key, unchecked.
func binRef(g *gen, t ir.TypeRef, s binSite) binCode {
	leaf := ir.RefLeaf(t)
	if leaf.Coded != nil {
		code, _ := g.binCodedRef(leaf, s)
		return code
	}
	if leaf.Key == nil || t.Ref == nil {
		g.failf(ErrMalformed, malformedNoKey, g.at)
		return binCode{expr: tsUndefined}
	}
	key := *leaf.Key
	key.Range = nil
	s.big = t.Ref.BigInt
	code := g.binValue(key, s)
	v := g.local()
	read := code.expr
	if typ := g.tsType(t, s.big); typ != g.tsType(key, s.big) {
		read += asKw + typ
	}
	stmts := append(code.stmts, fmt.Sprintf(localFormat, v, read))
	stmts = append(stmts, g.binSelfRef(t, key, v, s)...)
	if g.knownIDs(t.Ref) && len(t.Ref.Path) == 0 {
		cond := notOp + fmt.Sprintf(binOwnFormat, g.foreignIDIndex(t.Ref), v)
		stmts = append(stmts, g.binFail(cond, binAt, binUnknownValue, s, v))
	}
	return binCode{stmts: stmts, expr: v}
}

// binSelfRef is noEntry for a ref into a value this file can hold, checked when the head read is that value's: its key, of type key, among the head's keys (BINARY.md §6.3).
func (g *gen) binSelfRef(t, key ir.TypeRef, v string, s binSite) []string {
	r := t.Ref
	if r.Pkg != g.p.Name || !slices.ContainsFunc(g.emitted, func(x *ir.Value) bool { return x.Name == r.Value }) {
		return nil
	}
	find := fmt.Sprintf(binFindKeyFormat, v)
	switch key.Kind {
	case types.Int:
		find = fmt.Sprintf(binFindIntFormat, v)
	case types.Enum:
		e, _ := key.Named.(*ir.Enum)
		if e == nil {
			return nil
		}
		find = fmt.Sprintf(binFindOrdFormat, g.membersConst(e), v)
	default:
	}
	cond := fmt.Sprintf(binSelfFormat, quote(r.Value), find)
	return []string{g.binFail(cond, binAt, binNoEntry, s, g.binKeyWire(key, v))}
}

// binKeyWire is a key's JSON wire text in a refusal (BINARY.md §6.5, WIRE.md §5.9): a String, an enum member's wire or, under @json(codes), its code, an integer's decimal.
func (g *gen) binKeyWire(key ir.TypeRef, v string) string {
	if key.Kind == types.String {
		return v
	}
	if e, ok := key.Named.(*ir.Enum); ok && e.JSONCodes {
		return fmt.Sprintf(callFormat, stringFn, fmt.Sprintf(indexOfFormat, g.codesConst(e), v))
	}
	if key.Kind == types.Enum {
		return v
	}
	return fmt.Sprintf(callFormat, stringFn, v)
}

// binCodedRef is a ref into a coded table: its code within the code type (intRange; tsUnsafe at a number position), then the id holding it (unknownValue naming the code), through `<id>FromCode` (CODEGEN.md §5.3); and the local holding the code.
func (g *gen) binCodedRef(leaf ir.TypeRef, s binSite) (binCode, string) {
	set := leaf.Coded
	id := g.tableID(leaf)
	if id == "" || leaf.Ref == nil || leaf.Ref.Elem == nil {
		g.failf(errUnsupported, unsupportedCodedRef, g.at)
		return binCode{expr: tsUndefined}, tsUndefined
	}
	rec, _ := leaf.Ref.Elem.(*ir.Record)
	s.big = codeFieldBig(rec)
	code := binInteger(g, ir.TypeRef{Kind: types.Int, Bits: set.Bits, Signed: set.Signed}, s)
	fromCode := ir.TSFromCodeName(idName(leaf.Ref.Elem))
	if leaf.Ref.Pkg != g.p.Name {
		fromCode = g.importValue(leaf.Ref.Pkg, fromCode)
	}
	n, v := g.local(), g.local()
	stmts := append(code.stmts, fmt.Sprintf(localFormat, n, code.expr), fmt.Sprintf(localFormat, v, fmt.Sprintf(callFormat, fromCode, n)))
	stmts = append(stmts, g.binFail(v+binIsNull, binAt, binUnknownValue, s, fmt.Sprintf(callFormat, stringFn, n)))
	return binCode{stmts: stmts, expr: v}, n
}

// codeFieldBig reports a coded table's record whose code field, its @stable integer field, is @ts(bigint) (CODEGEN.md §5.3).
func codeFieldBig(rec *ir.Record) bool {
	if rec == nil {
		return false
	}
	i := slices.IndexFunc(rec.Fields, isCodeField)
	return i >= 0 && rec.Fields[i].BigInt
}

// isCodeField reports a coded table's code field: written, @stable and an integer.
func isCodeField(f *ir.Field) bool { return f.Input == nil && f.Stable && f.Type.Kind == types.Int }
