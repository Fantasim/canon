package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// A value read whole (CODEGEN.md §8a.5, §8a.12 CBS-01): its rows, its keys and its retired marks, each key and id found at its row (ADR-0031 §5.2's address check).
var (
	//go:embed text/bindriver/rows.txt
	bdRowsText string
	//go:embed text/bindriver/rows_value.txt
	bdRowsValueText string
	//go:embed text/bindriver/rows_empty.txt
	bdRowsEmptyText string
	//go:embed text/bindriver/rows_table.txt
	bdRowsTableText string
	//go:embed text/bindriver/rows_keyed.txt
	bdRowsKeyedText string
	//go:embed text/bindriver/row_view.txt
	bdRowViewText string
	//go:embed text/bindriver/found.txt
	bdFoundText string
	//go:embed text/bindriver/coded.txt
	bdCodedText string
	//go:embed text/bindriver/stable.txt
	bdStableText string
	//go:embed text/bindriver/miss.txt
	bdMissText string
	//go:embed text/bindriver/miss_key.txt
	bdMissKeyText string
)

// enter makes v the value being read, and is what its reader knows of its head.
func (d *binDriver) enter(v *ir.Value) *dataValue {
	pl := d.g.pl
	d.typ, d.pos, d.v = pl.Container(v), pl.RootPosition(v), v
	dv := &dataValue{r: &reader{g: d.g}, v: v, root: d.pos}
	t := &v.Type
	if ir.IsContainer(v) {
		t = v.Type.Elem
	}
	rec, ok := t.Named.(*ir.Record)
	if !ok {
		d.malformed(v.Name)
		return nil
	}
	dv.rec = rec
	dv.keyColumn()
	return dv
}

// rows writes the function reading an open container of v whole, and is its name.
func (d *binDriver) rows(v *ir.Value) string {
	name := named(bdRowsPrefix + v.Name)
	dv := d.enter(v)
	if dv == nil {
		return name
	}
	var body string
	switch {
	case dv.table():
		body = d.tableRows(dv)
	case ir.IsContainer(v):
		body = d.keyedRows(dv)
	case d.viewless(dv.rec):
		body = fmt.Sprintf(bdRowsEmptyText, d.empty(dv.rec))
	default:
		body = fmt.Sprintf(bdRowsValueText, d.viewName(dv.rec), d.g.pl.Accessor(dv.root, cruntime.CRead), d.view(dv.rec))
	}
	fmt.Fprintf(&d.fns, bdRowsText, name, d.typ, body)
	return name
}

// row prints the row being read.
func (d *binDriver) row(dv *dataValue) string {
	if d.viewless(dv.rec) {
		return d.empty(dv.rec)
	}
	return d.rowView(dv) + fmt.Sprintf(viewCallFormat, d.view(dv.rec), checkX)
}

// rowView reads the row into its view x.
func (d *binDriver) rowView(dv *dataValue) string {
	return fmt.Sprintf(bdRowViewText, d.viewName(dv.rec), d.g.pl.Accessor(dv.root, cruntime.CRead))
}

// tableRows prints a table's rows, its keys, each found at its row, and its retired marks; and checks a key it lacks.
func (d *binDriver) tableRows(dv *dataValue) string {
	pl := d.g.pl
	word := func(w string) string { return pl.Accessor(dv.root, w) }
	row := d.row(dv)
	return fmt.Sprintf(bdRowsTableText, word(cruntime.CLen), pl.Row(dv.root), word(cruntime.CAt), row, word(cruntime.CKey), d.keyFinds(dv), word(cruntime.CRetired), d.miss(dv))
}

// keyFinds check, for the key of a table's row, Find, on a coded table GetId and Get of its id, and FindBy<F> of every @stable field, a repeated one no later than its row.
func (d *binDriver) keyFinds(dv *dataValue) string {
	pl := d.g.pl
	word := func(w string) string { return pl.Accessor(dv.root, w) }
	var b strings.Builder
	b.WriteString(d.found(dv, word(cruntime.CFind), bdKeyVar, bdDiffers))
	if dv.column.set != nil {
		fmt.Fprintf(&b, bdCodedText, word(cruntime.CGet), word(cruntime.CGetID), dv.column.helper(cruntime.CToWire))
	}
	code, coded := ir.CodeField(dv.v)
	for i, f := range dv.rec.Fields {
		if !f.Stable || f.Optional {
			continue
		}
		differs := bdLater
		if coded && i == code {
			differs = bdDiffers
		}
		fmt.Fprintf(&b, bdStableText, d.rowView(dv), d.found(dv, pl.FindByName(dv.v, f), checkX+dot+d.classPlan(dv.rec).ViewMember(f), differs))
	}
	return b.String()
}

// keyedRows prints a keyed list's rows and its keys, each the field of its row, found there.
func (d *binDriver) keyedRows(dv *dataValue) string {
	pl := d.g.pl
	word := func(w string) string { return pl.Accessor(dv.root, w) }
	row, member := d.row(dv), checkX+dot+d.classPlan(dv.rec).ViewMember(dv.field)
	key := d.read(&dv.field.Type, member)
	if dv.field.Type.Kind == types.Ref { // a key prints as its table's
		key = d.refKeyText(&dv.field.Type, member)
	}
	return fmt.Sprintf(bdRowsKeyedText, word(cruntime.CLen), pl.Row(dv.root), word(cruntime.CAt), row, d.rowView(dv), key, d.found(dv, word(cruntime.CFind), member, bdDiffers)) + d.miss(dv)
}

// found checks that search fn finds key at the row being read: at no other, or, with bdLater, at none after it.
func (d *binDriver) found(dv *dataValue, fn, key, differs string) string {
	return fmt.Sprintf(bdFoundText, d.g.pl.Row(dv.root), fn, key, differs)
}

// miss checks that Find, and FindBy<F> of each @stable String field of a table, give false and the handle 0 for a key no row has.
func (d *binDriver) miss(dv *dataValue) string {
	pl := d.g.pl
	word := func(w string) string { return pl.Accessor(dv.root, w) }
	var out strings.Builder
	if !dv.table() {
		if typ := d.memberType(&dv.field.Type); typ != strType {
			return fmt.Sprintf(bdMissKeyText, pl.Row(dv.root), word(cruntime.CFind), typ, word(cruntime.CLen), d.viewName(dv.rec), word(cruntime.CRead), d.classPlan(dv.rec).ViewMember(dv.field))
		}
		return fmt.Sprintf(bdMissText, pl.Row(dv.root), word(cruntime.CFind))
	}
	fmt.Fprintf(&out, bdMissText, pl.Row(dv.root), word(cruntime.CFind))
	for _, f := range dv.rec.Fields {
		if f.Stable && !f.Optional && f.Type.Kind == types.String {
			fmt.Fprintf(&out, bdMissText, pl.Row(dv.root), pl.FindByName(dv.v, f))
		}
	}
	return out.String()
}
