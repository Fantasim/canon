package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The parts of a data driver in their order (ADR-0031 §5.2), and what opens one value.
var (
	//go:embed text/bindriver/head.txt
	bdHeadText string
	//go:embed text/bindriver/files.txt
	bdFilesText string
	//go:embed text/bindriver/timing.txt
	bdTimingText string
	//go:embed text/bindriver/copies.txt
	bdCopiesText string
	//go:embed text/bindriver/main.txt
	bdMainText string
	//go:embed text/bindriver/read.txt
	bdReadText string
	//go:embed text/bindriver/run_value.txt
	bdRunValueText string
	//go:embed text/bindriver/run_scratch.txt
	bdRunScratchText string
	//go:embed text/bindriver/call.txt
	bdCallText string
)

// binDriver writes what reads the values of a data emit through its reader's public accessors: each function once, for the dump, whose every value is checked against the other accessors that give it, and for the walk, which reads it alone (text/bindriver/copies.txt). It holds the value being read, its container and the position of what is printed, a list as a mask when mask says so, and the qualified name of each case met.
type binDriver struct {
	*driver
	v        *ir.Value
	typ, pos string
	mask     bool
	cycles   *ir.ClassCycles
	cases    map[any]string
}

// newBinDriver is the driver of p's data emit e: its plan and layout as Generate reads them.
func newBinDriver(p *ir.Package, e *ir.Emit) (*binDriver, error) {
	if p == nil || e == nil || e.Target != ir.TargetC || e.Mode != ir.ModeData || p.Name == "" {
		return nil, ErrEmit
	}
	g := newGen(p, e, map[string]*foreignPkg{})
	if problems := g.pl.Problems(); len(problems) > 0 {
		return nil, fmt.Errorf(fmtWrap, ErrNames, problems[0].Name)
	}
	lay, err := layoutOf(p, e)
	if err != nil {
		return nil, err
	}
	g.lay = lay
	base := &driver{g: g, cuts: map[string][]string{}, recursive: map[string]bool{}, done: map[string]bool{}}
	return &binDriver{driver: base, cycles: ir.NewClassCycles(), cases: map[any]string{}}, nil
}

// binDriverSource is the test-only driver of p's data emit e (ADR-0031 §5.2): it opens the files its requests name with the reader of CODEGEN.md §8a.12 and prints the verdict dump of CONFORMANCE.md §9.2, or walks them in the modes the bench measures.
func binDriverSource(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	d, err := newBinDriver(p, e)
	if err != nil {
		return nil, err
	}
	var runs, calls strings.Builder
	for _, v := range d.values() {
		runs.WriteString(d.reads(v))
		if !v.Reload {
			runs.WriteString(d.run(v))
			fmt.Fprintf(&calls, bdCallText, quoted(v.Name), bdRunPrefix+v.Name, bdRest)
		}
	}
	snapshot, together, reload := d.snapshot()
	calls.WriteString(reload)
	if d.g.err != nil {
		return nil, d.g.err
	}
	last := lastSegment(p.Name)
	src := fmt.Sprintf(bdHeadText, last+cppruntime.HeaderSuffix, quoted(driverTrappedText), quoted(driverMemoryText)) +
		fmt.Sprintf(bdFilesText, quoted(driverNoPathText), quoted(driverUnreadText), quoted(driverOtherText), quoted(driverMissingText), quoted(driverScratchText)) +
		bdTimingText + fmt.Sprintf(bdCopiesText, together+d.statics.String(), d.fns.String()) + runs.String() + snapshot +
		fmt.Sprintf(bdMainText, calls.String(), quoted(driverNoPathText), quoted(driverUnknownText), quoted(driverModeText), quoted(driverLongText))
	return []ir.File{{Path: last + driverSuffix, Content: []byte(src)}}, nil
}

// quoted is a text of the driver as a C literal.
func quoted(s string) string { return quote(s, true) }

// values are the values e's reader opens, in the package's order.
func (d *binDriver) values() []*ir.Value {
	return slices.DeleteFunc(slices.Clone(d.g.p.Values), func(v *ir.Value) bool { return d.g.e.Values != nil && !slices.Contains(d.g.e.Values, v.Name) })
}

// reads are the functions reading an open container of v: whole, in the two copies of the driver, or by a scan of three of its fields.
func (d *binDriver) reads(v *ir.Value) string {
	d.rows(v)
	scan, call := d.scan(v)
	return scan + fmt.Sprintf(bdReadText, v.Name, d.typ, call)
}

// run is the function opening the file of v, a value no snapshot holds, and reading it.
func (d *binDriver) run(v *ir.Value) string {
	pl, label := d.g.pl, quoted(v.Name+types.BinaryDataExt)
	word := func(w string) string { return pl.Accessor(pl.RootPosition(v), w) }
	if !pl.TakesScratch(v) {
		return fmt.Sprintf(bdRunValueText, v.Name, pl.Container(v), word(cruntime.COpen)+bdOpenArgs, label)
	}
	return fmt.Sprintf(bdRunScratchText, v.Name, pl.Container(v), word(cruntime.CScratchSize), word(cruntime.COpen)) +
		fmt.Sprintf(bdRunValueText, v.Name, pl.Container(v), bdOpenPrefix+v.Name+bdOpenFileArgs, label)
}
