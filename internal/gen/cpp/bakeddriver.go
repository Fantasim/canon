package cppgen

import (
	_ "embed"
	"fmt"
	"strings"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The baked driver's frame and the run of each value: a table's as its entries, any other's as its kind's dump (ADR-0030 §7.1 CT-01, J11).
var (
	//go:embed text/baked_driver.txt
	bakedDriverText string
	//go:embed text/baked_driver_table.txt
	bakedDriverTableText string
	//go:embed text/baked_driver_value.txt
	bakedDriverValueText string
)

// BakedDriverSource is the test-only driver of the baked emit e of package p (ADR-0030 §7.1 CT-01, J11): for each value e selects, in declaration order, it prints `== <package>.<value>` and on the next line the value's dump of CONFORMANCE.md §9.2, read through its accessor, the public getters, the enum positions and the dependent branch alone.
func BakedDriverSource(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	d, err := newDriver(p, e, ir.ModeBaked)
	if err != nil {
		return nil, err
	}
	g := d.g
	var runs strings.Builder
	for _, v := range g.values {
		leave := g.enter(v.Name)
		runs.WriteString(d.bakedRun(v))
		leave()
	}
	if g.err != nil {
		return nil, g.err
	}
	src := fmt.Sprintf(bakedDriverText, g.last+cppruntime.HeaderSuffix, driverSinksText, d.declText(), driverDumpsText, d.defs.String(), runs.String())
	return []ir.File{{Path: driverFile(g.last + underscore + modeText(e.Mode)), Content: []byte(src)}}, nil
}

// bakedRun prints value v: its name, then its dump through its accessor (a ref's key form); a table's is its entries, each its id's key, `!` when retired and its record (CONFORMANCE.md §9.2 `nested table`).
func (d *driver) bakedRun(v *ir.Value) string {
	getter, _ := d.g.pl.Accessor(v)
	text, shape := bakedDriverValueText, driverDump
	if v.Type.Kind == types.Table { // newDriver's plan refused a table naming no element
		text = bakedDriverTableText
		d.need(v.Type.Elem.Named)
	} else {
		shape = d.shape(v.Type)
	}
	return fmt.Sprintf(text, quote(d.g.p.Name+qnameSep+v.Name), shape, d.g.own()+getter)
}
