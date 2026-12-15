package gogen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binDecoders writes bin<T> of each class of the package the binary reader reads, in declaration order (CODEGEN.md §6.1; ADR-0028 D14), then this package's reader of each class of another package, then the private table of each other package's enum read from its ordinals (D11).
func (g *gen) binDecoders() {
	for _, t := range g.p.Types {
		switch x := t.(type) {
		case *ir.Record:
			if g.names.BinRead(x) {
				g.binClassFunc(g.bodyOf(x), g.names.BinFunc(x))
			}
		case *ir.Variant:
			if g.names.BinRead(x) {
				g.binVariantFunc(x)
				g.eachCase(x, func(c *ir.Case) bool { return g.names.BinRead(c) }, func(b *body) { g.binClassFunc(b, g.names.BinFunc(b.key)) })
			}
		}
	}
	g.binForeign()
	g.binMembersTables()
	g.binRanks()
}

// binClassFunc writes the reader of a record or case: its bit area read and checked whole, its fields and stored fns in encoding order, then its first record-end refusal (BINARY.md §4.5, §6.3). A body past the line budget calls bin<T>_<N> parts holding whole fields, which receive the bit area (CODEGEN.md §2.11; D14).
func (g *gen) binClassFunc(b *body, name string) {
	defer g.enter(b.owner)()
	g.temps = 0
	g.inlineFolds(b)
	rec := &binRec{b: b, recv: g.lc.Out, later: g.local(localLater), areaAt: g.local(localAreaAt)}
	plan := binwire.PlanOf(b.fields, b.methods)
	units, areaUsed := g.binUnits(b, plan, rec)
	params := g.binParams(b)
	ranges := g.partRanges(units, binWholeLines, binPartLines)
	if ranges != nil && areaUsed {
		g.failf(ErrMalformed, binCutAreaFormat, b.owner)
	}
	g.printf(binFuncOpenFormat, name, strings.Join(params, listSep), "")
	if areaUsed {
		g.printf(binOffsetFormat, rec.areaAt, g.lc.R)
	}
	kept := plan.Reads()
	g.binArea(plan, kept)
	if rec.used {
		g.printf(varFormat, rec.later, binLaterType)
	}
	g.binPartCalls(units, ranges, name, rec, kept)
	if rec.used {
		g.printf(binLaterCallFormat, rec.later)
	}
	g.body.WriteString(closeBrace + newline)
	for n, r := range ranges {
		result := ""
		if rec.used {
			result = space + binLaterType
		}
		g.printf(binFuncOpenFormat, ir.GoPart(name, n), strings.Join(append(params, g.local(localArea)+space+binAreaType), listSep), result)
		if rec.used {
			g.printf(varFormat, rec.later, binLaterType)
		}
		g.body.WriteString(strings.Join(units[r.first:r.end], ""))
		if rec.used {
			g.printf(returnLineFormat, rec.later)
		}
		g.body.WriteString(closeBrace + newline)
	}
}

// binPartCalls writes a reader's units, or the calls of its parts, keeping the first record-end refusal a part returns.
func (g *gen) binPartCalls(units []string, ranges []partRange, name string, rec *binRec, area bool) {
	if ranges == nil {
		g.body.WriteString(strings.Join(units, ""))
		return
	}
	arg := g.local(localArea)
	if !area {
		arg = nilLit
	}
	args := append(g.binArgs(rec.b), arg)
	for n := range ranges {
		call := ir.GoPart(name, n) + lparen + strings.Join(args, listSep) + rparen
		if !rec.used {
			g.printf(binStatementFormat, call)
			continue
		}
		p := g.temp(tempPrefix)
		g.printf(binKeepLaterFormat, p, call, rec.later)
	}
}

