package tsgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// fieldRead reads one field where its wire form puts it (WIRE.md §5.5, §5.6, §5.14) into a numbered local, and adds it to the returned object.
func (g *gen) fieldRead(rd *reading, f *ir.Field) {
	local := g.local()
	raw := rawPrefix + strconv.Itoa(g.temps)
	typ := g.fieldType(f)
	var stmts []string
	switch {
	case f.Inline:
		stmts = []string{fmt.Sprintf(typedLocalFormat, local, typ, g.dec(f.Type, objVar, pathParam, decCtx{}))}
	case f.Pairs != nil:
		stmts = []string{fmt.Sprintf(typedLocalFormat, local, typ, g.pairsRead(f))}
	case len(f.WirePath) > 0:
		stmts = g.keyRead(rd, f, local, raw)
	default:
		g.failf(ErrMalformed, malformedNoWire, f.Name, g.at)
	}
	rd.stmts = append(rd.stmts, stmts...)
	rd.props = append(rd.props, property(fieldProp(f))+keyValueSep+local)
	rd.locals[f] = local
}

// keyRead is the statements reading a field's key: a required value, one with a default, or an optional one (WIRE.md §5.4).
func (g *gen) keyRead(rd *reading, f *ir.Field, local, r string) []string {
	hasDefault := f.Default != nil && !f.Computed
	need := readPlain
	if !f.Optional {
		need = readRequired
		if hasDefault {
			need = readDefaulted
		}
	}
	raw, path := g.rawOf(f, need), g.pathOf(f)
	ctx := decCtx{unit: f.Unit, enc: f.Enc, big: f.BigInt}
	if app := ir.HeldApp(f.Type); app != nil && f.Branches != nil {
		ctx.disc = g.branchDisc(rd, f, *app)
	} else if app != nil {
		ctx.disc = g.discExpr(rd, *app)
	}
	typ := g.fieldType(f)
	if need == readRequired {
		return []string{fmt.Sprintf(typedLocalFormat, local, typ, g.dec(f.Type, raw, path, ctx))}
	}
	read := g.dec(f.Type, r, path, ctx)
	stmts := []string{fmt.Sprintf(localFormat, r, raw)}
	absent := tsNull
	if hasDefault {
		absent = g.defaultLit(f, rd)
	}
	switch {
	case f.Optional && absent == tsNull:
		stmts = append(stmts, fmt.Sprintf(typedLocalFormat, local, typ, fmt.Sprintf(condFormat, g.noneTest(r, f, true), tsNull, read)))
	case f.Optional:
		stmts = append(stmts, fmt.Sprintf(typedLocalFormat, local, typ, fmt.Sprintf(defaultedFormat, r, absent, fmt.Sprintf(condFormat, g.noneTest(r, f, false), tsNull, read))))
	default:
		stmts = append(stmts, fmt.Sprintf(typedLocalFormat, local, typ, fmt.Sprintf(defaultedFormat, r, absent, read)))
	}
	return stmts
}

// defaultLit is a field's constant default as a literal.
func (g *gen) defaultLit(f *ir.Field, rd *reading) string {
	if _, none := f.Default.(*value.None); none {
		return tsNull
	}
	return g.fieldLit(f, f.Default, &owner{fields: rd.fields})
}

// rawOf is the key of an object a field reads, as n says: `decGet(o, "k")`, or `decAt(o, ["a", "k"], path)` down its @json(path:); a required or defaulted one carries its path, for the failures of its absent or null key.
func (g *gen) rawOf(f *ir.Field, n need) string {
	if len(f.WirePath) == 1 {
		if n == readPlain {
			return g.getKey(objVar, f.WirePath[0])
		}
		args := []string{objVar, quote(f.WirePath[0]), g.pathOf(f)}
		if n == readDefaulted {
			args = append(args, strconv.FormatBool(true))
		}
		return g.call(decGetName, args...)
	}
	keys := make([]string, len(f.WirePath))
	for i, k := range f.WirePath {
		keys[i] = quote(k)
	}
	args := []string{objVar, lbracket + joinArgs(keys) + rbracket, pathParam}
	if n != readPlain {
		args = append(args, strconv.FormatBool(n == readRequired))
	}
	return g.call(decAtName, args...)
}

