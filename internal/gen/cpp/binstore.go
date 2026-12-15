package cppgen

import (
	_ "embed"
	"fmt"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The text of an optional's read and of a lookup's cells (BINARY.md §4.3, §4.5, §4.12).
var (
	//go:embed text/bin/opt_field.txt
	binOptFieldText string
	//go:embed text/bin/opt_boxed.txt
	binOptBoxedText string
	//go:embed text/bin/opt_local.txt
	binOptLocalText string
	//go:embed text/bin/cells_bits.txt
	binCellsBitsText string
	//go:embed text/bin/cells_opt.txt
	binCellsOptText string
	//go:embed text/bin/cells_each.txt
	binCellsEachText string
)

// binRecv is how a reader reaches what it fills: `out.` and its opt_t setters for a class of this package; locals named after the members for another package's, which its owner's make hook then builds (CODEGEN.md §2.8, §7.2).
type binRecv struct {
	prefix string
}

// local reports a reader of another package's class, which fills locals.
func (r binRecv) local() bool { return r.prefix == "" }

// binStore is where a reader stores one field or stored result: the lvalue of a present value, its Canon name and member, and whether opt_t or a std::unique_ptr holds it.
type binStore struct {
	recv       binRecv
	t          ir.TypeRef
	canon, m   string
	dst        string
	opt, boxed bool
}

// store is where r stores the field or result canon of member m and type t.
func (r binRecv) store(canon, m string, t ir.TypeRef, opt, boxed bool) binStore {
	return binStore{recv: r, t: t, canon: canon, m: m, dst: r.prefix + m, opt: opt && !r.local(), boxed: boxed}
}

// bit stores a Bool from the bit area: its value bit, none when its presence bit is clear (BINARY.md §4.5).
func (s binStore) bit(g *gen, depth int, slot binwire.Slot) {
	value := fmt.Sprintf(binBitFormat, slot.Value)
	if slot.Presence < 0 {
		g.c.linef(depth, assignFormat, s.dst, value)
		return
	}
	v := fmt.Sprintf(binOptBoolFormat, slot.Presence, value)
	if s.opt {
		g.c.lineAt(depth, g.optStmt(outVar, s.canon, v))
		return
	}
	g.c.linef(depth, assignFormat, s.dst, v)
}

// optional reads an optional value present when its presence bit is, through write; an absent one through its setter, so a default never survives a none (CODEGEN.md §7.2, DECISIONS D-OPTSTORE).
func (s binStore) optional(g *gen, a binAt, present string, write func(binAt)) {
	if s.t.Kind == types.Never {
		return // `Never?` holds none only, and has no storage (CODEGEN.md §7.2): its presence bit is read with the bit area
	}
	storage := g.storage(s.t)
	blank := g.blankExpr(storage, s.t.Named)
	inner := binAt{depth: a.depth + 1, t: s.t, site: a.site, n: a.n, define: a.define, kept: a.kept}
	switch {
	case s.opt: // read into a local of its storage type, which its setter takes as a present value
		v := fmt.Sprintf(binOptVarFormat, a.n)
		g.c.textf(a.depth, binOptFieldText, present, storage, v, g.blankInit(storage, s.t.Named, initBraces))
		inner.dst = v
		write(inner)
		g.c.lineAt(a.depth+1, g.optStmt(outVar, s.canon, fmt.Sprintf(moveFormat, v)))
		g.c.linef(a.depth, elseOpen)
		g.c.lineAt(a.depth+1, g.optStmt(outVar, s.canon, cppNullopt))
	case s.boxed:
		g.c.textf(a.depth, binOptBoxedText, present, s.dst, storage, blank)
		inner.dst = fmt.Sprintf(derefFormat, s.dst)
		write(inner)
	default:
		g.c.textf(a.depth, binOptLocalText, present, s.dst, blank)
		inner.dst = fmt.Sprintf(derefFormat, s.dst)
		write(inner)
	}
	g.c.linef(a.depth, closeBrace)
}

// binCells reads a lookup's cells, one level below its record, as list elements of its result type, one per combination of its domains, the first parameter varying slowest, in a loop over the domain (BINARY.md §4.12; ADR-0028 §6.6: never unrolled), each stored where its getter finds it (binCellIndex). A data emit's own lookups take enum and Bool parameters (E8013), whose domains the file does not write; another package's class may take its owner's table ids (CODEGEN.md §5.10), whose domains it writes (binDomains).
func (g *gen) binCells(a binAt, fn *ir.ExportFn, optional bool) {
	doms := g.domains(fn)
	n := cellCount(doms)
	g.c.textAt(a.depth, binChildOpenText)
	in := a.depth + 1
	g.binDomains(binAt{depth: in, site: a.site, n: a.n}, doms)
	a.site.field += callSuffix
	if n == 0 { // an empty domain: no cell, no bit (BINARY.md §4.12)
		g.c.textAt(a.depth, binChildCloseText)
		return
	}
	at := g.binCellIndex(in, a.n, doms)
	switch {
	case a.t.Kind == types.Bool && !optional:
		g.binNoteNone(binAt{depth: in, site: a.site}, a.t.NoneArgs, binOffsetExpr, "")
		g.c.textf(in, binCellsBitsText, a.n, n, a.dst, at)
	case optional:
		g.c.textf(in, binCellsOptText, a.n, n, a.dst, g.blankExpr(g.storage(a.t), a.t.Named), at)
		g.binChild(binAt{depth: in + 1, t: a.t, dst: fmt.Sprintf(binCellOptFormat, a.dst, at), site: a.site, n: a.n + 1})
		g.c.linef(in, closeBrace)
	default:
		g.c.textf(in, binCellsEachText, a.n, n)
		g.binChild(binAt{depth: in + 1, t: a.t, dst: fmt.Sprintf(binCellFormat, a.dst, at), site: a.site, n: a.n + 1})
		g.c.linef(in, closeBrace)
	}
	g.c.textAt(a.depth, binChildCloseText)
}

// binChildWith is binChild reading the value with write.
func (g *gen) binChildWith(a binAt, write binForm) {
	g.c.textAt(a.depth, binChildOpenText)
	inner := a
	inner.depth++
	write(g, inner)
	g.c.textAt(a.depth, binChildCloseText)
}
