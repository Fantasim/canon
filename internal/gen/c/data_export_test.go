package cgen

import (
	_ "embed"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

// The data driver's texts (TestCBinReadHostile): one package's program part, one value's open.
var (
	//go:embed testdata/drivers/data_package.c.txt
	dataPackageText string
	//go:embed testdata/drivers/data_open.c.txt
	dataOpenText string
	//go:embed testdata/drivers/data_scratch.c.txt
	dataScratchText string
)

// dataDriver writes one package's part of the program the data tests read files with: the functions a DriverSource reads each value with, and what the tests check besides, the opens with less scratch and what a refusal leaves (CODEGEN.md §8a.12 CBR-04).
type dataDriver struct{ *binDriver }

// newDataDriver is the driver part of p's data emit e: its plan and layout as Generate reads them.
func newDataDriver(p *ir.Package, e *ir.Emit) (*dataDriver, error) {
	d, err := newBinDriver(p, e)
	if err != nil {
		return nil, err
	}
	return &dataDriver{d}, nil
}

// GenerateCut is Generate, a data emit's bodies cut into parts past lines lines.
func GenerateCut(p *ir.Package, e *ir.Emit, lines int) ([]ir.File, error) {
	return generate(p, e, lines)
}

// DataDriverSource is package p's part of the data driver.
func DataDriverSource(p *ir.Package, e *ir.Emit) (string, error) {
	d, err := newDataDriver(p, e)
	if err != nil {
		return "", err
	}
	var values, calls strings.Builder
	for _, v := range p.Values {
		if e.Values != nil && !slices.Contains(e.Values, v.Name) {
			continue
		}
		if v.Reload {
			values.WriteString(d.reloaded(v))
			continue
		}
		values.WriteString(d.open(v))
		fmt.Fprintf(&calls, "    if (strcmp(value, %q) == 0) { read_%s(label, bytes, len); return true; }\n", v.Name, v.Name)
	}
	head := ""
	if text, call := d.snapshot(); text != "" {
		head = fmt.Sprintf(togetherFormat, d.g.pl.Snapshot())
		values.WriteString(text)
		calls.WriteString(call)
	}
	if d.g.err != nil {
		return "", d.g.err
	}
	return fmt.Sprintf(dataPackageText, lastSegment(p.Name), head+d.statics.String()+d.fns.String()+values.String(), calls.String()), nil
}

// DataRefusal is one refusal a data emit's own functions name: E8154's variant, the site and the bound or type its text gives, "" for one it gives none of.
type DataRefusal struct{ Variant, Site, What string }

// DataRefusals are the refusals the readers of p's data emit e name, by value.
func DataRefusals(p *ir.Package, e *ir.Emit) (map[string][]DataRefusal, error) {
	out := map[string][]DataRefusal{}
	for _, v := range p.Values {
		d, err := newDataDriver(p, e)
		if err != nil {
			return nil, err
		}
		r := newReader(d.g)
		if err := r.value(v); err != nil {
			return nil, err
		}
		for _, x := range r.refusals {
			out[v.Name] = append(out[v.Name], DataRefusal{Variant: r.variant(x.code).Name, Site: x.site, What: x.what})
		}
	}
	return out, nil
}

// DataFrames is the stack the generator allots the functions checking each class a value of p's data emit e holds, by the class's qualified name (CBR-07).
func DataFrames(p *ir.Package, e *ir.Emit) (map[string]int, error) {
	out := map[string]int{}
	for _, v := range p.Values {
		d, err := newDataDriver(p, e)
		if err != nil {
			return nil, err
		}
		r := newReader(d.g)
		if err := r.value(v); err != nil {
			return nil, err
		}
		maps.Copy(out, r.frames)
	}
	return out, nil
}

// reading is what a refusal leaves of value v's container c, and the statement printing its rows, keys and retired marks.
func (d *dataDriver) reading(v *ir.Value) (left, body string) {
	read, pl := d.rows(v), d.g.pl
	dv := d.enter(v)
	for _, m := range dv.context() {
		left += fmt.Sprintf("        if (c.%s != 0u) fail(\"!left %s\");\n", m.name, m.name)
	}
	if ir.IsContainer(v) {
		left += fmt.Sprintf("        if (%s(v) != 0u) fail(\"!left Len\");\n", pl.Accessor(dv.root, cruntime.CLen)) + d.miss(dv)
	}
	return left, "    " + read + "(v);\n"
}

// open is the function opening value v: what a refusal leaves, else its rows, keys and retired marks.
func (d *dataDriver) open(v *ir.Value) string {
	left, body := d.reading(v)
	pl := d.g.pl
	word := func(w string) string { return pl.Accessor(pl.RootPosition(v), w) }
	open := fmt.Sprintf("%s(&c, bytes, len, &err)", word(cruntime.COpen))
	if pl.TakesScratch(v) {
		open = fmt.Sprintf("opened_%s(&c, bytes, len, &err)", v.Name)
		fmt.Fprintf(&d.fns, dataScratchText, v.Name, pl.Container(v), word(cruntime.COpen), word(cruntime.CScratchSize), d.levelBytes(v)*binwire.MaxDepth)
	}
	return fmt.Sprintf(dataOpenText, v.Name, pl.Container(v), open, left, body)
}
