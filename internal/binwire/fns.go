package binwire

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// lookup is a stored function with parameters (BINARY.md §4.12): each parameter's domain (nothing for an enum or Bool, the first value and count for an integer, the keys in increasing key order for a ref), then the cells as list elements of the result type, the first parameter slowest, permuted to the written domains' order.
func (e *encoder) lookup(fn *ir.ExportFn, w wire.Fn) error {
	if err := e.depth(); err != nil {
		return err
	}
	if len(w.Domains) != len(fn.Params) || len(w.Domains) == 0 {
		return fmt.Errorf(fmtAt, ErrInternal, whyDomain)
	}
	perms := make([][]int, len(fn.Params))
	for i, p := range fn.Params {
		perm, err := e.domain(&p.Type, w.Domains[i])
		if err != nil {
			return err
		}
		perms[i] = perm
	}
	cells, err := permuted(perms, w.Cells)
	if err != nil {
		return err
	}
	return e.elems(&fn.Result, cells, nil)
}

// domainWriters writes a parameter's domain per its type's kind and gives the order it writes the values in.
var domainWriters [types.Error + 1]func(*encoder, *ir.TypeRef, []value.Value) ([]int, error)

func init() {
	domainWriters[types.Enum], domainWriters[types.Bool] = (*encoder).implicitDomain, (*encoder).implicitDomain
	domainWriters[types.Int], domainWriters[types.Ref] = (*encoder).intDomain, (*encoder).refDomain
}

// domain writes a parameter's domain and is the order of its values as written.
func (e *encoder) domain(t *ir.TypeRef, dom []value.Value) ([]int, error) {
	if int(t.Kind) >= len(domainWriters) || domainWriters[t.Kind] == nil {
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyDomain)
	}
	return domainWriters[t.Kind](e, t, dom)
}

// implicitDomain writes nothing: an enum's members in declaration order, false then true (BINARY.md §4.12).
func (e *encoder) implicitDomain(t *ir.TypeRef, dom []value.Value) ([]int, error) {
	want := boolMembers
	if en, ok := t.Named.(*ir.Enum); ok {
		want = len(en.Members)
	}
	if len(dom) != want {
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyDomain)
	}
	return identity(len(dom)), nil
}

// intDomain is the svarint of the first value, then the uvarint count: consecutive values (BINARY.md §4.12).
func (e *encoder) intDomain(t *ir.TypeRef, dom []value.Value) ([]int, error) {
	var lo int64
	for i, v := range dom {
		x, ok := v.(*value.Int)
		if !ok || !fitsInt(t, x) || i > 0 && x.V != lo+int64(i) {
			return nil, fmt.Errorf(fmtAt, ErrInternal, whyDomain)
		}
		if i == 0 {
			lo = x.V
		}
	}
	e.svarint(lo)
	e.uvarint(uint64(len(dom)))
	return identity(len(dom)), nil
}

// refDomain is the key count, then the keys in increasing key order, codes by value, each one level below; the entry order the values come in is JSON's, never binary's (BINARY.md §4.12, BIN-13).
func (e *encoder) refDomain(t *ir.TypeRef, dom []value.Value) ([]int, error) {
	keys, perm, err := domainKeys(t, dom)
	if err != nil {
		return nil, err
	}
	if err := e.count(len(dom)); err != nil {
		return nil, err
	}
	for _, i := range perm {
		if err := e.below(indexStep(i), func() error { return e.domainKey(keys[i]) }); err != nil {
			return nil, err
		}
	}
	return perm, nil
}

// domainKeys are a parameter's domain values as keys and the order the file writes them in: a ref domain sorted by key (BINARY.md §4.12), any other domain as it comes.
func domainKeys(t *ir.TypeRef, dom []value.Value) ([]keyOf, []int, error) {
	perm := identity(len(dom))
	if t.Kind != types.Ref {
		return nil, perm, nil
	}
	keys := make([]keyOf, len(dom))
	for i, v := range dom {
		r, ok := v.(*value.Ref)
		if !ok {
			return nil, nil, mismatch(t, v)
		}
		k, err := refKeyOf(t, r.Key)
		if err != nil {
			return nil, nil, err
		}
		keys[i] = k
	}
	slices.SortStableFunc(perm, func(a, b int) int { return compareKeys(keys[a], keys[b]) })
	return keys, perm, nil
}

// domainKey is a ref domain's key, a value one level below its lookup (BINARY.md §7).
func (e *encoder) domainKey(k keyOf) error {
	if err := e.depth(); err != nil {
		return err
	}
	return e.writeKey(k)
}

// identity is 0 … n−1.
func identity(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

// permuted are cells, the first domain slowest, reordered so that domain i's values come in perms[i]'s order; at most types.MaxLookupCells (SPEC §9.4).
func permuted(perms [][]int, cells []value.Value) ([]value.Value, error) {
	n := 1
	for _, p := range perms {
		n *= len(p)
		if n > types.MaxLookupCells {
			return nil, fmt.Errorf(fmtAt, ErrInternal, whyDomain)
		}
	}
	if n != len(cells) {
		return nil, fmt.Errorf(fmtCount, ErrInternal, len(cells), n)
	}
	out := make([]value.Value, n)
	at := make([]int, len(perms))
	for i := range out {
		out[i] = cells[oldIndex(perms, at)]
		next(perms, at)
	}
	return out, nil
}

// oldIndex is the index in the given cells of the combination at, each position read through its permutation.
func oldIndex(perms [][]int, at []int) int {
	idx := 0
	for i, p := range perms {
		idx = idx*len(p) + p[at[i]]
	}
	return idx
}

// next advances the combination at, the last position fastest.
func next(perms [][]int, at []int) {
	for i := len(at) - 1; i >= 0; i-- {
		if at[i]++; at[i] < len(perms[i]) {
			return
		}
		at[i] = 0
	}
}

// fnsBlock writes the package functions' row: each stored package fn in declaration order, a result as a value of its type (an optional's presence byte, a Bool's byte), a lookup per §4.12, each one level below the row (§5.7).
func (e *encoder) fnsBlock(fns []*ir.ExportFn, ws []wire.Fn) error {
	for i, fn := range fns {
		if ws[i].Name != fn.Name {
			return fmt.Errorf(fmtAt, ErrInternal, whyFns)
		}
		if len(fn.Params) > 0 {
			if err := e.below(fnStep(fn.Name), func() error { return e.lookup(fn, ws[i]) }); err != nil {
				return err
			}
			continue
		}
		if err := e.child(&fn.Result, ws[i].Result, fnStep(fn.Name)); err != nil {
			return err
		}
	}
	return nil
}
