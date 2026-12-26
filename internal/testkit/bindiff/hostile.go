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

// Case is one file of the directed hostile set (ADR-0028 §9.2's last column, §9.6): its name, `<variant>.<operator>` or `tie.<first>.<second>`, its bytes, the mode it is directed at, the held set it is read with (nil but for a held ref's file), and the variant binwire.Verdict, in that mode with that held set, refuses it with first.
type Case struct {
	Name string
	File []byte
	Mode binwire.Mode
	Held binwire.Held
	Want string
}

// Without removes a variant's checks from binwire until restore is called: binwire's test hook RemoveCheck (ADR-0028 §9.6 Decision 4), which only binwire's own tests reach.
type Without func(variant string) (restore func())

// Hostile is the directed hostile set of file, a file of value v of package p that binwire.Verdict accepts (ADR-0028 §9.6), else ErrNotGood: each directed file of §9.2's table that file has room for, each under its own operator's name, framing fixed and checksums resealed unless the operator leaves them stale, kept once per variant it gives first and operator; of a file of more than one chunk, one per check of a chunk made to the last (chunks.go); a ref key no table holds, read with the package's other tables held (Case.Held); the faults at the edge of a check (edges.go); the TypeScript-only refusals in TypeScript mode; and, given without, one file per tie of the total order (Ties), kept only when, the first's checks removed, it gives the second. It holds no file for `length` by §6.1 step 1 (a sparse file, for readers given a path), `noValue`, `attachLength` or `fetchLength` (their own tests), or the tie of a size past 2^30 before the magic (a claimed length).
func Hostile(file []byte, p *ir.Package, v *ir.Value, without Without) ([]Case, error) {
	h, err := newHostile(file, p, v)
	if err != nil {
		return nil, err
	}
	h.without = without
	for _, c := range directed {
		h.try(c)
	}
	for _, c := range h.itemCandidates() {
		h.try(c)
	}
	for _, c := range lateChunks {
		h.try(c)
	}
	h.edgeCandidates()
	h.ties()
	if h.err != nil {
		return nil, h.err
	}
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
	held  binwire.Held
	cases []Case
	seen  map[string]bool
	gave  map[string][]candidate
	err   error // the first Go error binwire.Verdict gave that is no refusal

	without Without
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
	return &hostile{
		p: p, v: v, base: m, pl: pl, items: items, lits: literalsOf(v), held: ownTables(p, v),
		seen: map[string]bool{}, gave: map[string][]candidate{},
	}, nil
}

// ownTables are the tables of p but v, each with its keys: the held set a ref's directed file is read with (ADR-0028 §9.2 `unknownValue`, §9.4 R23); nil when p has none.
func ownTables(p *ir.Package, v *ir.Value) binwire.Held {
	var held binwire.Held
	for _, w := range p.Values {
		if w != v {
			held = withTable(held, p, w)
		}
	}
	return held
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
	held  bool
	// byType names the file by the integer type its range refusal states, so that each type keeps its own.
	byType bool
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
	var held binwire.Held
	if c.held {
		held = h.held
	}
	variant := h.variant(b, c.mode, held)
	name := variant + dot + c.name
	if c.byType {
		if t := h.typeOf(h.refusal(b, c.mode, held)); t != "" {
			name += dot + t
		}
	}
	switch {
	case variant == "", c.mode == binwire.TypeScript && !slices.Contains(tsOnly, variant), c.held && variant != unknownValue:
		return
	case c.mode == binwire.Strict && !c.held:
		h.gave[variant] = append(h.gave[variant], c)
	}
	h.keep(Case{Name: name, File: b, Mode: c.mode, Held: held, Want: variant})
}

// keep adds a case under a name not taken yet.
func (h *hostile) keep(c Case) {
	if h.seen[c.Name] {
		return
	}
	h.seen[c.Name] = true
	h.cases = append(h.cases, c)
}

// variant is the variant binwire.Verdict, in mode with the held set held, refuses b with first; "" when it accepts b, or fails with a Go error that is no refusal (a value with no binary form): the first such error is kept in h.err, which Hostile returns, so that a failure is never read as an accepted file.
func (h *hostile) variant(b []byte, mode binwire.Mode, held binwire.Held) string {
	if r := h.refusal(b, mode, held); r != nil {
		return r.Variant
	}
	return ""
}

// refusal is that refusal, nil where variant is "".
func (h *hostile) refusal(b []byte, mode binwire.Mode, held binwire.Held) *binwire.RefusalError {
	_, err := binwire.Verdict(h.p, h.v, b, binwire.Reader{Label: h.v.Name + types.BinaryDataExt, Mode: mode, Held: held})
	var r *binwire.RefusalError
	switch {
	case errors.As(err, &r):
		return r
	case err != nil && h.err == nil:
		h.err = fmt.Errorf(whyWrap, errVerdict, err)
	}
	return nil
}

// typeOf is the integer type an `intRange` refusal names (ERRORS.md E8154), "" for any other refusal.
func (h *hostile) typeOf(r *binwire.RefusalError) string {
	if r == nil || r.Variant != intRange || len(r.Args) == 0 {
		return ""
	}
	t, ok := r.Args[len(r.Args)-1].(fmt.Stringer)
	if !ok {
		return ""
	}
	return t.String()
}

// ties adds, for each pair of TestFirstErrorOrder (BINARY.md §6), given without, a file the total order refuses with the first and, the first's checks removed, with the second: a candidate of the first alone, else the earliest pair of candidates that compose so.
func (h *hostile) ties() {
	if h.without == nil {
		return
	}
	for _, t := range tiePairs {
		h.tie(t.First, t.Second)
	}
}

// tie tries up to tieTries candidates of first, alone, then each with up to tieTries candidates of second that compose with it.
func (h *hostile) tie(first, second string) {
	as := h.gave[first]
	for _, a := range as[:min(len(as), tieTries)] {
		if h.tieOf(a, first, second) {
			return
		}
	}
	for _, a := range as[:min(len(as), tieTries)] {
		tried := 0
		for _, b := range h.gave[second] {
			c, ok := composed(a, b)
			if !ok || tried == tieTries {
				continue
			}
			tried++
			if h.tieOf(c, first, second) {
				return
			}
		}
	}
}

// tieOf keeps c's file as the tie of first and second when it is refused with first and, first's checks removed, with second.
func (h *hostile) tieOf(c candidate, first, second string) bool {
	file, ok := c.build(h.base)
	if !ok || h.variant(file, binwire.Strict, nil) != first {
		return false
	}
	if h.variantWithout(file, first) != second {
		return false
	}
	h.keep(Case{Name: tieName + dot + first + dot + second, File: file, Want: first})
	return true
}

// variantWithout is the variant binwire refuses file with once first's checks are removed, "" when it accepts it or, its bounds no longer checked, panics or fails with a Go error: the error is dropped as the panic is, the tie skipped, and h.err is as it was.
func (h *hostile) variantWithout(file []byte, first string) (variant string) {
	restore, kept := h.without(first), h.err
	defer func() {
		restore()
		h.err = kept
		if recover() != nil {
			variant = ""
		}
	}()
	return h.variant(file, binwire.Strict, nil)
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
