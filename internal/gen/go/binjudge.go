package gogen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binRec is the record or case whose fields a reader reads (BINARY.md §6.3): its body and receiver, the local holding its first pending record-end refusal (written once used), and the local holding its bit area's first byte ("" in a part, which cannot name it).
type binRec struct {
	b      *body
	recv   string
	later  string
	areaAt string
	used   bool
}

// binLater writes the record-end refusal refuse, kept when cond holds and no earlier one is: the record's values are judged in encoding order once its fields are read, after any fault of a later field (BINARY.md §6.3). The arguments a value's type reads are earlier fields (TYPES.md §11.1), so each judgment is known when its value is read; only its report waits.
func (g *gen) binLater(sb *strings.Builder, rec *binRec, cond, refuse string) {
	if rec == nil || cond == "" {
		return
	}
	rec.used = true
	fmt.Fprintf(sb, binLaterFormat, rec.later, cond, refuse)
}

// binNoneArgs notes a value at the offset off whose type srcs make Never when one reads none, along a path inside its record (TYPES.md §11.6, BINARY.md §6.3 `noneArg`); off is bound when first needed, "" for the next item. It reports whether it judged one.
func (g *gen) binNoneArgs(sb *strings.Builder, srcs []*ir.Source, at binAt, off string) bool {
	var conds []string
	for i := range srcs {
		if path, inside := binPathIn(at.binds, srcs, i); inside {
			if c := g.binNoneCond(at.rec, path); c != "" {
				conds = append(conds, c)
			}
		}
	}
	if len(conds) == 0 {
		return false
	}
	if off == "" {
		off = g.binOffset(sb)
	}
	g.binLater(sb, at.rec, strings.Join(conds, orSep), g.binRefuse(off, binNoneArgVariant, at.site))
	return true
}

// binPathIn is the wire path in the current record that argument i of args reads, binds the arguments of the dependent values enclosing it in that record, innermost last: an ArgField source's own; an ArgParam source followed through the enclosing dependent's arguments to theirs; a record parameter, a map key or no binding is not one (BINARY.md §6.3).
func binPathIn(binds [][]*ir.Source, args []*ir.Source, i int) ([]string, bool) {
	var path []string
	for level := len(binds); i >= 0 && i < len(args); {
		s := args[i]
		path = append(slices.Clone(s.WirePath), path...)
		if s.From == types.ArgField {
			return path, true
		}
		if s.From != types.ArgParam || level == 0 {
			break
		}
		level--
		args, i = binds[level], s.Param
	}
	return nil, false
}

// binNode is a stored field the wire path segs names from a record's receiver, through records only: its slot, the expression of the record holding it, and the conditions that each record on the way is present; nil when the path leaves the record (through a variant, a ref, or another package's record, whose storage the reader cannot read).
func (g *gen) binNode(rec *binRec, segs []string) (*slot, string, []string) {
	if rec == nil {
		return nil, "", nil
	}
	b, recv := rec.b, rec.recv
	var present []string
	for {
		s := binWireSlot(b, segs)
		if s == nil {
			return nil, "", nil
		}
		segs = segs[len(s.src.WirePath):]
		if len(segs) == 0 {
			return s, recv, present
		}
		r, ok := s.T.Named.(*ir.Record)
		if !ok || s.T.Kind != types.Record || r.Pkg != g.p.Name || b.foreign {
			return nil, "", nil
		}
		recv = recv + dot + s.Store
		present = append(present, recv+nilTest)
		b = g.bodyOf(r)
	}
}

// binWireSlot is the stored field slot of b whose wire path starts segs, nil for none.
func binWireSlot(b *body, segs []string) *slot {
	for _, s := range b.slots {
		f := s.src
		if s.fn != nil || f == nil || s.isInput() {
			continue
		}
		if n := len(f.WirePath); n > 0 && n <= len(segs) && slices.Equal(f.WirePath, segs[:n]) {
			return s
		}
	}
	return nil
}

// binNoneCond is the condition that the field at path reads none: the records on the way present and the field, optional, absent; "" when it never reads none here.
func (g *gen) binNoneCond(rec *binRec, path []string) string {
	s, recv, present := g.binNode(rec, path)
	if s == nil || !s.Optional {
		return ""
	}
	return strings.Join(append(present, not+lparen+g.binPresent(s, recv)+rparen), andSep)
}

