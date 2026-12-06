package tsgen

import (
	"fmt"
	"strconv"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// decCtx is what a field adds to how its value is read: its unit, its encoding, @ts(bigint), a @ts(bigint) fn's Durations held as bigints (dur), and a dependent type's discriminant (WIRE.md §4, CODEGEN.md §4.1, §5.6).
type decCtx struct {
	unit types.Unit
	enc  types.Enc
	big  bool
	dur  bool
	disc string
}

// dec is the expression decoding raw, found at path, as a value of type t, then held to t's range or length refinement (WIRE.md §5, CODEGEN.md §5.15); a Duration of a @ts(bigint) fn's result is then a bigint, exact since every Duration is a safe integer of milliseconds (TYPES.md §7.2).
func (g *gen) dec(t ir.TypeRef, raw, path string, c decCtx) string {
	c.big = bigAt(t, c.big)
	read := g.checked(t, g.decKind(t, raw, path, c), path, c.big)
	if c.dur && t.Kind == types.Duration {
		return fmt.Sprintf(callFormat, bigintFn, read)
	}
	return read
}

// decKind is the expression decoding raw as a value of t's kind, the refinement aside.
func (g *gen) decKind(t ir.TypeRef, raw, path string, c decCtx) string {
	switch t.Kind {
	case types.Bool:
		if c.enc == types.EncInt {
			return g.call(decBitName, raw, path)
		}
		return g.call(decBoolName, raw, path)
	case types.Int:
		return g.decInt(t, raw, path, c)
	case types.Float:
		return g.decFloat(t, raw, path)
	case types.String:
		return g.call(decStringName, raw, path)
	case types.LitUnion:
		return g.decUnion(t, g.call(decStringName, raw, path), path)
	case types.Duration:
		return g.decDuration(raw, path, c.unit)
	case types.Enum:
		return g.decEnum(t, raw, path)
	default:
		return g.decComposite(t, raw, path, c)
	}
}

// decDuration is a Duration read in unit: any number that is a whole number of milliseconds in a types-mode decoder, an integer count of the unit in a data file (WIRE.md §5.1), refused as the data loaders refuse it, with the width of an integer (CODEGEN.md §5.13).
func (g *gen) decDuration(raw, path string, unit types.Unit) string {
	ms := unit.Millis()
	if g.isTypes() {
		return g.call(decDurationName, raw, path, intText(ms))
	}
	limit := types.DurationLimit / ms
	count := g.call(decIntName, raw, path, intText(-limit), intText(limit))
	if ms == 1 {
		return count
	}
	return fmt.Sprintf(durationScaleFormat, count, intText(ms))
}

// decFloat is a Float read; a data file refuses a number past the range as the data loaders do, `expected a number` (CODEGEN.md §5.13).
func (g *gen) decFloat(t ir.TypeRef, raw, path string) string {
	helper, args := decFloatName, []string{raw, path}
	if t.Bits == float32Bits {
		helper = decF32Name
	}
	if !g.isTypes() {
		args = append(args, quote(expectedNumber))
	}
	return g.call(helper, args...)
}

// call is a call of a decoder helper.
func (g *gen) call(helper string, args ...string) string {
	return fmt.Sprintf(callFormat, g.helper(helper), joinArgs(args))
}

// decInt is an integer checked against its type's range: a number, or a bigint for a @ts(bigint) field.
func (g *gen) decInt(t ir.TypeRef, raw, path string, c decCtx) string {
	lo, hi, _ := types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}.Limits()
	if c.big {
		return g.call(decBigName, raw, path, bigText(lo), bigText(hi))
	}
	return g.call(decIntName, raw, path, intText(lo), intText(hi))
}

// decEnum is an enum member by its wire, or by its code with @json(codes) (WIRE.md §5.3).
func (g *gen) decEnum(t ir.TypeRef, raw, path string) string {
	e, ok := t.Named.(*ir.Enum)
	if !ok {
		g.failf(ErrMalformed, malformedDecl, g.at)
		return tsUndefined
	}
	if e.JSONCodes {
		return g.decCodeOf(e, raw, path)
	}
	if g.open(e) {
		return g.call(decStringName, raw, path) + asKw + g.named(e)
	}
	return g.call(decEnumName, raw, path, g.membersConst(e))
}

