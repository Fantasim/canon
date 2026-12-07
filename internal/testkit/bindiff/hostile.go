package bindiff

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// Case is one file of the directed hostile set (ADR-0028 §9.2's last column, §9.6): its name, `<variant>.<operator>` or `tie.<first>.<second>`, its bytes, the mode it is directed at, and the variant binwire.Verdict, in that mode with no held table, refuses it with first.
type Case struct {
	Name string
	File []byte
	Mode binwire.Mode
	Want string
}

// Hostile is the directed hostile set of file, a file of value v of package p that binwire.Verdict accepts (ADR-0028 §9.6), else ErrNotGood: each directed operator of §9.2's table applied to it, framing fixed and checksums resealed unless the operator leaves them stale, kept once per variant it gives first and operator; the TypeScript-only refusals in TypeScript mode; one file per tie of the total order (TestFirstErrorOrder's pairs) that the file has room for. It holds no file for `length` by §6.1 step 1 (a sparse file, for readers given a path), `noValue`, `attachLength` or `fetchLength` (their own tests), the tie of a size past 2^30 before the magic (a claimed length), or `unknownValue` through a held table (it reads with none held).
func Hostile(file []byte, p *ir.Package, v *ir.Value) ([]Case, error) {
	h, err := newHostile(file, p, v)
	if err != nil {
		return nil, err
	}
	for _, c := range directed {
		h.try(c)
	}
	for _, c := range h.itemCandidates() {
		h.try(c)
	}
	h.ties()
	return h.cases, nil
}

// hostile is one Hostile call: the value, the good file's model and listing, the strings its literal unions hold,
// the cases kept, the keys seen, and each strict variant's candidates in order, for the ties.
type hostile struct {
	p     *ir.Package
	v     *ir.Value
	base  *model
	pl    *placed
	items []item
	lits  []string
	cases []Case
	seen  map[string]bool
	gave  map[string][]candidate
}

// newHostile reads file's listing (binwire.Listing, ErrNotGood when it refuses the file) and cuts its model.
func newHostile(file []byte, p *ir.Package, v *ir.Value) (*hostile, error) {
	if p == nil || v == nil {
		return nil, errNoPackage
	}
	listing, err := binwire.Listing(file, p, v)
	if err != nil {
		return nil, fmt.Errorf(whyWrap, ErrNotGood, err)
	}
	items := parseListing(listing, len(file))
	m, err := parseModel(file)
	if err != nil {
		return nil, fmt.Errorf(whyWrap, ErrNotGood, err)
	}
	if m.sec, err = parseSections(m.middle, int(m.fixed[kindAt]), u32(file, rowCountAt), m.fixed[flagsAt], formOf(items)); err != nil {
		return nil, fmt.Errorf(whyWrap, ErrNotGood, err)
	}
	out, pl := m.write()
	if !bytes.Equal(out, file) {
		return nil, fmt.Errorf(whyWrap, ErrNotGood, errSections)
	}
	return &hostile{p: p, v: v, base: m, pl: pl, items: items, lits: literalsOf(v), seen: map[string]bool{}, gave: map[string][]candidate{}}, nil
}

// candidate is one directed file: its operator's name, its mode, its change to a copy of the good file's model,
// then its raw changes to the bytes written (each resealed unless it leaves a checksum stale); at orders a row
// change (its row, then its offset) for a tie, −1 for any other.
type candidate struct {
	name  string
	mode  binwire.Mode
	edit  func(m *model) bool
	pokes []poke
	row   int
	at    int
}

// poke is a raw change to written bytes; false when the file has no place for it.
type poke struct {
	fn    func(b []byte, pl *placed) ([]byte, bool)
	stale bool
}

// build is c applied to a copy of base; false when the file has no place for it.
func (c candidate) build(base *model) ([]byte, bool) {
	m := base.clone()
	if c.edit != nil && !c.edit(m) {
		return nil, false
	}
	b, pl := m.write()
	for _, pk := range c.pokes {
		var ok bool
		if b, ok = pk.fn(b, pl); !ok {
			return nil, false
		}
		if !pk.stale {
			b = Reseal(b)
		}
	}
	return b, true
}

// try keeps c's file when binwire.Verdict refuses it first with a variant this file's set has no case of from c's
// operator yet; a TypeScript candidate only for a TypeScript-only variant.
func (h *hostile) try(c candidate) {
	b, ok := c.build(h.base)
	if !ok {
		return
	}
	variant := h.variant(b, c.mode)
	if variant == "" || c.mode == binwire.TypeScript && !slices.Contains(tsOnly, variant) {
		return
	}
	if c.mode == binwire.Strict {
		h.gave[variant] = append(h.gave[variant], c)
	}
	h.keep(Case{Name: variant + dot + c.name, File: b, Mode: c.mode, Want: variant})
}

// keep adds a case under a name not taken yet.
func (h *hostile) keep(c Case) {
	if h.seen[c.Name] {
		return
	}
	h.seen[c.Name] = true
	h.cases = append(h.cases, c)
}

// variant is the variant binwire.Verdict, in mode with no held table, refuses b with first; "" when it accepts b.
func (h *hostile) variant(b []byte, mode binwire.Mode) string {
	_, err := binwire.Verdict(h.p, h.v, b, binwire.Reader{Label: h.v.Name + types.BinaryDataExt, Mode: mode})
	var r *binwire.RefusalError
	if errors.As(err, &r) {
		return r.Variant
	}
	return ""
}

// ties adds, for each pair of TestFirstErrorOrder (BINARY.md §6), a file holding a fault of each, which the total order refuses with the first: the earliest pair of candidates that compose so.
func (h *hostile) ties() {
	for _, t := range tiePairs {
		h.tie(t.first, t.second)
	}
}

// tie tries up to tieTries candidates of first, each against up to tieTries candidates of second that compose with it.
func (h *hostile) tie(first, second string) {
	as := h.gave[first]
	for _, a := range as[:min(len(as), tieTries)] {
		tried := 0
		for _, b := range h.gave[second] {
			c, ok := composed(a, b)
			if !ok || tried == tieTries {
				continue
			}
			tried++
			if file, ok := c.build(h.base); ok && h.variant(file, binwire.Strict) == first {
				h.keep(Case{Name: tieName + dot + first + dot + second, File: file, Want: first})
				return
			}
		}
	}
}

// composed is b's change then a's, a's fault earlier in the file than b's when both are row changes.
func composed(a, b candidate) (candidate, bool) {
	if a.row >= 0 && b.row >= 0 && (a.row > b.row || a.row == b.row && a.at >= b.at) {
		return candidate{}, false
	}
	edit := func(m *model) bool {
		return (b.edit == nil || b.edit(m)) && (a.edit == nil || a.edit(m))
	}
	return candidate{name: tieName, edit: edit, pokes: slices.Concat(b.pokes, a.pokes), row: -1}, true
}