// binPresent is the expression reporting slot s present on recv: its presence bit or flag, or a pointer that is not nil.
func (g *gen) binPresent(s *slot, recv string) string {
	if s.needsOK() {
		return presentRead(s, recv)
	}
	return recv + dot + s.Store + nilTest
}

// binArmJudge notes, for its record's end, a dependent value whose discriminant's path stays in the record: its tag m, read at off, differs from the member the discriminant holds (`armMismatch`, naming that member). A discriminant across a ref, a variant or none is not judged: the tag is the arm (BINARY.md §4.11, §6.3; D10).
func (g *gen) binArmJudge(sb *strings.Builder, t ir.TypeRef, at binAt, off, m string) bool {
	d, ok := t.Named.(*ir.Dependent)
	if !ok {
		return false
	}
	path, inside := binPathIn(at.binds, t.Args, d.DiscParam)
	if !inside || at.rec == nil {
		return false
	}
	s, recv, present := g.binNode(at.rec, append(path, d.DiscPath...))
	if s == nil || d.Disc == nil {
		return false
	}
	x := recv + dot + s.Store
	ord, want := g.binDiscOrdinal(sb, s.T, x)
	if ord == "" {
		return false
	}
	cond := append(present, m+binDiffers+ord)
	if s.Optional {
		cond = append(cond, g.binPresent(s, recv))
	}
	g.binLater(sb, at.rec, strings.Join(cond, andSep), g.binRefuse(off, binArmMismatchVariant, at.site, want))
	return true
}

// binDiscOrdinal is the ordinal of the discriminant x of type t, an int, and the Go expression of its member's name: an enum member's position, a @codes member's rank (binRanks), a Bool's 0 or 1; "" for another type.
func (g *gen) binDiscOrdinal(sb *strings.Builder, t ir.TypeRef, x string) (string, string) {
	e, ok := t.Named.(*ir.Enum)
	switch {
	case t.Kind == types.Bool:
		o := g.temp(tempMember)
		fmt.Fprintf(sb, binBoolOrdinalFormat, o, x)
		return o, fmt.Sprintf(binBoolNameFormat, o)
	case t.Kind != types.Enum || !ok:
		return "", ""
	case g.opaqueEnum(e):
		return goInt + lparen + x + dot + positionMethod + callSuffix + rparen, x + dot + ir.GoString + callSuffix
	}
	if rank := g.binRankName(e); rank != "" {
		return rank + binRankCall + x + rparen, x + dot + ir.GoString + callSuffix
	}
	table := g.names.TableName(ir.GoTableMembers, g.goName(e)) + binWholeArray
	if e.Pkg != g.p.Name {
		table = g.names.MembersVar(e) + callSuffix
	}
	return g.use(slicesPkg, slicesPkg) + binIndexCall + table + listSep + x + rparen, x + dot + ir.GoString + callSuffix
}

// binRankName is the rank of a @codes enum's member by its code, "" for an enum ranked by its position or its members table: this package's enumRank_<E>, another package's rank<Pkg><E> (BINARY.md §5.5).
func (g *gen) binRankName(e *ir.Enum) string {
	switch {
	case !g.names.RanksEnum(e):
		return ""
	case e.Pkg == g.p.Name:
		return g.names.TableName(ir.GoTableRank, g.goName(e))
	}
	return g.names.RankVar(e)
}

// binRanks writes the rank of each @codes enum whose members' order a data reader compares, this package's then another package's (BINARY.md §5.5; ir.RanksEnum): a table built once from the enum's members.
func (g *gen) binRanks() {
	write := func(e *ir.Enum, name, members string) {
		g.printf(binRankFormat, name, g.typeName(e), g.use(syncPkg, syncPkg), g.ownRT(), members)
	}
	for _, t := range g.p.Types {
		if e, ok := t.(*ir.Enum); ok && g.names.RanksEnum(e) {
			write(e, g.binRankName(e), g.names.TableName(ir.GoTableMembers, g.goName(e))+binWholeArray)
		}
	}
	for _, e := range g.names.ForeignEnums() {
		if name := g.binRankName(e); name != "" {
			write(e, name, g.names.MembersVar(e)+callSuffix)
		}
	}
}
