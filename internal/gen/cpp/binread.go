package cppgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The frame of a class's reader (ADR-0028 §6.6): its open, its bit area, its parts, its judgements, its close.
var (
	//go:embed text/bin/reader_open.txt
	binReaderOpenText string
	//go:embed text/bin/area.txt
	binAreaText string
	//go:embed text/bin/part_open.txt
	binPartOpenText string
	//go:embed text/bin/part_call.txt
	binPartCallText string
	//go:embed text/bin/state.txt
	binStateText string
	//go:embed text/bin/variant_open.txt
	binVariantOpenText string
	//go:embed text/bin/variant_case.txt
	binVariantCaseText string
	//go:embed text/bin/variant_close.txt
	binVariantCloseText string
	//go:embed text/bin/state_area.txt
	binStateAreaText string
	//go:embed text/bin/state_notes.txt
	binStateNotesText string
	//go:embed text/bin/absent_line.txt
	binAbsentLineText string
	//go:embed text/bin/never_line.txt
	binNeverLineText string
	//go:embed text/bin/case_empty.txt
	binCaseEmptyText string
	//go:embed text/bin/state_local.txt
	binStateLocalText string
	//go:embed text/bin/define_reset.txt
	binDefineResetText string
	//go:embed text/bin/has_key.txt
	binHasKeyText string
	//go:embed text/bin/keys_helper.txt
	binKeysHelperText string
	//go:embed text/bin/define_helper.txt
	binDefineHelperText string
)

// binClass is the class whose reader is being written: how its fields are reached, its judgements in encoding order, and the arguments of the dependent values enclosing the value being read (BINARY.md §6.3).
type binClass struct {
	recv   binRecv
	fields []*ir.Field
	deps   []binDep
	binds  [][]*ir.Source
	kept   map[string]int // per member whose refs its resolver sets from kept rows, 1 + its site (binKept)
}

// binDep is a judgement a reader makes after its record (BINARY.md §6.3): the site of the value it judges, the wire paths in the record of the arguments that make its type Never when one reads none, and, for a dependent value whose discriminant stays in the record, that discriminant's wire path and type.
type binDep struct {
	site  string
	nones [][]string
	disc  []string
	dep   *ir.Dependent
}

// binReaders writes Read<T> of each class of this package a data emit reads, members of the access struct: records and cases, then variants (CODEGEN.md §7.6).
func (g *gen) binReaders() {
	for _, c := range g.classes {
		leave := g.enter(c.canonName())
		switch {
		case c.row != nil, c.dependent != nil: // a row of another package's record is read by its reader; a dependent value where it stands
		case !g.pl.Reads(c.key()): // no selected value reaches it (CODEGEN.md §7.2)
		case c.variant != nil && c.cs == nil:
			g.binVariantReader(c.variant)
		default:
			g.binRecordReader(c)
		}
		leave()
	}
}

// binOwnerOf is a record's or case's owner in a site: `Record`, `Variant.case`, qualified when another package's (BINARY.md §6.5).
func (g *gen) binOwnerOf(c class) string {
	if c.cs != nil {
		return g.binOwner(c.variant.Pkg, c.variant.Name) + qnameSep + c.cs.Name
	}
	return g.binOwner(c.rec.Pkg, c.rec.Name)
}

// binRecordReader writes Read<T> of a record or a case: the bit area checked whole, then each field and stored result, then the judgements of its record; whole, or cut into Read<T><N> parts when its body passes the budget (CODEGEN.md §2.11, §7.6).
func (g *gen) binRecordReader(c class) {
	name, read, state := g.className(c), g.pl.ReadName(c.key()), g.pl.ReadStateName(c.key())
	b := g.binClassParts(c, binRecv{prefix: outPrefix})
	ends := ir.PartEnds(b.lines, g.partLines, binHeadLines, binTailLines)
	b.declare(g, state, ends != nil)
	if ends != nil {
		g.binParts(c, b.units, ends)
	}
	g.c.textf(1, binReaderOpenText, read, name)
	b.open(g, state, ends != nil)
	if ends == nil {
		g.c.write(strings.Join(b.units, ""))
	} else {
		g.c.write(g.binPartCalls(c, len(ends)))
	}
	g.c.write(b.judge)
	g.c.linef(depthTwo, returnTrue)
	g.c.linef(1, closeBrace)
	g.c.blank()
}

// binClassRead is a record's or case's read: its bit plan, its units and their line counts, its judgements, the parts' calls once cut, and whether it keeps judgements.
type binClassRead struct {
	plan  *binwire.Plan
	units []string
	lines []int
	judge string
	deps  bool
}

// binClassParts writes, apart, what a reader of class c reads, reaching what it fills through recv.
func (g *gen) binClassParts(c class, recv binRecv) *binClassRead {
	fields, fns := c.shape()
	b := &binClassRead{plan: binwire.PlanOf(fields, fns)}
	outer := g.bin
	g.bin = &binClass{recv: recv, fields: fields, kept: g.binKept(c, recv)}
	b.units, b.lines = g.binUnits(c, b.plan)
	b.judge = g.capture(func() { g.binJudge(depthTwo) })
	b.deps = len(g.bin.deps) > 0
	g.bin = outer
	return b
}