// pathOf is the JSON pointer of a field's value, for messages.
func (g *gen) pathOf(f *ir.Field) string {
	return pathParam + plusSep + quote(dot+strings.Join(f.WirePath, dot))
}

// noneTest is the condition that raw is none: absent when the field has no default, null, or the field's none marker (WIRE.md §5.4).
func (g *gen) noneTest(raw string, f *ir.Field, withAbsent bool) string {
	parts := []string{}
	if withAbsent {
		parts = append(parts, raw+strictEq+tsUndefined)
	}
	parts = append(parts, raw+strictEq+tsNull)
	if f.NoneWire != nil {
		parts = append(parts, g.markerTest(raw, f.NoneWire))
	}
	return strings.Join(parts, orSep)
}

// markerTest is raw JSON-equal to the none marker: a number by exact value, whatever its token (decSame), a string, Bool or null by ===; a non-empty object or array is refused as check's E3316 does (WIRE.md §4.1, §5.4).
func (g *gen) markerTest(raw string, marker []byte) string {
	var v any
	if err := json.Unmarshal(marker, &v); err != nil {
		g.failf(ErrMalformed, malformedMarker, marker, g.at)
		return strconv.FormatBool(false)
	}
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			return g.call(decEmptyObjectName, raw)
		}
	case []any:
		if len(x) == 0 {
			return g.call(decEmptyArrayName, raw)
		}
	case float64:
		return g.call(decSameName, raw, quote(string(bytes.TrimSpace(marker))))
	default:
		return raw + strictEq + string(bytes.TrimSpace(marker))
	}
	g.failf(ErrMalformed, malformedNoneMark, marker, g.at)
	return strconv.FormatBool(false)
}

// pairsRead is `decPairs($o, $path, [k0, ...], [v0, ...], ($a, $b, $pa, $pb) => ({...}))`: the slots of a @json(pairs:) field (WIRE.md §5.14).
func (g *gen) pairsRead(f *ir.Field) string {
	rec, ok := g.elem(f.Type).Named.(*ir.Record)
	if !ok || len(rec.Fields) != pairFields || f.Pairs == nil || f.Pairs.Slots <= 0 {
		g.failf(ErrMalformed, malformedPairs, g.at)
		return tsUndefined
	}
	keys := [pairFields]string{}
	for k, tmpl := range f.Pairs.Keys {
		keys[k] = lbracket + joinArgs(g.slotKeys(tmpl, f.Pairs.Slots)) + rbracket
	}
	vals := [pairFields]string{pairRawA, pairRawB}
	paths := [pairFields]string{pairPathA, pairPathB}
	props := make([]string, pairFields)
	for k, ef := range rec.Fields {
		ctx := decCtx{unit: ef.Unit, enc: ef.Enc, big: ef.BigInt}
		props[k] = property(fieldProp(ef)) + keyValueSep + g.dec(ef.Type, vals[k], paths[k], ctx)
	}
	read := fmt.Sprintf(pairsLambdaFormat, joinArgs(props))
	list := g.call(decPairsName, objVar, pathParam, keys[0], keys[1], read)
	return g.checked(f.Type, list, pathParam+plusSep+quote(dot+f.Name), false)
}

// slotKeys are a pairs template's keys of slot 0 to n-1, quoted: `{i}` replaced by the slot in decimal.
func (g *gen) slotKeys(tmpl string, n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = quote(strings.ReplaceAll(tmpl, "{i}", fmt.Sprint(i)))
	}
	return keys
}

// discExpr is a dependent type's discriminant as the reader already holds it: the local of the first field read, then the properties down ir.DiscFields' path (CODEGEN.md §5.6).
func (g *gen) discExpr(rd *reading, app ir.TypeRef) string {
	path := ir.DiscFields(rd.fields, app)
	if len(path) == 0 || rd.locals[path[0]] == "" {
		g.failf(ErrMalformed, malformedNoDisc, g.at)
		return ""
	}
	parts := []string{rd.locals[path[0]]}
	for _, f := range path[1:] {
		parts = append(parts, fieldProp(f))
	}
	return strings.Join(parts, dot)
}