// binParams are a class reader's parameters: the reader, the value, the container or snapshot when the class resolves refs (CODEGEN.md §5.8), and the name of the value whose file is read when the class checks a ref by its holder (ir.TakesHolder).
func (g *gen) binParams(b *body) []string {
	params := []string{g.lc.R + space + pointer + g.ownRT() + binReaderType, g.lc.Out + space + pointer + b.goName}
	if ctx := g.binCtxType(b.key); ctx != "" {
		params = append(params, g.lc.Ctx+space+ctx)
	}
	if g.names.TakesHolder(b.key) {
		params = append(params, g.local(localHold)+space+goString)
	}
	return params
}

// binArgs are the arguments a reader passes on to a part of itself.
func (g *gen) binArgs(b *body) []string {
	args := []string{g.lc.R, g.lc.Out}
	if g.binCtxType(b.key) != "" {
		args = append(args, g.lc.Ctx)
	}
	if g.names.TakesHolder(b.key) {
		args = append(args, g.local(localHold))
	}
	return args
}

// binArea writes the read of a class's bit area when it has a bit, checked whole before any field (BINARY.md §4.5, §6.3; DECISIONS 690): kept in area when a field or stored result reads a bit of it (binwire.Plan.Reads), else the call alone, whose checks are made all the same (an optional Never field's presence bit, which nothing reads: CODEGEN.md §4.4).
func (g *gen) binArea(plan *binwire.Plan, kept bool) {
	if plan.Bits == 0 {
		return
	}
	call := fmt.Sprintf(binAreaFormat, g.lc.R, plan.Bits, binPairs(plan), binNever(plan))
	if kept {
		g.printf(defineFormat, g.local(localArea), call)
		return
	}
	g.printf(binStatementFormat, call)
}

// binNever is Area's last arguments: each optional Never field's presence bit, from the plan, which Area refuses set after the pairs (`neverPresent`, DECISIONS 690); nothing when there is none.
func binNever(plan *binwire.Plan) string {
	var out strings.Builder
	for _, b := range plan.Never() {
		out.WriteString(listSep + strconv.Itoa(b))
	}
	return out.String()
}

// binPairs is Area's pairs argument: each optional Bool slot's presence bit and value bit, from the plan (D13).
func binPairs(plan *binwire.Plan) string {
	var items []string
	for _, s := range plan.Slots {
		if s.Presence >= 0 && s.Value >= 0 {
			items = append(items, strconv.Itoa(s.Presence), strconv.Itoa(s.Value))
		}
	}
	if len(items) == 0 {
		return nilLit
	}
	return binPairsType + lbrace + strings.Join(items, listSep) + rbrace
}

// binUnits are the statements of a class reader, one per field, precomputed result or lookup, in encoding order (BINARY.md §4.5), and whether one judges a value at the bit area's first byte.
func (g *gen) binUnits(b *body, plan *binwire.Plan, rec *binRec) ([]string, bool) {
	at := binAt{rec: rec, class: b.key, site: binSite{owner: g.binClassOwner(b)}}
	var units []string
	areaUsed := false
	add := func(write func(sb *strings.Builder) bool) {
		var sb strings.Builder
		if write(&sb) {
			areaUsed = true
		}
		if sb.Len() > 0 {
			units = append(units, sb.String())
		}
	}
	slot := 0
	for _, f := range b.fields {
		if f.Input == nil {
			ps := plan.Slots[slot]
			add(func(sb *strings.Builder) bool { return g.binField(sb, b, f, ps, at) })
			slot++
		}
	}
	for _, fn := range b.methods {
		switch fn.Kind {
		case ir.FnLookup:
			add(func(sb *strings.Builder) bool { g.binLookup(sb, b, fn, at); return false })
		case ir.FnPrecomputed:
			ps := plan.Slots[slot]
			add(func(sb *strings.Builder) bool { return g.binStored(sb, b, fn, ps, at) })
			slot++
		case ir.FnTranslated: // computed by the reader's program, never stored (WIRE.md §5.11)
		}
	}
	return units, areaUsed
}

