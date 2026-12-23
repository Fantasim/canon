package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// A finite method's cells and domains as the driver prints them (CONFORMANCE.md §9.2).
var (
	//go:embed text/driver/put_domain_int.txt
	putDomainIntFormat string
	//go:embed text/driver/put_space.txt
	putSpace string
	//go:embed text/driver/put_cells_open.txt
	putCellsOpen string
	//go:embed text/driver/put_list_close.txt
	putListClose string
	//go:embed text/driver/put_domain_end.txt
	putDomainEnd string
	//go:embed text/driver/put_domain_size.txt
	putDomainSizeFormat string
	//go:embed text/driver/put_domain_key.txt
	putDomainKeyFormat string
)

// storedFn prints a stored result, or a finite method's cells F[domains; cells] (CS-11, CONFORMANCE.md §9.2).
func (d *driver) storedFn(pos, args string, fn *ir.ExportFn) string {
	name := d.g.pl.Stored(pos, fn)
	opt := fn.Result.Kind == types.Optional
	if len(fn.Params) == 0 {
		return d.slot(&fn.Result, opt, name, args, d.g.pl.StoredPosition(pos, fn))
	}
	return d.cells(fn, name, args, d.g.pl.CellPosition(pos, fn))
}

// cells prints a finite method's domains, then its cells in their order, each read by calling name with args and the
// parameters, its result at position q.
func (d *driver) cells(fn *ir.ExportFn, name, args, q string) string {
	opt := fn.Result.Kind == types.Optional
	var b strings.Builder
	b.WriteString(putCellsOpen)
	orders := make([][]int, len(fn.Domains))
	for k, dom := range fn.Domains {
		if k >= len(fn.Params) {
			d.malformed(fn.Name)
			return ""
		}
		orders[k] = domainOrder(fn.Params[k], dom)
		b.WriteString(d.domainText(fn.Params[k], dom, orders[k]))
	}
	for _, combo := range permuted(combos(fn.Domains), orders) {
		b.WriteString(d.slot(&fn.Result, opt, name, args+d.paramArgs(fn, combo), q))
		b.WriteString(putSpace)
	}
	b.WriteString(putListClose)
	return b.String()
}

// domainText prints a parameter's domain as DumpValue does: an integer's least value and count, a Bool's or enum's count, a ref's keys in increasing key order (BINARY.md §4.12).
func (d *driver) domainText(p *ir.Param, dom []value.Value, order []int) string {
	if p.Type.Kind == types.Int {
		if len(dom) == 0 {
			d.malformed(p.Name)
			return ""
		}
		if lo, ok := dom[0].(*value.Int); ok {
			return fmt.Sprintf(putDomainIntFormat, lo.V, len(dom))
		}
		d.malformed(p.Name)
		return ""
	}
	if p.Type.Kind != types.Ref {
		return fmt.Sprintf(putDomainSizeFormat, len(dom))
	}
	var b strings.Builder
	for _, i := range order {
		r, ok := dom[i].(*value.Ref)
		if !ok {
			d.malformed(p.Name)
			return ""
		}
		fmt.Fprintf(&b, putDomainKeyFormat, quote(r.Key.Text(), true))
	}
	b.WriteString(putDomainEnd)
	return b.String()
}

// paramArgs are a call's parameters at the domain positions combo, each led by a comma (CODEGEN.md §5.10).
func (d *driver) paramArgs(fn *ir.ExportFn, combo []int) string {
	var b strings.Builder
	for k, p := range fn.Params {
		b.WriteString(argSep + d.paramValue(p, combo[k], fn.Domains[k]))
	}
	return b.String()
}

// domainOrder is the order the dump writes a domain in: a ref's by increasing key (BINARY.md §4.12).
func domainOrder(p *ir.Param, dom []value.Value) []int {
	out := make([]int, len(dom))
	for i := range out {
		out[i] = i
	}
	if p.Type.Kind == types.Ref {
		slices.SortFunc(out, func(a, b int) int { return strings.Compare(refKeyOf(dom[a]), refKeyOf(dom[b])) })
	}
	return out
}

// refKeyOf is a ref value's key, "" for another value.
func refKeyOf(v value.Value) string {
	if r, ok := v.(*value.Ref); ok {
		return r.Key.Text()
	}
	return ""
}

// permuted are combos with each parameter's ordinal taken through its order, the first parameter slowest.
func permuted(cs [][]int, orders [][]int) [][]int {
	out := make([][]int, len(cs))
	for i, c := range cs {
		out[i] = make([]int, len(c))
		for k, x := range c {
			out[i][k] = orders[k][x]
		}
	}
	return out
}

// combos are the cells' parameter ordinals in domain order, the first parameter slowest (CODEGEN.md §5.10).
func combos(doms [][]value.Value) [][]int {
	out := [][]int{{}}
	for _, dom := range doms {
		var next [][]int
		for _, c := range out {
			for k := range dom {
				next = append(next, append(slices.Clone(c), k))
			}
		}
		out = next
	}
	return out
}

// paramValue is the k-th value of a parameter's domain as C writes it: a Bool, an Int's macro, a ref's id, an enum's (CODEGEN.md §5.10).
func (d *driver) paramValue(p *ir.Param, k int, dom []value.Value) string {
	kind := p.Type.Kind
	switch {
	case kind == types.Bool && k == 1:
		return trueText
	case kind == types.Bool:
		return falseText
	case kind == types.Int:
		if n, ok := dom[k].(*value.Int); ok {
			return intMacro(bits64, true, n.V)
		}
	case kind == types.Ref:
		r := ir.RefLeaf(p.Type).Ref
		if rec, ok := r.Elem.(*ir.Record); ok {
			return d.g.planOf(r.Pkg).IDMember(rec, refKeyOf(dom[k]))
		}
	case kind == types.Enum:
		if en, ok := p.Type.Named.(*ir.Enum); ok && k < len(en.Members) {
			return d.enumerator(en, en.Members[k])
		}
	}
	d.malformed(p.Name)
	return zeroText
}
