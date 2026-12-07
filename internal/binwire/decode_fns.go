package binwire

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// readDomain is one parameter's domain as the file writes it: its node, its count and, for a ref, its keys.
type readDomain struct {
	node  Node
	count uint64
	lo    int64
	at    int
	keys  []keyOf
	where []int
}

// lookup is a stored function with parameters (BINARY.md §4.12, §6.3): its domains in parameter order; their product, without overflow, at most 8,192 (`cells`); each domain against the reader's (`domain`, `domainOrder`); then its cells as list elements of the result type, one level below.
func (d *decoder) lookup(fn *ir.ExportFn) (Node, error) {
	start := d.cur.pos
	doms := make([]readDomain, len(fn.Params))
	for i, p := range fn.Params {
		dom, err := d.domain(&p.Type)
		if err != nil {
			return Node{}, err
		}
		doms[i] = dom
	}
	cells, ok := cellCount(doms)
	if !ok && kept(vCells) {
		return Node{}, refuseAt(vCells, int64(start))
	}
	for i, p := range fn.Params {
		if err := d.sameDomain(&p.Type, doms[i], readerDomain(fn, i)); err != nil {
			return Node{}, err
		}
	}
	outer := d.site.field
	d.site.field += stepCall
	cellNode := Node{form: formList, n: int64(cells)}
	err := d.elems(&fn.Result, cells, &cellNode, nil)
	d.site.field = outer
	node := Node{form: formLookup, kids: make([]Node, 0, len(doms)+1)}
	for _, dom := range doms {
		node.kids = append(node.kids, dom.node)
	}
	node.kids = append(node.kids, cellNode)
	return node, err
}

// readerDomain is the reader's domain of parameter i, the build's (ExportFn.Domains), nil when it has none.
func readerDomain(fn *ir.ExportFn, i int) []value.Value {
	if i < len(fn.Domains) {
		return fn.Domains[i]
	}
	return nil
}

// cellCount is the product of the domains' counts, false past types.MaxLookupCells, computed without overflow.
func cellCount(doms []readDomain) (int, bool) {
	if slices.ContainsFunc(doms, func(d readDomain) bool { return d.count == 0 }) {
		return 0, true
	}
	n := uint64(1)
	for _, d := range doms {
		if d.count > types.MaxLookupCells || n*d.count > types.MaxLookupCells {
			return 0, false
		}
		n *= d.count
	}
	return int(n), true
}

// domainReaders reads a parameter's domain per its type's kind (BINARY.md §4.12).
var domainReaders [types.Error + 1]func(*decoder, *ir.TypeRef) (readDomain, error)

func init() {
	domainReaders[types.Enum], domainReaders[types.Bool] = (*decoder).implicitDomain, (*decoder).implicitDomain
	domainReaders[types.Int], domainReaders[types.Ref] = (*decoder).intDomain, (*decoder).refDomain
}

func (d *decoder) domain(t *ir.TypeRef) (readDomain, error) {
	if int(t.Kind) >= len(domainReaders) || domainReaders[t.Kind] == nil {
		return readDomain{}, fmt.Errorf(fmtAt, ErrInternal, whyDomain)
	}
	return domainReaders[t.Kind](d, t)
}

// implicitDomain is nothing: an enum's members, false and true.
func (d *decoder) implicitDomain(t *ir.TypeRef) (readDomain, error) {
	n := boolMembers
	if en, ok := t.Named.(*ir.Enum); ok {
		n = len(en.Members)
	}
	return readDomain{node: scalar(formDomainCount, int64(n)), count: uint64(n)}, nil
}

// intDomain is the svarint of the first value and the uvarint count, not judged against the parameter's type.
func (d *decoder) intDomain(*ir.TypeRef) (readDomain, error) {
	lo, at, err := d.cur.svarint()
	if err != nil {
		return readDomain{}, err
	}
	d.noteItem(at, lsDomainLo, lo)
	count, countAt, err := d.cur.uvarint()
	if err != nil {
		return readDomain{}, err
	}
	d.noteItem(countAt, lsCount, toInt64(count))
	node := Node{form: formDomainInt, n: lo, kids: []Node{scalar(formInt, toInt64(count))}}
	return readDomain{node: node, count: count, lo: lo, at: at}, nil
}