// fnRead reads the `$<fn>` key of a precomputed fn, or the nested object of a finite one (WIRE.md §5.11).
func (g *gen) fnRead(rd *reading, fn *ir.ExportFn) {
	local := g.local()
	key := dollarKey + fn.Name
	path := pathParam + plusSep + quote(dot+key)
	raw := g.call(decGetName, objVar, quote(key), path)
	if len(fn.Params) == 0 && fn.Result.Kind == types.Optional { // an optional result may be absent or null: none
		raw = fmt.Sprintf(orNullFormat, g.getKey(objVar, key))
	}
	var read string
	if len(fn.Params) == 0 {
		read = g.dec(fn.Result, raw, path, decCtx{big: fn.BigInt, dur: fn.BigInt})
	} else {
		read = g.finiteRead(fn, 0, raw, path)
	}
	rd.stmts = append(rd.stmts, fmt.Sprintf(typedLocalFormat, local, g.fnType(fn), read))
	rd.props = append(rd.props, property(fnProp(fn))+keyValueSep+local)
}

// finiteRead is a nested object, one level per parameter, keyed by the wires of its domain (WIRE.md §5.11).
func (g *gen) finiteRead(fn *ir.ExportFn, level int, raw, path string) string {
	p := fn.Params[level]
	keys, wire := g.domainKeys(fn, level)
	var inner string
	last := level+1 == len(fn.Params)
	if last {
		inner = g.dec(fn.Result, lambdaRaw, lambdaPath, decCtx{big: fn.BigInt, dur: fn.BigInt})
	} else {
		inner = g.finiteRead(fn, level+1, lambdaRaw, lambdaPath)
	}
	args := []string{raw, path, keys, wire, fmt.Sprintf(lambdaFormat, inner)}
	if last && fn.Result.Kind == types.Optional { // a null cell is none (WIRE.md §5.11)
		args = append(args, strconv.FormatBool(true))
	}
	targs := g.domainType(p.Type) + listSep + g.levelType(fn, level+1)
	return g.helper(decKeyedName) + fmt.Sprintf(typeArgsFormat, targs) + lparen + joinArgs(args) + rparen
}

// levelType is the type of what a level of a finite fn's object holds: the result wrapped by the parameters after level.
func (g *gen) levelType(fn *ir.ExportFn, level int) string {
	t := g.posType(fn.Result, fn.BigInt)
	for _, p := range slices.Backward(fn.Params[level:]) {
		t = fmt.Sprintf(readonlyRecordFormat, g.domainType(p.Type), t)
	}
	return t
}

// domainKeys is a finite parameter's keys as an array and the function from a key to its wire: `["false", "true"]`, an enum's Members, written by name or, with @json(codes), by code, or, for a ref into a baked or embedded owner's table, its ids in entry order as a literal array from ir.ExportFn.Domains (WIRE.md §5.8, §5.11; CODEGEN.md §5.10; log-2026-10-06 "U5 + 320 done" G1, "U5 re-verify").
func (g *gen) domainKeys(fn *ir.ExportFn, level int) (keys, wire string) {
	t := fn.Params[level].Type
	if t.Kind == types.Bool {
		return boolKeyList, identityWire
	}
	if e, ok := t.Named.(*ir.Enum); ok && t.Kind == types.Enum {
		if e.JSONCodes {
			return g.membersConst(e), fmt.Sprintf(codeWireFormat, g.codesConst(e))
		}
		return g.membersConst(e), identityWire
	}
	if t.Kind == types.Ref && g.knownIDs(t.Ref) && level < len(fn.Domains) {
		return g.refKeys(t, fn.Domains[level]), identityWire
	}
	g.failf(ErrMalformed, unsupportedFinite, g.at) // E8013 refParam, E8014, E8019 ForeignTableLookupParam refuse it first (DECISIONS 320)
	return tsUndefined, tsUndefined
}

// refKeys is a ref parameter's domain as a literal array of its keys, in entry order (ir.ExportFn.Domains, which stage E fills whether or not a receiver exists): `["low", "high"]`, `[]` for an empty table; decKeyed's type argument types it as the owner's id union (CODEGEN.md §5.10).
func (g *gen) refKeys(t ir.TypeRef, domain []value.Value) string {
	keys := make([]string, len(domain))
	for i, v := range domain {
		keys[i] = quote(g.domainKey(t, v))
	}
	return lbracket + joinArgs(keys) + rbracket
}