// stated reports a reader that keeps a detail::<T>ReadState: a bit area, judgements, or parts.
func (b *binClassRead) stated(cut bool) bool { return b.plan.Bits > 0 || b.deps || cut }

// declare writes detail::<T>ReadState of a reader that keeps one, before the readers.
func (b *binClassRead) declare(g *gen, state string, cut bool) {
	if b.stated(cut) {
		g.binState(state, b.plan.Bits, b.deps)
	}
}

// open writes the reader's state and its bit area; it marks its value used when it reads nothing into it (no field, or only optional Never fields, whose presence bits the area holds: CODEGEN.md §4.4), and its cursor too when it has no bit area either.
func (b *binClassRead) open(g *gen, state string, cut bool) {
	if b.stated(cut) {
		g.c.textf(depthTwo, binStateLocalText, state)
	}
	g.binArea(depthTwo, b.plan)
	if slices.ContainsFunc(b.units, func(u string) bool { return u != "" }) {
		return
	}
	if b.plan.Bits == 0 {
		g.c.linef(depthTwo, unusedFormat, binCursorVar)
	}
	g.c.linef(depthTwo, unusedFormat, outVar)
}

// binUnits are what a reader reads, one unit per non-input field in declaration order, then one per stored function: the pieces a cut reader keeps whole, with their line counts.
func (g *gen) binUnits(c class, plan *binwire.Plan) ([]string, []int) {
	fields, fns := c.shape()
	owner := g.binOwnerOf(c)
	var units []string
	slot := 0
	for _, f := range fields {
		if f.Input != nil {
			continue
		}
		s := plan.Slots[slot]
		slot++
		units = append(units, g.capture(func() { g.binField(f, s, owner) }))
	}
	for _, fn := range fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		var s binwire.Slot
		if len(fn.Params) == 0 {
			s = plan.Slots[slot]
			slot++
		}
		units = append(units, g.capture(func() { g.binStored(fn, s, owner) }))
	}
	lines := make([]int, len(units))
	for i, u := range units {
		lines[i] = strings.Count(u, newline)
	}
	return units, lines
}

// binState is detail::<T>ReadState of a class read in parts or keeping a bit area or judgements, once though another package's case is read alone and in its variant's reader: its bit area and that area's offset, and its judgements' notes (ADR-0028 §6.6).
func (g *gen) binState(name string, bits int, deps bool) {
	if g.binStates[name] {
		return
	}
	g.binStates[name] = true
	area := ""
	if bits > 0 {
		area = fmt.Sprintf(binStateAreaText, presenceBytes(bits))
	}
	notes := ""
	if deps {
		notes = binStateNotesText
	}
	g.cState.textf(0, binStateText, name, area, notes)
}

// binArea reads the bit area whole and checks it at its first byte: within the row (`truncated`), no bit past it set (`bitSet`), no absent Bool's value bit set (`absentBit`), no Never? field's presence bit set (`neverPresent`, DECISIONS 690), before any field (BINARY.md §6.3).
func (g *gen) binArea(depth int, plan *binwire.Plan) {
	if plan.Bits == 0 {
		return
	}
	var absent, never []string
	for _, s := range plan.Slots {
		if s.Presence >= 0 && s.Value >= 0 {
			absent = append(absent, fmt.Sprintf(binAbsentFormat, s.Presence, s.Value))
		}
	}
	for _, b := range plan.Never() {
		never = append(never, fmt.Sprintf(binBitFormat, b))
	}
	g.c.textf(depth, binAreaText, plan.Bits)
	if len(absent) > 0 {
		g.c.textf(depth, binAbsentLineText, strings.Join(absent, orSep))
	}
	if len(never) > 0 {
		g.c.textf(depth, binNeverLineText, strings.Join(never, orSep))
	}
}

// binParts writes the Read<T><N> parts of a cut reader, each holding whole units, before the reader, which calls them in order (CODEGEN.md §2.11).
func (g *gen) binParts(c class, units []string, ends []int) {
	start := 0
	for n, end := range ends {
		part := g.pl.ReadName(c.key()) + fmt.Sprint(n+1)
		g.c.textf(1, binPartOpenText, part, g.pl.ReadStateName(c.key()), g.className(c))
		g.c.write(strings.Join(units[start:end], ""))
		g.c.linef(depthTwo, returnTrue)
		g.c.linef(1, closeBrace)
		g.c.blank()
		start = end
	}
}

// binPartCalls are the calls of a cut reader's parts, in order.
func (g *gen) binPartCalls(c class, parts int) string {
	var calls writer
	for n := range parts {
		calls.textf(depthTwo, binPartCallText, g.pl.ReadName(c.key())+fmt.Sprint(n+1))
	}
	return calls.String()
}