// binClassOwner is a class's owner in a site: `<Record>`, or `<Variant>.<case>` for a case (BINARY.md §6.5).
func (g *gen) binClassOwner(b *body) string {
	switch x := b.key.(type) {
	case *ir.Case:
		v := g.variantOf[x]
		if v == nil {
			g.failf(ErrMalformed, caseNoVariantFormat, x.Name)
			return x.Name
		}
		return g.binOwner(v.Pkg, v.Name) + dot + x.Name
	case *ir.Record:
		return g.binOwner(x.Pkg, x.Name)
	}
	return b.owner
}

// binField reads one non-input field into its slot (BINARY.md §4.5): none when its presence bit is clear, a Bool from its value bit, an `enc=bits` list as its mask, else its value one level below; it reports a judgment at the bit area's first byte.
func (g *gen) binField(sb *strings.Builder, b *body, f *ir.Field, ps binwire.Slot, at binAt) bool {
	s := binSlotOf(b, f, nil)
	if s == nil {
		return false // a Never? field: no storage, and only none to read (CODEGEN.md §4.4)
	}
	fat := at.in(binSite{owner: at.site.owner, field: f.Name})
	fat.define = ir.DefineTarget(f.Type) != nil
	g.binCheckField(b, s, f)
	g.binOpenPresence(sb, ps)
	areaUsed := false
	switch {
	case ps.Value >= 0:
		areaUsed = g.binNoneArgs(sb, f.Type.NoneArgs, fat, at.rec.areaAt)
		g.binStore(sb, s, at.rec.recv, binAreaBit(g.local(localArea), ps.Value))
	case f.Enc == types.EncBits:
		fmt.Fprintf(sb, binPushFormat, g.lc.R)
		x := g.binMask(sb, f.Type, fat)
		fmt.Fprintf(sb, binPopFormat, g.lc.R)
		g.binStore(sb, s, at.rec.recv, x)
	default:
		g.binSlotValue(sb, s, f.Type, fat)
	}
	g.binClosePresence(sb, s, ps, at.rec.recv)
	return areaUsed
}

// binCheckField refuses a field stage E or check refuses first (decision 37, DECISIONS 320): an optional or non-variant @json(inline) field (E3316), a dependent field whose discriminant is not a path of its record or whose type has no discriminant or define table (E8019 DependentType).
func (g *gen) binCheckField(b *body, s *slot, f *ir.Field) {
	if f.Inline && (s.Optional || s.T.Kind != types.Variant) {
		g.fail(newDetail(ErrMalformed, s.origin, inlineFormat, s.origin))
	}
	app := ir.HeldApp(s.T)
	if app == nil {
		return
	}
	if d, ok := app.Named.(*ir.Dependent); ok {
		g.binCheckDependent(d)
	}
	if f.Branches == nil {
		g.dependentDisc(b, *app)
	}
}

// binCheckDependent refuses a dependent type with no Bool or enum discriminant, or with a define branch whose table the IR does not hold, at the type (CODEGEN.md §5.6).
func (g *gen) binCheckDependent(d *ir.Dependent) {
	defer g.enter(d.QName())()
	if _, labels := g.discLabels(d); labels == nil {
		g.fail(newDetail(errDependentNoDisc, d.QName(), dependentNoDiscFormat, d.QName()))
	}
	for _, br := range d.Branches {
		if ir.DefinesRef(br.Type) {
			g.branchDefines(br.Type)
		}
	}
}

// binStored reads a precomputed result without parameter into its slot: none, its value bit, or its value one level below, its outer `?` removed (BINARY.md §4.5, §4.12).
func (g *gen) binStored(sb *strings.Builder, b *body, fn *ir.ExportFn, ps binwire.Slot, at binAt) bool {
	s := binSlotOf(b, nil, fn)
	if s == nil {
		g.failf(ErrMalformed, binNoSlotFormat, b.owner, fn.Name)
		return false
	}
	fat := at.in(binSite{owner: at.site.owner, field: dollar + fn.Name})
	g.binOpenPresence(sb, ps)
	if ps.Value >= 0 {
		g.binStore(sb, s, at.rec.recv, binAreaBit(g.local(localArea), ps.Value))
	} else {
		g.binSlotValue(sb, s, s.T, fat)
	}
	g.binClosePresence(sb, s, ps, at.rec.recv)
	return false
}