// decUnion is the string s read as a literal union `A | "lit"`: one of the literals or, when A is an enum, one of its members' wires, closed even when the enum is opened (DECISIONS 339, 362); any other string for `String | "lit"` (WIRE.md §5.9, CODEGEN.md §5.13).
func (g *gen) decUnion(t ir.TypeRef, s, path string) string {
	e, ok := g.elem(t).Named.(*ir.Enum)
	if !ok {
		return s + asKw + g.tsType(t, false)
	}
	allowed := []string{spreadMark + g.membersConst(e)}
	for _, lit := range t.Literals {
		allowed = append(allowed, quote(lit))
	}
	return g.call(decEnumName, s, path, g.unionConst(g.tsType(t, false), lbracket+joinArgs(allowed)+rbracket))
}

// decCodeOf is the member of e with the integer raw as its code: raw is read as an integer of the code type first, then looked up (WIRE.md §5.3, CODEGEN.md §5.13).
func (g *gen) decCodeOf(e *ir.Enum, raw, path string) string {
	lo, hi, _ := types.Basic{K: types.Int, Bits: e.Codes.Bits, Signed: e.Codes.Signed}.Limits()
	read := g.call(decIntName, raw, path, intText(lo), intText(hi))
	return g.call(decCodeName, read, path, g.membersConst(e), g.codesConst(e))
}

// unionConst is the module-level constant holding a literal union's allowed strings, one per distinct union and written once; its `$` name meets no Canon name.
func (g *gen) unionConst(typ, allowed string) string {
	key := typ + keyValueSep + allowed
	if name, ok := g.unionNames[key]; ok {
		return name
	}
	name := unionConstPrefix + strconv.Itoa(len(g.unionNames)+1)
	g.unionNames[key] = name
	g.unionConsts = append(g.unionConsts, fmt.Sprintf(arrayConstFormat, name, typ, allowed))
	return name
}

// membersConst is the Members table of an enum, imported when another package's.
func (g *gen) membersConst(e *ir.Enum) string {
	return g.enumConst(e, membersSuffix)
}

// codesConst is the Codes table of a `@codes` enum.
func (g *gen) codesConst(e *ir.Enum) string {
	return g.enumConst(e, codesSuffix)
}

func (g *gen) enumConst(e *ir.Enum, suffix string) string {
	name := typeName(e) + suffix
	if e.Pkg != g.p.Name {
		return g.importValue(e.Pkg, name)
	}
	return name
}

// decComposite is a record, variant, list, map or ref.
func (g *gen) decComposite(t ir.TypeRef, raw, path string, c decCtx) string {
	switch t.Kind {
	case types.Record, types.Variant:
		return g.decClass(t.Named, raw, path)
	case types.TypeApp:
		return g.decDependent(t, raw, path, c)
	case types.List:
		return g.decList(t, raw, path, c)
	case types.Table:
		return g.decNested(t, raw, path)
	case types.Map:
		return g.decMap(t, raw, path, c)
	case types.Ref:
		return g.decKey(t, raw, path, c)
	case types.Optional:
		return fmt.Sprintf(nullOrFormat, raw, g.dec(g.elem(t), raw, path, c))
	default:
		g.failf(errUnsupported, unsupportedKind, kindText(t.Kind), g.at)
		return tsUndefined
	}
}

// decClass reads a record or variant through this file's reader of it, another package's included: a package never calls another's public decoders (CODEGEN.md §2.8, §5.13; DECISIONS 323).
func (g *gen) decClass(named ir.Type, raw, path string) string {
	g.need(named)
	return fmt.Sprintf(callFormat, g.readerName(named), joinArgs([]string{raw, path}))
}

// readerName is this file's private reader of a record, variant or dependent type: read<T> for this package's, the plan's read_<alias>_<T> for another package's (ir.TSReaderName; CODEGEN.md §2.8; log-2026-10-06 "TS reader names").
func (g *gen) readerName(t ir.Type) string {
	if ir.PkgOf(t) != g.p.Name {
		return ir.TSReaderName(t)
	}
	return readPrefix + typeName(t)
}

// caseReaderName is the reader of a case with fields: read<V><Case> for this package's variant, the plan's ir.TSCaseReaderName for another package's.
func (g *gen) caseReaderName(v *ir.Variant, c *ir.Case) string {
	if v.Pkg != g.p.Name {
		return ir.TSCaseReaderName(v, c)
	}
	return readPrefix + caseName(v, c)
}

