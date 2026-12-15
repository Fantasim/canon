package tsgen

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// binClass is a record's or case's reader being written (BINARY.md §4.5, §6.3): its statements, its literal's properties, each field's local, its fields, and the checks its end makes of the values it read.
type binClass struct {
	stmts  []string
	props  []string
	locals map[*ir.Field]string
	fields []*ir.Field
	checks []binCheck
}

func newBinClass(fields []*ir.Field) *binClass {
	return &binClass{locals: map[*ir.Field]string{}, fields: fields}
}

// binBody reads a record's or case's body (BINARY.md §4.5): its bit area, checked whole before the first field (binwire.PlanOf's bits, never recomputed), its offset kept in $a when a field or stored fn reads a bit of it, then each non-input field and each stored fn, in order.
func (g *gen) binBody(c *binClass, fields []*ir.Field, fns []*ir.ExportFn, owner string) {
	plan := binwire.PlanOf(fields, fns)
	if plan.Bits > 0 {
		format := binAreaReadFormat
		if plan.Reads() {
			format = binAreaFormat
		}
		c.stmts = append(c.stmts, fmt.Sprintf(format, plan.Bits, binAreaArgs(plan)))
	}
	slot := 0
	for _, f := range fields {
		if f.Input == nil {
			g.binField(c, f, plan.Slots[slot], owner)
			slot++
		}
	}
	for _, fn := range fns {
		switch {
		case fn.Kind == ir.FnTranslated:
		case len(fn.Params) > 0:
			g.binLookupFn(c, fn, owner)
		default:
			g.binStored(c, fn, plan.Slots[slot], owner)
			slot++
		}
	}
}

// binAreaArgs are binBitArea's last arguments: the bit area's presence and value bit pairs of its optional Bools, which absentBit judges, then the presence bits of its optional Never fields, which neverPresent judges after them (BINARY.md §6.3; DECISIONS 690): `, [p, v, …]`, `, [p, v, …], [n, …]`, `, undefined, [n, …]`, or nothing.
func binAreaArgs(plan *binwire.Plan) string {
	var pairs, never []string
	for _, s := range plan.Slots {
		if s.Presence >= 0 && s.Value >= 0 {
			pairs = append(pairs, strconv.Itoa(s.Presence), strconv.Itoa(s.Value))
		}
	}
	for _, b := range plan.Never() {
		never = append(never, strconv.Itoa(b))
	}
	out := ""
	if len(pairs) > 0 {
		out = binBitList(pairs)
	} else if len(never) > 0 {
		out = listSep + tsUndefined
	}
	if len(never) > 0 {
		out += binBitList(never)
	}
	return out
}

// binBitList is one array argument of bit indices: `, [a, b, …]`.
func binBitList(bits []string) string { return listSep + lbracket + joinArgs(bits) + rbracket }

// binField reads one non-input field: a Bool from the bit area, an `enc=bits` list as its mask, else its value one level down; an optional one only when its presence bit is set (BINARY.md §4.3, §4.5).
func (g *gen) binField(c *binClass, f *ir.Field, sl binwire.Slot, owner string) {
	if f.Optional && f.Type.Kind == types.Never {
		return
	}
	s := binSite{owner: owner, field: f.Name, big: f.BigInt, class: c}
	var code binCode
	switch {
	case sl.Value >= 0:
		code = binCode{expr: fmt.Sprintf(binBitFormat, sl.Value)}
		if k, ok := c.noneCheck(f.Type.NoneArgs, s); ok {
			code.stmts = []string{fmt.Sprintf(binPushFormat, k)}
		}
	case f.Enc == types.EncBits:
		code = g.binDeep(f.Type, g.binMask(f.Type, s))
	default:
		code = g.binDeep(f.Type, g.binValue(f.Type, s))
	}
	v := g.binAssign(c, g.fieldType(f), sl.Presence, code)
	c.locals[f] = v
	c.props = append(c.props, property(fieldProp(f))+keyValueSep+v)
}

