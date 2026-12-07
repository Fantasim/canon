package binwire

import (
	"reflect"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// MemberScope is what a type argument reads where a dependent value stands: the holding record, the enclosing
// application's arguments and the keys of the dependent maps holding it, innermost last.
type MemberScope struct {
	Holder *value.Record
	Params []value.Value
	Keys   []value.Value
}

// MemberIn is the discriminant member Encode writes for v, the dependent value of type t, in scope sc.
func MemberIn(pkg *ir.Package, sc MemberScope, t *ir.TypeRef, v value.Value) (int, error) {
	e := newEncoder("", pkg, nil)
	e.sc = scope{rec: sc.Holder, params: sc.Params, keys: sc.Keys}
	d, ok := t.Named.(*ir.Dependent)
	if !ok || d.DiscParam < 0 || d.DiscParam >= len(t.Args) {
		return 0, ErrInternal
	}
	args, err := e.depArgs(t.Args, d.DiscParam)
	if err != nil {
		return 0, err
	}
	m, _, err := e.member(d, args, v)
	return int(m), err
}

// Reencode is Encode of the value doc rebuilds, each dependent tag taken from doc (BINARY.md §8).
func Reencode(doc *Doc) ([]byte, error) {
	b, err := doc.rebuild()
	if err != nil {
		return nil, err
	}
	v := *doc.v
	v.V = b.root
	pkg := &ir.Package{Name: doc.v.Name, Fns: doc.fns}
	if len(doc.fns) > 0 {
		pkg.FnsValue = doc.v.Name
	}
	e := newEncoder(v.Name, pkg, methodsOf(b.dollars))
	e.tags = b.tags
	return e.file(&v, doc.fns, b.fns)
}

// DecodeSized is Decode of file claimed n bytes long, so that no slice of n bytes is made.
func DecodeSized(file []byte, n int64, p *ir.Package, v *ir.Value) (*Doc, error) {
	return decode(reading{file: file, n: n, p: p, v: v})
}

// AllocFactor is Decode's S for a file of v of package p (BINARY.md §7; ADR-0028 §9.5's rule over binwire's node sizes, as the allocator charges them): over every position of v's type, the bytes Decode allocates for an element at its smallest encoding per byte of it, which is 8 times an element written in one bit and the element itself for one written in one byte.
func AllocFactor(p *ir.Package, v *ir.Value) int {
	w := &weigher{node: int(reflect.TypeFor[Node]().Size()), seen: map[any]bool{}, sizes: map[any]weight{}}
	w.visit(&v.Type)
	if t := &v.Type; t.Kind == types.List || t.Kind == types.Table {
		e := w.size(t.Elem)
		w.note(weight{e.mem + w.rowExtra(), e.bits + 32})
	}
	if v.Name == p.FnsValue {
		for _, fn := range storedFns(p.Fns) {
			w.stored(fn)
		}
	}
	return charged(w.s)
}

// charged is what Go's allocator charges for n bytes of allocations of 56 bytes or more, size classes included (BINARY.md §7): at most 5/4 of n, since a class wastes at most 1/4 (64 for one 56-byte Node is 8/7, 4,864 for 4,097 is 1.19) and an allocation past 32 KiB is whole 8 KiB pages (40,960 for 32,776 is 1.25).
func charged(n int) int { return (n*5 + 3) / 4 }

// weight is a value's memory in Decode and its encoding's size in bits.
type weight struct{ mem, bits int }

// weigher walks a type's positions; s is the most bytes per byte seen.
type weigher struct {
	node  int
	s     int
	seen  map[any]bool
	sizes map[any]weight
}

// note records an element: its bytes per byte, a value of no bit counting one.
func (w *weigher) note(x weight) {
	bits := max(x.bits, 1)
	w.s = max(w.s, (x.mem*8+bits-1)/bits)
}

// rowExtra is a top-level row's own cost besides its value: its slot in Doc.Rows (doubling), its key column entry,
// its order entry, its key node and its retired flag.
func (w *weigher) rowExtra() int {
	return 2*w.node + int(reflect.TypeFor[keyOf]().Size()) + 8 + w.node + 1
}

// keyExtra is a map's or nested table's key's cost for the repeat check: its dump (at most 3 bytes per key byte,
// allocated twice as it grows), its slot in texts and starts, its index in the sort.
func keyExtra(keyBits int) int { return 2*(3*(keyBits+7)/8+8) + 16 + 8 + 8 }

// size is the weight of a value of t at its smallest encoding, written as a value (BINARY.md §4).
func (w *weigher) size(t *ir.TypeRef) weight {
	switch t.Kind {
	case types.Float:
		return weight{w.node, t.Bits}
	case types.Ref:
		return weight{2 * w.node, 8}
	case types.Record, types.Variant, types.Case:
		return w.classSize(t)
	case types.TypeApp:
		return w.depSize(t)
	}
	return weight{w.node, 8}
}

// depSize is a dependent value at its smallest arm: its node, its tag's node and its arm value.
func (w *weigher) depSize(t *ir.TypeRef) weight {
	d, ok := t.Named.(*ir.Dependent)
	least := weight{w.node, 8}
	for i, b := range d.Branches {
		if a := w.size(&b.Type); ok && (i == 0 || a.bits < least.bits) {
			least = a
		}
	}
	return weight{2*w.node + least.mem, 8 + least.bits}
}

// classSize is a record, case or variant at its smallest: its node and kids, its bit area and its body.
func (w *weigher) classSize(t *ir.TypeRef) weight {
	key := any(t.Named)
	if t.Case != nil {
		key = t.Case
	}
	if x, ok := w.sizes[key]; ok {
		return x
	}
	w.sizes[key] = weight{w.node, 8}
	var x weight
	switch n := t.Named.(type) {
	case *ir.Record:
		x = w.class(n.Fields, n.Methods)
	case *ir.Variant:
		for i, c := range n.Cases {
			if cx := w.class(c.Fields, c.Methods); i == 0 || cx.bits < x.bits {
				x = cx
			}
		}
		x.bits += 8
	}
	if t.Case != nil {
		x = w.class(t.Case.Fields, t.Case.Methods)
	}
	w.sizes[key] = x
	return x
}

// class is a record's or case's node, its kids at their smallest (a Bool or absent optional a node of one bit), its
// bit area and body.
func (w *weigher) class(fields []*ir.Field, fns []*ir.ExportFn) weight {
	plan := PlanOf(fields, fns)
	x := weight{w.node, (plan.Bits + 7) / 8 * 8}
	for _, s := range plan.Slots {
		if s.Presence >= 0 || s.Value >= 0 {
			x.mem += w.node
			continue
		}
		t := &s.Field.Type
		if s.Fn != nil {
			t = &s.Fn.Result
		}
		k := w.size(t)
		x.mem, x.bits = x.mem+k.mem, x.bits+k.bits
	}
	for _, fn := range storedFns(fns) {
		if len(fn.Params) > 0 {
			k := w.lookup(fn)
			x.mem, x.bits = x.mem+k.mem, x.bits+k.bits
		}
	}
	return x
}

// lookup is a lookup's node, its domains' nodes and keys, its cell list and its cells (BINARY.md §4.12).
func (w *weigher) lookup(fn *ir.ExportFn) weight {
	x := weight{w.node + (len(fn.Params)+1)*w.node + len(fn.Params)*int(reflect.TypeFor[readDomain]().Size()), 0}
	cells := 1
	for i, p := range fn.Params {
		n := len(readerDomain(fn, i))
		switch p.Type.Kind {
		case types.Enum:
			if en, ok := p.Type.Named.(*ir.Enum); ok {
				n = len(en.Members)
			}
		case types.Bool:
			n = 2
		case types.Int:
			x.mem, x.bits = x.mem+w.node, x.bits+16
		default:
			x.mem += n * (2*w.node + int(reflect.TypeFor[keyOf]().Size()) + 8)
			x.bits += 8 + n*8
		}
		cells *= n
	}
	opt, base := optionalOf(&fn.Result)
	if opt || base.Kind == types.Bool {
		return weight{x.mem + cells/8 + 1, x.bits + cells}
	}
	c := w.size(base)
	return weight{x.mem + cells*c.mem, x.bits + cells*c.bits}
}

// stored notes a stored fn's data and visits its result's positions.
func (w *weigher) stored(fn *ir.ExportFn) {
	if len(fn.Params) > 0 {
		w.note(w.lookup(fn))
	}
	_, base := optionalOf(&fn.Result)
	w.visit(base)
}

// visit notes every element at or below t once per type.
func (w *weigher) visit(t *ir.TypeRef) {
	if t == nil {
		return
	}
	w.note(w.size(t))
	key := any(t)
	if t.Named != nil {
		key = t.Named
	}
	if w.seen[key] && t.Kind != types.Optional && t.Kind != types.List {
		return
	}
	w.seen[key] = true
	w.below(t)
}

// below visits the positions one step below t: elements, keys and values, fields, results, arms, a union's base.
func (w *weigher) below(t *ir.TypeRef) {
	switch t.Kind {
	case types.Optional, types.LitUnion:
		w.visit(t.Elem)
		in := w.size(t.Elem)
		w.note(weight{w.node + in.mem, 8 + in.bits})
	case types.List:
		w.elems(t)
	case types.Map, types.DepMap, types.Table:
		w.entries(t)
	case types.Record, types.Variant, types.Case:
		w.fields(t)
	case types.TypeApp:
		if d, ok := t.Named.(*ir.Dependent); ok {
			for _, b := range d.Branches {
				w.visit(&b.Type)
				a := w.size(&b.Type)
				w.note(weight{2*w.node + a.mem, 8 + a.bits})
			}
		}
	}
}

// elems notes a list's element and its key's check (a keyed list's key and first byte).
func (w *weigher) elems(t *ir.TypeRef) {
	opt, inner := optionalOf(t.Elem)
	if inner.Kind == types.Bool && !opt {
		return
	}
	w.visit(inner)
	if t.KeyedBy != nil {
		e := w.size(inner)
		w.note(weight{e.mem + int(reflect.TypeFor[keyOf]().Size()) + 8 + 8, e.bits})
	}
}

// entries notes a map's or nested table's entry: its key, its value (a slot reserved for a value of no node), its
// key's check.
func (w *weigher) entries(t *ir.TypeRef) {
	key := &ir.TypeRef{Kind: types.String}
	if t.Kind != types.Table {
		key = t.Key
	}
	w.visit(key)
	w.visit(t.Elem)
	k, v := w.size(key), w.size(t.Elem)
	if opt, inner := optionalOf(t.Elem); opt || inner.Kind == types.Bool {
		v = weight{w.node, 1}
	}
	if t.Kind == types.Table {
		v.bits++
	}
	w.note(weight{k.mem + max(v.mem, w.node) + keyExtra(k.bits), k.bits + v.bits})
}

// fields notes a record's, case's or variant's cases' fields and stored fns: a Bool or absent optional one bit.
func (w *weigher) fields(t *ir.TypeRef) {
	var classes [][]*ir.Field
	var fns [][]*ir.ExportFn
	switch n := t.Named.(type) {
	case *ir.Record:
		classes, fns = append(classes, n.Fields), append(fns, n.Methods)
	case *ir.Variant:
		for _, c := range n.Cases {
			classes, fns = append(classes, c.Fields), append(fns, c.Methods)
		}
	}
	if t.Case != nil {
		classes, fns = append(classes, t.Case.Fields), append(fns, t.Case.Methods)
	}
	for i, fields := range classes {
		for _, f := range fields {
			if f.Input != nil {
				continue
			}
			if opt, base := optionalOf(&f.Type); opt || f.Optional || base.Kind == types.Bool {
				w.note(weight{w.node, 1})
			}
			_, base := optionalOf(&f.Type)
			w.visit(base)
		}
		for _, fn := range storedFns(fns[i]) {
			w.stored(fn)
		}
	}
}

// RemoveCheck removes variant's checks from the decoder until restore is called (ADR-0028 §9.6 Decision 4, TestPlantedCheck).
func RemoveCheck(variant string) (restore func()) {
	removedCheck.Store(&variant)
	return func() { removedCheck.Store(nil) }
}