// decDependent is a dependent value, read in the branch its discriminant selects by this file's reader of its type, another package's included (CODEGEN.md §2.8, §5.6).
func (g *gen) decDependent(t ir.TypeRef, raw, path string, c decCtx) string {
	d, ok := t.Named.(*ir.Dependent)
	switch {
	case !ok:
		g.failf(ErrMalformed, malformedDecl, g.at)
		return tsUndefined
	case c.disc == "":
		g.failf(errUnsupported, unsupportedNoDisc, g.at)
		return tsUndefined
	}
	g.need(d)
	return fmt.Sprintf(callFormat, g.readerName(d), joinArgs([]string{raw, path, c.disc}))
}

// decList is an array decoded element by element; @json(bits) reads a list of enum members from one integer.
func (g *gen) decList(t ir.TypeRef, raw, path string, c decCtx) string {
	et := g.elem(t)
	if c.enc == types.EncBits && et.Kind == types.Enum {
		e, _ := et.Named.(*ir.Enum)
		if e == nil {
			g.failf(ErrMalformed, malformedDecl, g.at)
			return tsUndefined
		}
		return g.call(decBitsName, raw, path, g.membersConst(e), g.codesConst(e))
	}
	inner := decCtx{unit: c.unit, big: c.big, dur: c.dur, disc: c.disc}
	list := g.call(decListName, raw, path, fmt.Sprintf(lambdaFormat, g.dec(et, lambdaRaw, lambdaPath, inner)))
	if t.KeyedBy == nil {
		return list
	}
	return g.keyedUnique(t, list, path)
}

// decNested is a nested table: an object keyed by id, each row a CanonRow: a record of this package read with its key as its id, one of another package this file's reader's record with the key and `$retired` added (WIRE.md §5.7, CODEGEN.md §4.2, §5.9).
func (g *gen) decNested(t ir.TypeRef, raw, path string) string {
	rec, ok := g.elem(t).Named.(*ir.Record)
	if !ok {
		g.failf(ErrMalformed, malformedDecl, g.at)
		return tsUndefined
	}
	if rec.Pkg != g.p.Name {
		return g.call(decTableName, raw, path, fmt.Sprintf(tableLambdaFormat, g.foreignRowRead(rec, rowIDLocal, "", "")))
	}
	g.need(rec)
	call := fmt.Sprintf(callFormat, g.readerName(rec), joinArgs([]string{lambdaRaw, lambdaPath, rowIDLocal}))
	row := fmt.Sprintf(ownRowFormat, call, g.rowType(rec, g.idTypeOf(rec)))
	return g.call(decTableName, raw, path, fmt.Sprintf(tableLambdaFormat, row))
}

// decMap is an object read into a CanonMap: its keys decoded by the key type (WIRE.md §5.8).
func (g *gen) decMap(t ir.TypeRef, raw, path string, c decCtx) string {
	if t.Key == nil {
		g.failf(ErrMalformed, malformedNoKey, g.at)
		return tsUndefined
	}
	inner := decCtx{unit: c.unit, big: c.big, dur: c.dur}
	key := fmt.Sprintf(keyLambdaFormat, g.decMapKey(*t.Key, lambdaKey, lambdaPath, c.big))
	return g.call(decMapName, raw, path, key, fmt.Sprintf(lambdaFormat, g.dec(g.elem(t), lambdaRaw, lambdaPath, inner)))
}

// decMapKey is a map key's text read as a key of type t, then held to t's range or length refinement; big reads an integer key as a bigint (@ts(bigint), or a ref into a bigint key field).
func (g *gen) decMapKey(t ir.TypeRef, key, path string, big bool) string {
	big = bigAt(t, big)
	return g.checked(t, g.readMapKey(t, key, path, big), path, big)
}

// readMapKey is a map key's text read as a key of t's kind, the refinement aside.
func (g *gen) readMapKey(t ir.TypeRef, key, path string, big bool) string {
	switch t.Kind {
	case types.String:
		return key
	case types.LitUnion:
		return g.decUnion(t, key, path)
	case types.Int:
		if big {
			lo, hi, _ := types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}.Limits()
			return g.call(decBigKeyName, key, path, bigText(lo), bigText(hi))
		}
		return g.intKey(t, key, path)
	case types.Enum:
		e, _ := t.Named.(*ir.Enum)
		if e != nil && e.JSONCodes {
			return g.decCodeOf(e, g.call(decIntKeyName, key, path), path)
		}
		return g.decEnum(t, key, path)
	case types.Ref:
		return g.decRefKey(t, key, path, big)
	default:
		g.failf(errUnsupported, unsupportedKind, kindText(t.Kind), g.at)
		return tsUndefined
	}
}

