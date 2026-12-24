package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// One cell of a finite method (CODEGEN.md §8a.6 CS-20, §8a.12 CBS-09), a stored result without its ?.
var (
	//go:embed text/bindriver/cell_optional.txt
	bdCellOptionalText string
	//go:embed text/bindriver/cell_view.txt
	bdCellViewText string
	//go:embed text/bindriver/cell_leaf.txt
	bdCellLeafText string
	//go:embed text/bindriver/cell_empty.txt
	bdCellEmptyText string
)

// cellsOf prints finite method fn's domains, then each of its cells, read by its parameters from their handle x.
func (d *binDriver) cellsOf(fn *ir.ExportFn, x string) string {
	at, name := d.pos, d.g.pl.CellFn(d.pos, fn)
	defer func() { d.pos = at }()
	d.pos = d.g.pl.CellPosition(at, fn)
	if classOf(bare(&fn.Result)) != nil {
		name = d.g.pl.ReadCellFn(at, fn)
	}
	if len(fn.Domains) > len(fn.Params) {
		d.malformed(fn.Name)
		return ""
	}
	domains, orders := "", make([][]int, len(fn.Domains))
	for k, dom := range fn.Domains {
		orders[k] = domainOrder(fn.Params[k], dom)
		domains += d.domainText(fn.Params[k], dom, orders[k])
	}
	var b strings.Builder
	b.WriteString(putCellsOpen + dumpOnly(domains))
	for _, combo := range permuted(combos(fn.Domains), orders) {
		b.WriteString(d.cell(fn, name, x+d.paramArgs(fn, combo)) + putSpace)
	}
	return b.String() + putListClose
}

// cell prints one cell, given by name at args.
func (d *binDriver) cell(fn *ir.ExportFn, name, args string) string {
	e, optional := bare(&fn.Result), fn.Result.Kind == types.Optional
	switch {
	case d.holdsNothing(e) && optional:
		return fmt.Sprintf(bdCellEmptyText, name, args, d.value(e, ""))
	case d.holdsNothing(e):
		return d.value(e, "")
	}
	typ, y := d.memberType(e), d.fresh(checkY)
	print := d.value(e, y)
	switch {
	case optional:
		return fmt.Sprintf(bdCellOptionalText, typ, y, name, args, print, d.zero(e, y))
	case classOf(e) != nil:
		return fmt.Sprintf(bdCellViewText, typ, y, name, args, print)
	}
	return fmt.Sprintf(bdCellLeafText, typ, y, name, args, print)
}
