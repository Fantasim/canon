package tsgen

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binRef is a ref (BINARY.md §4.9, §6.3): its key at its chain's leaf, a coded table's code taken through its id; then, coded or not, a key whose chain ends at another package's closed id the reader holds is one of its ids (unknownValue), and only then a ref into the file's own value names a key of its head (noEntry): the order a coded ref has (DECISIONS 689). Any other ref is a key, unchecked.
func binRef(g *gen, t ir.TypeRef, s binSite) binCode {
	leaf := ir.RefLeaf(t)
	if leaf.Coded != nil {
		code, n := g.binCodedRef(leaf, s)
		if g.selfRef(t.Ref) {
			code.stmts = append(code.stmts, g.binInFile(t, fmt.Sprintf(binFindIntFormat, n), code.expr, s))
		}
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
	if g.knownIDs(leaf.Ref) && len(leaf.Ref.Path) == 0 {
		cond := notOp + fmt.Sprintf(binOwnFormat, g.foreignIDIndex(leaf.Ref), v)
		stmts = append(stmts, g.binFail(cond, binAt, binUnknownValue, s, v))
	}
	if g.selfRef(t.Ref) {
		stmts = append(stmts, g.binInFile(t, g.binFindOf(key, v), g.binKeyWire(key, v), s))
	}
	return binCode{stmts: stmts, expr: v}
}

// selfRef reports a ref into a table or keyed list this module opens, the one value whose file has the key column its keys are looked up in (BINARY.md §6.3): one of this package it emits, named directly; a ref through a let path is a key only (CODEGEN.md §5.8), and the record value its path starts from has no key column.
func (g *gen) selfRef(r *ir.RefTarget) bool {
	return r != nil && len(r.Path) == 0 && r.Pkg == g.p.Name &&
		slices.ContainsFunc(g.emitted, func(v *ir.Value) bool { return v.Name == r.Value && ir.IsContainer(v) })
}

// binInFile is noEntry for a ref t selfRef reports, checked when the head read is its value's: find is the key's row among the head's keys, wire the key's wire text (BINARY.md §6.3, §6.5).
func (g *gen) binInFile(t ir.TypeRef, find, wire string, s binSite) string {
	return g.binFail(fmt.Sprintf(binSelfFormat, quote(t.Ref.Value), find), binAt, binNoEntry, s, wire)
}

// binFindOf is the row, in the head's key column, of the key of type key held in v: an integer's by value, an enum's by its ordinal, a String's by its bytes (BINARY.md §5.5); a coded ref's is its code's.
func (g *gen) binFindOf(key ir.TypeRef, v string) string {
	switch e, isEnum := key.Named.(*ir.Enum); {
	case key.Kind == types.Int:
		return fmt.Sprintf(binFindIntFormat, v)
	case isEnum:
		return fmt.Sprintf(binFindOrdFormat, g.membersConst(e), v)
	default:
		return fmt.Sprintf(binFindKeyFormat, v)
	}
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
