package gogen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// hop is one step of a path of self: the storage it reads, of type t, and how its absence is marked: a presence flag's storage, or nil for an optional record (CODEGEN.md §4.3).
type hop struct {
	store, ok string
	nilable   bool
	t         ir.TypeRef
	bit       int // the presence bit that marks it, noBit for a flag or none (CODEGEN.md §6.1)
}

// storageRead is the argument or arguments of read i of self, taken off its storage: `(x T, xOk bool)` for an optional path (CONFORMANCE.md §2.3).
func (g *gen) storageRead(sb *strings.Builder, b *body, p *pure, i int) []string {
	r := p.fn.Reads[i]
	hops := g.hops(b, r.Path)
	if len(hops) == 0 {
		return []string{nilLit}
	}
	if !r.Optional {
		steps := []string{selfRecv}
		for _, h := range hops {
			steps = append(steps, h.store)
		}
		return []string{g.toPure(hops[len(hops)-1].t, strings.Join(steps, dot))}
	}
	v, ok := p.plan.Locals[r.Name], p.plan.OKs[i]
	fmt.Fprintf(sb, varFormat, v, g.pureType(r.Type))
	fmt.Fprintf(sb, varFormat, ok, goBool)
	g.optionalRead(sb, p, hops, v, ok)
	return []string{v, ok}
}

// optionalRead assigns v and ok through a path with an optional step: each optional record is
// tested for nil, the last step's flag is ok.
func (g *gen) optionalRead(sb *strings.Builder, p *pure, hops []hop, v, ok string) {
	cur, depth := selfRecv, 0
	for _, h := range hops[:len(hops)-1] {
		step := cur + dot + h.store
		if !h.nilable {
			cur = step
			continue
		}
		cur = p.temp(g, tempElem)
		fmt.Fprintf(sb, ifBindFormat, cur, step, cur)
		depth++
	}
	last := hops[len(hops)-1]
	present := trueLit
	switch {
	case last.bit >= 0:
		present = fmt.Sprintf(presentReadFormat, cur, ir.GoPresentBits, last.bit/bitsPerByte, last.bit%bitsPerByte)
	case last.ok != "":
		present = cur + dot + last.ok
	case last.nilable:
		g.failf(ErrMalformed, "an optional read of a record or variant in %s", g.at)
	}
	fmt.Fprintf(sb, assignPairFormat, v, ok, g.toPure(last.t, cur+dot+last.store), present)
	sb.WriteString(strings.Repeat(closeBrace, depth))
}

// hops resolves a path: its first step a field or a precomputed method of self, the next ones
// fields of the record the step before holds.
func (g *gen) hops(b *body, path []string) []hop {
	if len(path) == 0 {
		g.failf(ErrMalformed, "a read of self without a path in %s", g.at)
		return nil
	}
	fields, cur := b.fields, b
	out := make([]hop, 0, len(path))
	for i, seg := range path {
		f := ir.FieldNamed(fields, seg)
		switch {
		case f != nil:
			out = append(out, slotHop(g.names.Slot(f), slotBit(cur, f, nil)))
		case i == 0 && ir.MethodNamed(b.methods, seg) != nil:
			fn := ir.MethodNamed(b.methods, seg)
			out = append(out, slotHop(g.names.MethodSlot(fn), slotBit(cur, nil, fn)))
		default:
			g.failf(ErrMalformed, "a read of %s, which %s does not hold, in %s", strings.Join(path, dot), b.canon, g.at)
			return nil
		}
		if rec, ok := out[i].t.Named.(*ir.Record); ok && out[i].t.Kind == types.Record {
			fields, cur = rec.Fields, g.bodyOf(rec)
		} else {
			fields, cur = nil, nil
		}
	}
	return out
}

// slotHop reads a slot's main storage; its bit or its flag when it has one (CODEGEN.md §4.3, §6.1).
func slotHop(s ir.GoSlot, bit int) hop {
	h := hop{store: s.Store, t: s.T, nilable: s.Optional && !s.OK, bit: bit}
	if s.OK {
		h.ok = s.OKStore
	}
	return h
}