// binSlotOf is b's slot of field f or of precomputed fn, nil for none.
func binSlotOf(b *body, f *ir.Field, fn *ir.ExportFn) *slot {
	for _, s := range b.slots {
		if f != nil && s.src == f || fn != nil && s.fn == fn {
			return s
		}
	}
	return nil
}

// binOpenPresence opens the read of an optional slot: only when its presence bit is set.
func (g *gen) binOpenPresence(sb *strings.Builder, ps binwire.Slot) {
	if ps.Presence >= 0 {
		fmt.Fprintf(sb, ifOpenFormat, binAreaBit(g.local(localArea), ps.Presence))
	}
}

// binClosePresence marks an optional slot present, a pointer's being its value, and closes its read.
func (g *gen) binClosePresence(sb *strings.Builder, s *slot, ps binwire.Slot, recv string) {
	if ps.Presence < 0 {
		return
	}
	if s.needsOK() {
		sb.WriteString(presentSet(s, recv))
	}
	sb.WriteString(closeBrace)
}

// binAreaBit is bit k of the bit area area.
func binAreaBit(area string, k int) string {
	return fmt.Sprintf(binBitFormat, area, k/bitsPerByte, k%bitsPerByte)
}

// binStore writes x to the slot's main storage on recv.
func (g *gen) binStore(sb *strings.Builder, s *slot, recv, x string) {
	fmt.Fprintf(sb, assignFormat, recv, s.Store, x)
}

// binSlotValue reads a slot's value one level below its record and stores it: a ref's key, entry and define value, a list of refs' keys, entries and values, or the value (CODEGEN.md §5.8).
func (g *gen) binSlotValue(sb *strings.Builder, s *slot, t ir.TypeRef, at binAt) {
	recv := at.rec.recv
	switch {
	case s.Ref != nil && s.List:
		fmt.Fprintf(sb, binPushFormat, g.lc.R)
		g.binRefList(sb, s, t, at)
		fmt.Fprintf(sb, binPopFormat, g.lc.R)
	case s.Ref != nil:
		fmt.Fprintf(sb, binPushFormat, g.lc.R)
		k := g.binRefRead(sb, t, at, s.Main)
		fmt.Fprintf(sb, binPopFormat, g.lc.R)
		g.binRefStore(sb, s, k, at)
	default:
		g.binStore(sb, s, recv, g.binChild(sb, t, at))
	}
}

// binRefStore stores a single ref's key, the entry it resolves to and a define's value.
func (g *gen) binRefStore(sb *strings.Builder, s *slot, k binKey, at binAt) {
	recv := at.rec.recv
	if s.Key {
		fmt.Fprintf(sb, assignFormat, recv, s.KeyStore, k.stored)
	}
	if s.Main {
		g.binStore(sb, s, recv, g.binResolve(sb, s.Ref, k, at))
	}
	if s.Define {
		fmt.Fprintf(sb, assignFormat, recv, s.ValueStore, k.define)
	}
}

// binVariantFunc writes bin<V>: the case's ordinal below the case count (`case`), then the case's fields, which bin<V><Case> reads (BINARY.md §4.6).
func (g *gen) binVariantFunc(v *ir.Variant) {
	defer g.enter(v.QName())()
	g.temps = 0
	name, typ := g.names.BinFunc(v), g.goName(v)
	b := &body{key: v, goName: typ}
	g.printf(binFuncOpenFormat, name, strings.Join(g.binParams(b), listSep), "")
	var sb strings.Builder
	c := g.binOrdinal(&sb, len(v.Cases), binCaseKind, ir.TypeRef{Kind: types.Variant, Named: v}, nil)
	g.body.WriteString(sb.String())
	g.printf(switchTagFormat, c)
	for i, cs := range v.Cases {
		g.printf(caseFormat, strconv.Itoa(i))
		kind := g.kindLit(v, i)
		if len(cs.Fields) == 0 {
			g.printf(kindOnlyFormat, g.lc.Out, typ, ir.GoKindStore, kind)
			continue
		}
		cb := g.caseBody(v, cs)
		x := g.temp(tempValue)
		g.printf(newValueFormat, x, cb.goName)
		g.printf(binStatementFormat, g.binCallClass(cb.key, x, g.binHolderOf(v)))
		g.printf(kindCaseFormat, g.lc.Out, typ, ir.GoKindStore, kind, ir.GoCaseStore, x)
	}
	g.body.WriteString(closeBrace + closeBrace + newline)
}

