package cppgen

import (
	_ "embed"
	"fmt"
	"strings"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The driver's frame and the run function of each kind of value (ADR-0028 §9.6).
var (
	//go:embed text/bin_driver.txt
	binDriverText string
	//go:embed text/bin_driver_table.txt
	binDriverTableText string
	//go:embed text/bin_driver_keyed.txt
	binDriverKeyedText string
	//go:embed text/bin_driver_value.txt
	binDriverValueText string
	//go:embed text/bin_driver_opened.txt
	binDriverOpenedText string
	//go:embed text/driver_sinks.txt
	driverSinksText string
	//go:embed text/driver_dumps.txt
	driverDumpsText string
)

// driverRuns are the run functions' texts by the kind of the value they open.
var driverRuns map[types.Kind]string

func init() {
	driverRuns = map[types.Kind]string{types.Table: binDriverTableText, types.List: binDriverKeyedText, types.Record: binDriverValueText}
}

// driver is one DriverSource: the generator of the reader, the declarations and definitions of the dump functions written so far.
type driver struct {
	g     *gen
	seen  map[string]bool
	decls []string
	defs  strings.Builder
}

// DriverSource is the test-only driver of the data emit e of package p (ADR-0028 §9.6 Decision 1): it opens, from bytes, each `<value> <path>` line of its input with the reader of CODEGEN.md §5.9 and prints the verdict dump of CONFORMANCE.md §9.2 through public getters, the dependent branch and the enum position alone; a @reload value through its package's snapshot, its line naming a file of each value of it (ADR-0031 §5.2); `walk` and `alloc` modes; the address rule of DECISIONS 401 on every row.
func DriverSource(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	d, err := newDriver(p, e, ir.ModeData)
	if err != nil {
		return nil, err
	}
	g := d.g
	dispatch, together := d.values()
	if g.err != nil {
		return nil, g.err
	}
	src := fmt.Sprintf(binDriverText, g.last+cppruntime.HeaderSuffix, d.declText(), d.defs.String(), dispatch, quote(driverUnknownText),
		quote(driverModeText), quote(driverNoPathText), quote(driverUnreadText), driverSinksText, driverDumpsText, strings.Join(together, listSep), quote(driverOtherText))
	return []ir.File{{Path: driverFile(g.last), Content: []byte(src)}}, nil
}

// newDriver is a test driver over the cpp emit e of p in mode: its generator planned, this package's names written from the global namespace.
func newDriver(p *ir.Package, e *ir.Emit, mode ir.Mode) (*driver, error) {
	if p == nil || e == nil || e.Target != ir.TargetCpp {
		return nil, ErrTarget
	}
	if e.Mode != mode || e.Namespace == "" || p.Dir == "" || p.Name == "" {
		return nil, fmt.Errorf("%w: cpp emit %s is no %s emit with a namespace", ErrMalformed, e.Out, modeText(mode))
	}
	g := newGen(p, e)
	g.partLines = ir.PartLines
	g.plan()
	if g.err != nil {
		return nil, g.err
	}
	g.qualify = true
	return &driver{g: g, seen: map[string]bool{}}, nil
}

// driverFile is the file name of a driver whose name starts with stem.
func driverFile(stem string) string { return stem + "_driver.cpp" }

// declText declares every dump function written, one per line.
func (d *driver) declText() string { return strings.Join(d.decls, newline) + newline }

// values writes each value's run function and returns the dispatch lines that call them, and the names of the values of the snapshot, quoted: a record value whose class has no public Open, and that no snapshot holds, has no line.
func (d *driver) values() (lines string, together []string) {
	var dispatch strings.Builder
	for _, v := range d.g.values {
		leave := d.g.enter(v.Name)
		open := d.openExpr(v)
		if v.Reload {
			together = append(together, quote(v.Name))
		}
		if open != "" {
			d.defs.WriteString(d.run(v, open))
			fmt.Fprintf(&dispatch, "    if (value == %s) {\n        s = %s;\n        return Run_%s(b, o, e);\n    }\n", quote(v.Name), d.g.own()+detailPrefix+d.g.pl.AllocPerByteName(v), v.Name)
		}
		leave()
	}
	return dispatch.String(), together
}

// openExpr is the public from-bytes entry of v: for a @reload value, which has none, its snapshot's Load and v's getter (CODEGEN.md §5.11); its container's Open, its record's static Open when v is that record's only value, or the free Open<V> of any other record value (CODEGEN.md §5.9); "" when it has none.
func (d *driver) openExpr(v *ir.Value) string {
	g := d.g
	if v.Reload {
		return fmt.Sprintf(binDriverOpenedText, g.own()+g.pl.SnapshotName(), g.pl.SnapshotGetter(v))
	}
	if v.Type.Kind != types.Record {
		return g.own() + g.pl.ContainerName(v) + scopeSep + ir.CppOpen
	}
	rec, ok := v.Type.Named.(*ir.Record)
	switch {
	case !ok:
		return ""
	case g.pl.FreeLoader(v) != "":
		return g.own() + g.pl.OpenName(v)
	case g.loaders[rec] != nil:
		return g.typeName(rec) + scopeSep + ir.CppOpen
	}
	return ""
}

// run is the run function of v: open, dump, the address rule (DECISIONS 401).
func (d *driver) run(v *ir.Value, open string) string {
	text := driverRuns[v.Type.Kind]
	if v.Type.Kind == types.Record {
		d.need(v.Type.Named)
		return fmt.Sprintf(text, v.Name, open)
	}
	rec, ok := v.Type.Elem.Named.(*ir.Record)
	if !ok {
		d.g.malformed(dataValueKind, v.Name)
		return ""
	}
	d.need(rec)
	key, find := d.rowKey(v)
	return fmt.Sprintf(text, v.Name, open, key, find, quote(driverAddrText))
}

// rowKey is the statement dumping row i's key into o and the condition that its lookups do not give the row's address: a table's id (a coded table's by position or wire, and Get), a keyed list's key field.
func (d *driver) rowKey(v *ir.Value) (dump, bad string) {
	row, miss, call := "c->At(i)", "c->Find(%s) != &c->At(i)", "%s(o, %s)"
	if kf := d.g.keyFieldOf(v); kf != nil {
		get := row + memberAccess + d.g.getterName(kf) + callSuffix
		return fmt.Sprintf(call, d.keyShape(kf.Type), get), fmt.Sprintf(miss, get)
	}
	id := row + memberAccess + idGetter + callSuffix
	if d.g.containerSpec(v).code == nil {
		return fmt.Sprintf(call, driverDump, id), fmt.Sprintf(miss, id)
	}
	return fmt.Sprintf(call, driverID, id), fmt.Sprintf(miss, fmt.Sprintf("ToWire(%s)", id)) + fmt.Sprintf(" || &c->Get(%s) != &c->At(i)", id)
}

// keyShape dumps a keyed list's key column: the key field as its getter gives it, a ref's key without its `@`.
func (d *driver) keyShape(t ir.TypeRef) string {
	if t.Kind == types.Ref {
		return d.refKey(t)
	}
	return d.shape(t)
}