// binVariantReader writes Read<V> of a variant: its case's ordinal, below the case count (`case`), then the case's fields (BINARY.md §4.6).
func (g *gen) binVariantReader(v *ir.Variant) {
	name := g.typeName(v)
	g.c.textf(1, binReaderOpenText, g.pl.ReadName(v), name)
	typ := quote(canonType(ir.TypeRef{Kind: types.Variant, Named: v}))
	g.c.textf(depthTwo, binVariantOpenText, len(v.Cases), typ)
	for i, cs := range v.Cases {
		read := ""
		if len(cs.Fields) > 0 {
			read = g.pl.ReadName(cs)
		}
		g.binCase(i, read, g.blankExpr(g.caseName(v, cs), cs))
	}
	g.c.textf(depthTwo, binVariantCloseText, typ) // unreachable: the ordinal is below the case count; it sets the refusal it would be
	g.c.linef(1, closeBrace)
	g.c.blank()
}

// binCase reads case i of a variant into out, through its reader when it has fields.
func (g *gen) binCase(i int, read, blank string) {
	if read == "" {
		g.c.textf(depthTwo, binCaseEmptyText, i, i)
		return
	}
	g.c.textf(depthTwo, binVariantCaseText, i, read, blank)
}

// binField reads one non-input field: a Bool from the bit area, noted at the area's first byte when an argument reading none makes its type Never; none for an absent optional, through its setter; else its value one level below, an `enc=bits` field as its mask (BINARY.md §4.5, §6.3).
func (g *gen) binField(f *ir.Field, s binwire.Slot, owner string) {
	leave := g.enter(g.at + qnameSep + f.Name)
	defer leave()
	m, err := g.member(f.Name)
	g.fail(err)
	a := binAt{depth: depthTwo, t: f.Type, site: binSite{owner: owner, field: f.Name}, n: 1, kept: g.bin.kept[m]}
	store := g.bin.recv.store(f.Name, m, f.Type, g.optField(f), g.boxed[f])
	write := g.binChild
	if f.Enc == types.EncBits {
		write = func(a binAt) { g.binChildWith(a, (*gen).binBitsMask) }
	}
	_, values, defines := g.pl.DefineValue(f)
	if defines {
		a.define = g.binDefineSink(f, g.bin.recv.prefix+values)
	}
	g.binSlot(a, s, store, write, f.Type.NoneArgs)
	if defines && f.Optional && f.Type.Kind == types.List {
		g.c.textf(depthTwo, binDefineResetText, fmt.Sprintf(binBitFormat, s.Presence), g.bin.recv.prefix+values)
	}
}

// binDefineSink is where the define values of a field's refs into a load.defines table go, values its member (CODEGEN.md §5.8): the member, its emplaced optional, each a list's appended value; an optional list's values are emplaced before its read, reset when it is absent.
func (g *gen) binDefineSink(f *ir.Field, values string) string {
	switch {
	case f.Type.Kind != types.List && !f.Optional:
		return values
	case f.Type.Kind != types.List:
		return values + emplaceCall
	case !f.Optional:
		return values + emplaceBackCall
	}
	g.c.linef(depthTwo, assignFormat, values, binEmptyValues)
	return fmt.Sprintf(derefFormat, values) + emplaceBackCall
}

// binStored reads a stored function's data: a result without parameter from the bit area or as its value, its outer `?` removed; a lookup's cells per §4.12, one level below (BINARY.md §4.5, §4.12).
func (g *gen) binStored(fn *ir.ExportFn, s binwire.Slot, owner string) {
	leave := g.enter(g.at + qnameSep + fn.Name)
	defer leave()
	m, err := g.member(fn.Name)
	g.fail(err)
	t, optional := resultType(fn.Result)
	site := binSite{owner: owner, field: dollar + fn.Name}
	if fn.Kind == ir.FnLookup {
		g.binCells(binAt{depth: depthTwo, t: t, dst: g.bin.recv.prefix + m, site: site, n: 1}, fn, optional)
		return
	}
	store := g.bin.recv.store(fn.Name, m, t, optFn(fn), false)
	g.binSlot(binAt{depth: depthTwo, t: t, site: site, n: 1, kept: g.bin.kept[m]}, s, store, g.binChild, nil)
}

// binSlot reads a field's or result's slot into store: its bits, else its value through write when present.
func (g *gen) binSlot(a binAt, s binwire.Slot, store binStore, write func(binAt), nones []*ir.Source) {
	present := fmt.Sprintf(binBitFormat, s.Presence)
	switch {
	case s.Value >= 0:
		guard := ""
		if s.Presence >= 0 {
			guard = present
		}
		g.binNoteNone(a, nones, binAreaOffset, guard)
		store.bit(g, a.depth, s)
	case s.Presence >= 0:
		store.optional(g, a, present, write)
	default:
		a.dst = store.dst
		write(a)
	}
}