// binAssign adds code to c held in a new local of type typ, read only when the presence bit is set (none otherwise), and returns the local.
func (g *gen) binAssign(c *binClass, typ string, presence int, code binCode) string {
	v := g.local()
	switch {
	case presence < 0:
		c.stmts = append(c.stmts, code.stmts...)
		c.stmts = append(c.stmts, fmt.Sprintf(typedLocalFormat, v, typ, code.expr))
	case len(code.stmts) == 0:
		c.stmts = append(c.stmts, fmt.Sprintf(typedLocalFormat, v, typ, fmt.Sprintf(condFormat, fmt.Sprintf(binBitFormat, presence), code.expr, tsNull)))
	default:
		c.stmts = append(c.stmts, fmt.Sprintf(binLetNullFormat, v, typ), strings.TrimSuffix(fmt.Sprintf(ifOpenFormat, "", fmt.Sprintf(binBitFormat, presence)), newline))
		for _, st := range code.stmts {
			c.stmts = append(c.stmts, indent+st)
		}
		c.stmts = append(c.stmts, fmt.Sprintf(binSetFormat, v, code.expr), rbrace)
	}
	return v
}

// binDeep is code read one level down, which past 512 levels is depth (BINARY.md §7): only in a file whose values can nest that deep, and never for a value of no byte.
func (g *gen) binDeep(t ir.TypeRef, code binCode) binCode {
	if !g.binDeepFile || ir.ZeroSize(&t) {
		return code
	}
	v := g.local()
	stmts := append([]string{binDownStmt}, code.stmts...)
	return binCode{stmts: append(stmts, fmt.Sprintf(localFormat, v, code.expr), binUpStmt), expr: v}
}

// binMask is an `enc=bits` list (BINARY.md §4.2): its mask's members in ascending code order, then its count refinement at the mask's first byte.
func (g *gen) binMask(t ir.TypeRef, s binSite) binCode {
	e, ok := g.elem(t).Named.(*ir.Enum)
	if !ok {
		g.failf(ErrMalformed, malformedDecl, g.at)
		return binCode{expr: tsUndefined}
	}
	byCode := slices.DeleteFunc(slices.Clone(e.Members), func(m *ir.EnumMember) bool { return m.Code <= 0 })
	slices.SortStableFunc(byCode, func(a, b *ir.EnumMember) int { return cmp.Compare(a.Code, b.Code) })
	members, codes := make([]string, len(byCode)), make([]string, len(byCode))
	for i, m := range byCode {
		members[i], codes[i] = quote(m.Wire), bigText(m.Code)
	}
	v := g.local()
	read := fmt.Sprintf(binMaskFormat, g.named(e), joinArgs(members), joinArgs(codes))
	stmts := []string{fmt.Sprintf(localFormat, v, read)}
	return binCode{stmts: append(stmts, g.binRefine(t, v+lengthProp, binAt, binElementCount, s)...), expr: v}
}

// binStored reads a stored fn without parameters: a Bool from the bit area, else its result, its outer `?` removed, one level down when present (BINARY.md §4.5); a @ts(bigint) fn holds its integers and Durations as bigints (CODEGEN.md §4.1).
func (g *gen) binStored(c *binClass, fn *ir.ExportFn, sl binwire.Slot, owner string) {
	s := binSite{owner: owner, field: binFnMark + fn.Name, big: fn.BigInt, dur: fn.BigInt, class: c}
	base := fn.Result
	if base.Kind == types.Optional && base.Elem != nil {
		base = *base.Elem
	}
	code := binCode{expr: fmt.Sprintf(binBitFormat, sl.Value)}
	if sl.Value < 0 {
		code = g.binDeep(base, g.binValue(base, s))
	}
	v := g.binAssign(c, g.fnType(fn), sl.Presence, code)
	c.props = append(c.props, property(fnProp(fn))+keyValueSep+v)
}

// binLookupFn reads a lookup one level down (BINARY.md §4.12, §6.3): its domains, an enum's or a Bool's implicit, a ref's into another package's table whose ids this file holds read and held to the reader's; then its cells, at most 8,192, a frozen object keyed by member in domain order (CODEGEN.md §5.10).
func (g *gen) binLookupFn(c *binClass, fn *ir.ExportFn, owner string) {
	s := binSite{owner: owner, field: binFnMark + fn.Name, big: fn.BigInt, dur: fn.BigInt}
	doms := make([]string, len(fn.Params))
	for i, p := range fn.Params {
		doms[i] = g.binDomain(fn, i, p.Type, s)
	}
	cellSite := s
	cellSite.field += binCallMark
	cells := g.binElems(ir.TypeRef{}, fn.Result, binN, cellSite)
	read := fmt.Sprintf(binLookupFormat, joinArgs(doms), cells, s.expr(), g.binTemplate(binDomainVariant), g.binTemplate(binDomainOrder), g.fnType(fn))
	v := g.binAssign(c, g.fnType(fn), binNoBit, g.binDeep(ir.TypeRef{}, binCode{expr: read}))
	c.props = append(c.props, property(fnProp(fn))+keyValueSep+v)
}

