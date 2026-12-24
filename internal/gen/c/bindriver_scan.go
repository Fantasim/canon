package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The scan of three fields of every row, and what it is compared with (ADR-0031 §5.5's C-scan).
var (
	//go:embed text/bindriver/scan.txt
	bdScanText string
	//go:embed text/bindriver/scan_of.txt
	bdScanOfText string
	//go:embed text/bindriver/scan_row.txt
	bdScanRowText string
)

// scan are the functions scanning the fields of the rows of v that hold one value, and their call; for a value without rows of such, a call that stops the driver.
func (d *binDriver) scan(v *ir.Value) (text, call string) {
	none := fmt.Sprintf(bdNoScanFormat, quoted(driverScanText))
	if !ir.IsContainer(v) {
		return "", none
	}
	rec, ok := v.Type.Elem.Named.(*ir.Record)
	if !ok || d.viewless(rec) {
		return "", none
	}
	view, n := d.viewName(rec), 0
	var fns, rows strings.Builder
	for _, f := range rec.Fields {
		if f.Input != nil || f.Type.Kind == types.Never || f.Type.Kind == types.TypeApp || containedKinds[f.Type.Kind] {
			continue
		}
		fmt.Fprintf(&fns, bdScanOfText, v.Name, n, view, d.number(&f.Type, checkX+arrow+d.classPlan(rec).ViewMember(f)))
		fmt.Fprintf(&rows, bdScanRowText, quoted(f.Name), v.Name, n)
		n++
	}
	if n == 0 {
		return "", none
	}
	word := func(w string) string { return d.g.pl.Accessor(d.g.pl.RootPosition(v), w) }
	return fmt.Sprintf(bdScanText, fns.String(), v.Name, view, d.g.pl.Container(v), word(cruntime.CLen), word(cruntime.CRead), word(cruntime.CAt), rows.String(), quoted(driverFieldText)),
		fmt.Sprintf(bdScanCallFormat, v.Name)
}

// number is member x of type t as a scan adds it: a string's length, a Float's bits.
func (d *binDriver) number(t *ir.TypeRef, x string) string {
	switch {
	case t.Kind == types.Float:
		return fmt.Sprintf(bdBitsFormat, x)
	case d.memberType(t) == strType:
		return fmt.Sprintf(bdLengthFormat, x)
	}
	return fmt.Sprintf(widenFormat, x)
}