// intKey is an integer map key read as a number: the key's text, then its width when the integer type is narrower than the safe integers (WIRE.md §5.8).
func (g *gen) intKey(t ir.TypeRef, key, path string) string {
	read := g.call(decIntKeyName, key, path)
	lo, hi, _ := types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}.Limits()
	if lo <= -maxSafeInt && hi >= maxSafeInt {
		return read
	}
	return g.call(decIntName, read, path, intText(lo), intText(hi))
}

// decRefKey is a map key that is a ref: a table's id string, or the key text read as the key type, an integer as bigAt decided for the ref.
func (g *gen) decRefKey(t ir.TypeRef, key, path string, big bool) string {
	if t.Key == nil {
		g.failf(ErrMalformed, malformedNoKey, g.at)
		return tsUndefined
	}
	if index := g.entryIndex(t.Ref); index != "" {
		return g.call(decEntryName, key, path, index)
	}
	if id := g.tableID(t); id != "" {
		return g.idKey(t, key, key, path, id)
	}
	return g.decMapKey(*t.Key, key, path, big)
}

// bigAt is the one decision whether the integers at position t of a field are bigint, big being the field's @ts(bigint); the type, the literal and every decoder, map keys included, take it (CODEGEN.md §4.1, DECISIONS 279(a)). A ref takes its target key's form only: bigint when its key field is @ts(bigint), read at its chain's leaf (DECISIONS 278, 456); every other position takes the field's flag.
func bigAt(t ir.TypeRef, big bool) bool {
	if t.Kind == types.Ref {
		leaf := ir.RefLeaf(t)
		return leaf.Ref != nil && leaf.Ref.BigInt
	}
	return big
}

// decKey is a ref's key: its table's id string, or a key of the key type the IR gives (CODEGEN.md §5.8).
func (g *gen) decKey(t ir.TypeRef, raw, path string, c decCtx) string {
	if t.Key == nil {
		g.failf(ErrMalformed, malformedNoKey, g.at)
		return tsUndefined
	}
	if index := g.entryIndex(t.Ref); index != "" {
		return g.call(decEntryName, raw, path, index)
	}
	if id := g.tableID(t); id != "" {
		return g.idKey(t, raw, g.call(decStringName, raw, path), path, id)
	}
	return g.dec(*t.Key, raw, path, c)
}

// idKey is raw, a ref t's key, held as the table's id type id: checked against a closed coded id's members (`unknown value <key>`, CODEGEN.md §5.3, §5.13; DECISIONS 619), else its string s taken as it is, as any table id and an opened id's key are.
func (g *gen) idKey(t ir.TypeRef, raw, s, path, id string) string {
	if g.closedCoded(t) {
		return g.call(decEnumName, raw, path, g.codedMembers(t))
	}
	return s + asKw + id
}

// need marks a class as read by a decoder; another package's is kept in the order it was needed.
func (g *gen) need(t ir.Type) {
	if !g.decoded[t] && ir.PkgOf(t) != g.p.Name {
		g.needed = append(g.needed, t)
	}
	g.decoded[t] = true
}

// entryIndex is the private index of the id type of a table another package's baked or embedded ts emit holds, which a ref into it is checked against (`no entry <key>`, CODEGEN.md §2.8 Refs); "" when the generator does not know the ids: a table of this package (read in data or types mode, its ids are the file's), or of a data or types owner.
func (g *gen) entryIndex(r *ir.RefTarget) string {
	if !g.knownIDs(r) {
		return ""
	}
	return g.foreignIDIndex(r)
}

// knownIDs reports a ref into a table another package's baked or embedded ts emit holds: its ids are that emit's id union, known when this file is generated.
func (g *gen) knownIDs(r *ir.RefTarget) bool {
	if !ir.IsTableRef(r) || r.Elem == nil || r.Pkg == g.p.Name {
		return false
	}
	o := g.tsEmit(r.Pkg)
	return o != nil && (o.Mode == ir.ModeBaked || o.Mode == ir.ModeEmbedded)
}