// refDomain is a count, then the keys, each one level below and checked as a key of its type, never looked up (a
// coded key range- and membership-checked).
func (d *decoder) refDomain(t *ir.TypeRef) (readDomain, error) {
	n, at, err := d.count(1)
	if err != nil {
		return readDomain{}, err
	}
	dom := readDomain{count: toUint64(int64(n)), at: at, keys: make([]keyOf, 0, n), where: make([]int, 0, n)}
	dom.node = Node{form: formDomainRef, kids: make([]Node, 0, n)}
	for i := range n {
		k, err := d.domainKey(t, i)
		if err != nil {
			return readDomain{}, err
		}
		key, _ := nodeKey(k)
		dom.node.kids, dom.keys, dom.where = append(dom.node.kids, k), append(dom.keys, key), append(dom.where, d.lastKey)
	}
	return dom, nil
}

// domainKey is a ref domain's key i, a value one level below the lookup (BINARY.md §7).
func (d *decoder) domainKey(t *ir.TypeRef, i int) (Node, error) {
	defer d.restoreBig(d.refBig(t))
	err := d.down(indexStep(i), nil)
	defer d.up()
	d.lastKey = d.cur.pos
	if err != nil {
		return Node{}, err
	}
	leaf := ir.RefLeaf(*t)
	if leaf.Coded != nil {
		return d.codedRef(leaf.Coded)
	}
	if leaf.Key == nil {
		return Node{}, fmt.Errorf(fmtAt, ErrInternal, whyDomain)
	}
	k, err := d.keyValue(leaf.Key)
	return Node{form: formRef, kids: []Node{k}}, err
}

// sameDomain judges a domain the file writes against the reader's: an integer's first value and count (`domain` at
// the first value); a ref's keys strictly increasing (`domainOrder` at the first out of place), then equal to the
// reader's sorted (`domain` at the count).
func (d *decoder) sameDomain(t *ir.TypeRef, got readDomain, want []value.Value) error {
	if t.Kind == types.Int {
		lo, ok := intLo(want)
		if (!ok || got.lo != lo || got.count != toUint64(int64(len(want)))) && kept(vDomain) {
			return refuseAt(vDomain, int64(got.at), d.site.text())
		}
		return nil
	}
	if t.Kind != types.Ref {
		return nil
	}
	for i := 1; i < len(got.keys); i++ {
		if compareKeys(got.keys[i-1], got.keys[i]) >= 0 && kept(vDomainOrder) {
			return refuseAt(vDomainOrder, int64(got.where[i]), d.site.text())
		}
	}
	if !slices.EqualFunc(got.keys, sortedKeys(t, want), func(a, b keyOf) bool { return compareKeys(a, b) == 0 }) && kept(vDomain) {
		return refuseAt(vDomain, int64(got.at), d.site.text())
	}
	return nil
}

// intLo is an integer domain's first value, its values consecutive; an empty domain's is 0.
func intLo(dom []value.Value) (int64, bool) {
	if len(dom) == 0 {
		return 0, true
	}
	x, ok := dom[0].(*value.Int)
	if !ok {
		return 0, false
	}
	return x.V, true
}

// sortedKeys are a ref domain's keys as the file writes them, in increasing key order (BINARY.md §4.12).
func sortedKeys(t *ir.TypeRef, dom []value.Value) []keyOf {
	out := make([]keyOf, 0, len(dom))
	for _, v := range dom {
		r, ok := v.(*value.Ref)
		if !ok {
			continue
		}
		if k, err := refKeyOf(t, r.Key); err == nil {
			out = append(out, k)
		}
	}
	slices.SortStableFunc(out, compareKeys)
	return out
}