// binCallClass is the call of class's reader on the value x: this package's bin<T>, with the context when it takes one and the holder's name, holder, when it takes it, or its reader of another package's class (CODEGEN.md §2.8).
func (g *gen) binCallClass(class any, x, holder string) string {
	if g.classPkg(class) != g.p.Name {
		return g.names.BinReaderName(class) + lparen + g.lc.R + listSep + x + rparen
	}
	args := []string{g.lc.R, x}
	if g.binCtxType(class) != "" {
		args = append(args, g.lc.Ctx)
	}
	if g.names.TakesHolder(class) {
		if holder == "" {
			g.failf(ErrMalformed, binNoHolderArgFormat, g.at)
		}
		args = append(args, holder)
	}
	return g.names.BinFunc(class) + lparen + strings.Join(args, listSep) + rparen
}

// binHolderOf is the name of the value whose file a reader of class from reads, which it passes to a class reader taking it: its own parameter, or its only holder's name; "" when it knows none.
func (g *gen) binHolderOf(from any) string {
	if g.names.TakesHolder(from) {
		return g.local(localHold)
	}
	if holders := g.names.Holders(from); len(holders) == 1 {
		return strconv.Quote(holders[0].Name)
	}
	return ""
}

// binRecordValue is a record value one level below its holder: a new record its reader fills (BINARY.md §4.5).
func (g *gen) binRecordValue(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	x := g.temp(tempValue)
	fmt.Fprintf(sb, binNewFormat, x, g.typeName(t.Named))
	fmt.Fprintf(sb, binStatementFormat, g.binCallClass(t.Named, x, g.binHolderOf(at.class)))
	return x
}

// binVariantValue is a variant value: a new variant its reader fills (BINARY.md §4.6).
func (g *gen) binVariantValue(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	return g.binRecordValue(sb, t, at)
}

// binCaseValue is a value of a case type: the case's fields, no ordinal (BINARY.md §4.6).
func (g *gen) binCaseValue(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	x := g.temp(tempValue)
	fmt.Fprintf(sb, binNewFormat, x, g.caseTypeName(t))
	fmt.Fprintf(sb, binStatementFormat, g.binCallClass(t.Case, x, g.binHolderOf(at.class)))
	return x
}

// binCtxType is the context a class's reader takes, "" for none: the snapshot when every holder is @reload, else the one container holding it, when the class or a class it holds resolves a ref (CODEGEN.md §5.8, §5.11).
func (g *gen) binCtxType(class any) string {
	if v := g.binCtxValue(class); v != nil {
		return pointer + g.names.ContainerName(v)
	}
	if g.binSnapshotCtx(class) {
		return pointer + g.names.Snapshot().Type
	}
	return ""
}

// binCtxValue is the one container whose rows a class's resolved refs point into, nil when the class resolves none or resolves through the snapshot.
func (g *gen) binCtxValue(class any) *ir.Value {
	holders := g.names.Holders(class)
	if !g.names.Walks(class) || len(holders) != 1 || holders[0].Reload || !isContainer(holders[0]) {
		return nil
	}
	return holders[0]
}

// binSnapshotCtx reports a class whose resolved refs point into the snapshot: every holder @reload.
func (g *gen) binSnapshotCtx(class any) bool {
	holders := g.names.Holders(class)
	if class == nil || !g.names.Walks(class) || len(holders) == 0 {
		return false
	}
	for _, v := range holders {
		if !v.Reload {
			return false
		}
	}
	return true
}