// binDomain is lookup parameter i's domain: an enum's Members, false and true, or a ref's read with the reader's keys in the file's order; data mode refuses any other parameter (E8013).
func (g *gen) binDomain(fn *ir.ExportFn, i int, t ir.TypeRef, s binSite) string {
	switch e, ok := t.Named.(*ir.Enum); {
	case t.Kind == types.Bool:
		return boolKeyList
	case ok && t.Kind == types.Enum:
		return g.membersConst(e)
	case t.Kind == types.Ref && t.Ref != nil && g.knownIDs(t.Ref) && i < len(fn.Domains):
		return g.binRefDomain(t, fn.Domains[i], s)
	}
	g.failf(ErrMalformed, unsupportedFinite, g.at)
	return tsUndefined
}

// binRefDomain is a ref parameter's domain (BINARY.md §4.12): its keys read as the file writes them, Strings, or codes of a coded table, each code held by an entry (unknownValue), in increasing key order; the reader's are the parameter's entries, retired ones included, which key the lookup's object in entry order, each through its position in the file's order (CODEGEN.md §5.10, §8.3).
func (g *gen) binRefDomain(t ir.TypeRef, dom []value.Value, s binSite) string {
	keys := refDomainKeys(dom)
	leaf := ir.RefLeaf(t)
	file := refFileOrder(leaf, keys)
	if leaf.Coded == nil {
		return fmt.Sprintf(binDomainFormat, binCode{expr: binScalarReads[types.String]}.lambda(), joinArgs(quoteAll(file)), joinArgs(quoteAll(keys)), binPositions(keys, file))
	}
	codes := codedKeyCodes(leaf.Coded)
	rec, _ := leaf.Ref.Elem.(*ir.Record)
	want := make([]string, len(file))
	for j, k := range file {
		want[j] = intText(codes[k])
		if codeFieldBig(rec) {
			want[j] = bigText(codes[k])
		}
	}
	code, local := g.binCodedRef(leaf, s)
	read := binCode{stmts: code.stmts, expr: local}.lambda()
	return fmt.Sprintf(binDomainFormat, read, joinArgs(want), joinArgs(quoteAll(keys)), binPositions(keys, file))
}

// refDomainKeys are the keys of a ref domain's values, in the domain's order.
func refDomainKeys(dom []value.Value) []string {
	keys := make([]string, 0, len(dom))
	for _, v := range dom {
		if r, ok := v.(*value.Ref); ok {
			keys = append(keys, r.Key.Text())
		}
	}
	return keys
}

// codedKeyCodes is each key of a coded table's id set with its code.
func codedKeyCodes(set *ir.IDSet) map[string]int64 {
	codes := map[string]int64{}
	for j, k := range set.Keys {
		codes[k] = set.Codes[j]
	}
	return codes
}

// refFileOrder is a ref domain's keys in the order the file writes them (BINARY.md §4.12): a coded table's by code, any other's by bytes.
func refFileOrder(leaf ir.TypeRef, keys []string) []string {
	file := slices.Clone(keys)
	if leaf.Coded == nil {
		slices.Sort(file)
		return file
	}
	codes := codedKeyCodes(leaf.Coded)
	slices.SortStableFunc(file, func(a, b string) int { return cmp.Compare(codes[a], codes[b]) })
	return file
}

// binPositions is, for each of keys in domain order, its position in file, the order the file writes them in.
func binPositions(keys, file []string) string {
	at := make(map[string]int, len(file))
	for i, k := range file {
		at[k] = i
	}
	pos := make([]string, len(keys))
	for i, k := range keys {
		pos[i] = strconv.Itoa(at[k])
	}
	return joinArgs(pos)
}

// quoteAll is each string quoted.
func quoteAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = quote(s)
	}
	return out
}

// binRecordLiteral is a record's or case's frozen object literal, props first then the class's.
func binRecordLiteral(c *binClass, first ...string) string {
	props := append(first, c.props...)
	if len(props) == 0 {
		return fmt.Sprintf(binFrozenFormat, emptyObject)
	}
	return fmt.Sprintf(binFrozenFormat, lbrace+space+strings.Join(props, listSep)+space+rbrace)
}
