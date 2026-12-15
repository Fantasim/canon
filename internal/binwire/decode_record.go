package binwire

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// record is a record value: its bit area, its fields, its stored functions (BINARY.md §4.5).
func (d *decoder) record(t *ir.TypeRef) (Node, error) {
	rec, ok := t.Named.(*ir.Record)
	if !ok {
		return Node{}, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	return d.class(rec, classOf{fields: rec.Fields, fns: rec.Methods, owner: d.ownerName(rec.Pkg, rec.Name)})
}

// variant is its case's ordinal, below the case count (`case`), then the case's fields (BINARY.md §4.6).
func (d *decoder) variant(t *ir.TypeRef) (Node, error) {
	vt, ok := t.Named.(*ir.Variant)
	if !ok {
		return Node{}, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	ord, at, err := d.ordinal(len(vt.Cases), vCase, t)
	d.noteItem(at, lsCase, ord)
	if err != nil {
		return Node{}, err
	}
	c := vt.Cases[ord]
	n, err := d.class(c, caseClass(d, vt, c))
	return Node{form: formVariant, n: ord, kids: []Node{n}}, err
}

// caseValue is a value of a case type: the case's fields, no ordinal (BINARY.md §4.6).
func (d *decoder) caseValue(t *ir.TypeRef) (Node, error) {
	vt, ok := t.Named.(*ir.Variant)
	if !ok || t.Case == nil {
		return Node{}, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	return d.class(t.Case, caseClass(d, vt, t.Case))
}

// classOf is what a record or case value is read with: its fields, its export fns, its owner in a site.
type classOf struct {
	fields []*ir.Field
	fns    []*ir.ExportFn
	owner  string
}

// caseClass is case c of variant vt, owned `<Variant>.<case>` in a site (BINARY.md §6.5).
func caseClass(d *decoder, vt *ir.Variant, c *ir.Case) classOf {
	return classOf{fields: c.Fields, fns: c.Methods, owner: d.ownerName(vt.Pkg, vt.Name) + siteDot + c.Name}
}

// class reads the bit area whole, then each non-input field and each stored fn, then judges each value they hold whose type reads arguments in this record: none of them none, a dependent tag the member its discriminant holds (BINARY.md §6.3). The node holds the fields, then the stored results.
func (d *decoder) class(key any, c classOf) (Node, error) {
	plan := d.plans.of(key, c.fields, c.fns)
	area, err := d.bitArea(plan)
	if err != nil {
		return Node{}, err
	}
	stored := storedFns(c.fns)
	kids := make([]Node, 0, len(plan.Slots)+len(stored))
	outer, binds := d.deps, d.binds
	d.deps, d.binds = nil, nil
	defer func() { d.deps, d.binds = outer, binds }()
	slot := 0
	for _, f := range c.fields {
		if f.Input != nil {
			continue
		}
		n, err := d.field(f, plan.Slots[slot], area, c.owner)
		if err != nil {
			return Node{}, err
		}
		kids, slot = append(kids, n), slot+1
	}
	written := len(kids)
	for _, fn := range stored {
		n, err := d.storedFn(fn, plan, &slot, area, c.owner)
		if err != nil {
			return Node{}, err
		}
		kids = append(kids, n)
	}
	node := Node{form: formRecord, n: int64(written), kids: kids}
	return node, d.armsMatch(c, node)
}

// areaBits is a record's bit area and its first byte.
type areaBits struct {
	bits []byte
	at   int
}

// bitArea is the record's bit area, checked whole at its first byte: within the row (`truncated`), no bit past it
// (`bitSet`), no absent Bool's value bit (`absentBit`), then no optional Never field's or stored result's
// presence bit (`neverPresent`, DECISIONS 690).
func (d *decoder) bitArea(plan *Plan) (areaBits, error) {
	area, at, err := d.cur.bitSet(plan.Bits)
	if err != nil {
		return areaBits{}, err
	}
	for _, s := range plan.Slots {
		if s.Presence >= 0 && s.Value >= 0 && !bitAt(area, s.Presence) && bitAt(area, s.Value) && kept(vAbsentBit) {
			return areaBits{}, refuseAt(vAbsentBit, int64(at))
		}
	}
	for _, s := range plan.Slots {
		if s.never() && bitAt(area, s.Presence) && kept(vNeverPresent) {
			return areaBits{}, refuseAt(vNeverPresent, int64(at))
		}
	}
	if plan.Bits > 0 {
		d.noteItem(at, lsBitArea, int64(plan.Bits))
	}
	return areaBits{bits: area, at: at}, nil
}

// field is one non-input field: a Bool from the bit area, judged at the area's first byte when an argument reading none makes its type Never (BINARY.md §6.3), none for an absent optional, else its value one level below, an `enc=bits` field as its mask; a field of a ref into a load.defines table, or of a list of them, has its refs looked up (CODEGEN.md §5.8).
func (d *decoder) field(f *ir.Field, s Slot, area areaBits, owner string) (Node, error) {
	if s.Presence >= 0 && !bitAt(area.bits, s.Presence) {
		return noneNode(), nil
	}
	defer d.leave(d.enter(owner, f.Name))
	d.site.big = f.BigInt
	if s.Value >= 0 {
		d.noteNoneArgs(f.Type.NoneArgs, area.at)
		return boolNode(bitAt(area.bits, s.Value)), nil
	}
	if f.Enc == types.EncBits {
		err := d.down(fieldStep(f.Name), &f.Type)
		defer d.up()
		if err != nil {
			return Node{}, err
		}
		return d.bitsMask(&f.Type)
	}
	outer := d.atDefine(f.Type)
	n, err := d.child(&f.Type, fieldStep(f.Name))
	d.define = outer
	return n, err
}

// storedFn is a stored fn's data: a result without parameter from the bit area or as its value, its outer `?` removed; a lookup per §4.12, one level below.
func (d *decoder) storedFn(fn *ir.ExportFn, plan *Plan, slot *int, area areaBits, owner string) (Node, error) {
	defer d.leave(d.enter(owner, stepFn+fn.Name))
	d.site.big = fn.BigInt
	if len(fn.Params) > 0 {
		err := d.down(fnStep(fn.Name), nil)
		defer d.up()
		if err != nil {
			return Node{}, err
		}
		return d.lookup(fn)
	}
	s := plan.Slots[*slot]
	*slot++
	if s.Presence >= 0 && !bitAt(area.bits, s.Presence) {
		return noneNode(), nil
	}
	if s.Value >= 0 {
		return boolNode(bitAt(area.bits, s.Value)), nil
	}
	_, base := optionalOf(&fn.Result)
	return d.child(base, fnStep(fn.Name))
}

// bitsMask is an `enc=bits` list: the uvarint of its members' codes' OR, at most 2^63 − 1 with every bit some member's code (`bitsMask`); its members in ascending code order (BINARY.md §4.2), then its count refinement.
func (d *decoder) bitsMask(t *ir.TypeRef) (Node, error) {
	en, ok := t.Elem.Named.(*ir.Enum)
	if !ok {
		return Node{}, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	mask, at, err := d.cur.uvarint()
	if err != nil {
		return Node{}, err
	}
	byCode := membersByCode(en)
	var kids []Node
	rest := mask
	for _, m := range byCode {
		c := toUint64(en.Members[m].Code)
		if c > 0 && mask&c == c {
			kids, rest = append(kids, scalar(formEnum, int64(m))), rest&^c
		}
	}
	if (mask > maxMask || rest != 0) && kept(vBitsMask) {
		return Node{}, refuseAt(vBitsMask, int64(at))
	}
	node := Node{form: formBits, kids: kids}
	d.noteNode(at, node)
	return node, d.refineLength(t, at, int64(len(kids)), vElementCount)
}

// membersByCode are an enum's member indices with a code, in ascending code order.
func membersByCode(en *ir.Enum) []int {
	var out []int
	for i, m := range en.Members {
		if m.Code > 0 {
			out = append(out, i)
		}
	}
	slices.SortStableFunc(out, func(a, b int) int { return cmp.Compare(en.Members[a].Code, en.Members[b].Code) })
	return out
}
