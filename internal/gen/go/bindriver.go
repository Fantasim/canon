package gogen

import (
	_ "embed"
	"fmt"
	"go/format"
	"go/token"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The driver's frame, and the run function of each kind of value (ADR-0028 §9.6).
var (
	//go:embed text/bin_driver.txt
	binDriverText string
	//go:embed text/bin_driver_rows.txt
	binDriverRowsText string
	//go:embed text/bin_driver_retired.txt
	binDriverRetiredText string
	//go:embed text/bin_driver_value.txt
	binDriverValueText string
	//go:embed text/bin_driver_ord_format.txt
	binDriverOrdFormat string
	//go:embed text/bin_driver_dispatch_format.txt
	binDriverDispatchFormat string
	//go:embed text/bin_driver_opened_format.txt
	binDriverOpenedFormat string
)

// driver is one DriverSource: the generator of the reader, the import name of each package the driver names, the dump function of each class written once, and the ordinal table of each coded enum.
type driver struct {
	g        *gen
	aliases  map[string]string
	named    map[any]string
	ords     map[*ir.Enum]string
	classes  strings.Builder
	ordDecls strings.Builder
	temps    int
	holder   string
}

// DriverSource is the test-only driver of the data emit e of package p (ADR-0028 §9.6 Decision 1): it opens, from bytes, each `<value> <path>` line of its input with the reader of CODEGEN.md §5.9 and prints the verdict dump of CONFORMANCE.md §9.2 through public getters, the dependent branch and the enum position alone; a @reload value through its package's snapshot, its line naming a file of each value of it (ADR-0031 §5.2); `walk` and `alloc` modes; the address rule of DECISIONS 401 on every row.
func DriverSource(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	if p == nil || e == nil || e.Target != ir.TargetGo {
		return nil, ErrTarget
	}
	if e.Mode != ir.ModeData || e.GoImport == "" || !token.IsIdentifier(e.GoPackage) {
		return nil, fmt.Errorf("%w: go emit %s is no data emit with a package", ErrMalformed, e.Out)
	}
	d := &driver{g: newGen(p, e), aliases: map[string]string{}, named: map[any]string{}, ords: map[*ir.Enum]string{}}
	runs, dispatch, together := d.values()
	if d.g.err != nil {
		return nil, d.g.err
	}
	src := fmt.Sprintf(binDriverText, d.imports(), d.ordDecls.String(), d.classes.String(), runs, dispatch,
		strconv.Quote(driverUnknownText), strconv.Quote(driverModeText), strconv.Quote(driverNoPathText),
		strconv.Quote(driverUnreadText), strconv.Quote(driverFaultText), strconv.Quote(driverAddrText),
		strings.Join(together, listSep), strconv.Quote(driverOtherText))
	out, err := format.Source([]byte(src))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errFormat, err)
	}
	return []ir.File{{Path: e.GoPackage + "_driver.go", Content: out}}, nil
}

// values writes each value's run function and the lines of the dispatch that call them, and lists the names of those the snapshot holds, quoted.
func (d *driver) values() (runs, dispatch string, together []string) {
	var rb, db strings.Builder
	for _, v := range d.g.names.Emitted() {
		if v.Reload {
			together = append(together, strconv.Quote(v.Name))
		}
		name := d.g.names.ContainerName(v)
		rb.WriteString(d.run(v, name))
		fmt.Fprintf(&db, binDriverDispatchFormat, strconv.Quote(v.Name), name)
	}
	return rb.String(), db.String(), together
}

// open is what opens v from a file's bytes: its public Open, or, for a @reload value, which has none, its snapshot's Load and v's getter (CODEGEN.md §5.11).
func (d *driver) open(v *ir.Value, name string) string {
	if !v.Reload {
		return d.q(d.g.p.Name, d.g.names.OpenName(v))
	}
	snap := d.g.names.Snapshot()
	return fmt.Sprintf(binDriverOpenedFormat, d.q(d.g.p.Name, snap.Load), d.q(d.g.p.Name, snap.Type), name)
}

// run is the run function of v: open, dump, the address rule (DECISIONS 401).
func (d *driver) run(v *ir.Value, name string) string {
	defer d.g.enter(v.Name)()
	open := d.open(v, name)
	if ir.IsContainer(v) {
		return d.rows(v, name, open)
	}
	rec, ok := v.Type.Named.(*ir.Record)
	if !ok || v.Type.Kind != types.Record {
		d.g.failf(ErrMalformed, driverValueFormat, v.Name)
		return ""
	}
	return fmt.Sprintf(binDriverValueText, name, open, d.record(rec))
}

// q is name of package pkg as the driver writes it: under the import name of pkg's go emit.
func (d *driver) q(pkg, name string) string {
	alias, ok := d.aliases[pkg]
	if !ok {
		alias = d.aliasOf(pkg)
		d.aliases[pkg] = alias
	}
	return alias + dot + name
}

// aliasOf is the import name of package pkg: this package's reader, or one of the packages p imports.
func (d *driver) aliasOf(pkg string) string {
	if pkg == d.g.p.Name {
		return "own"
	}
	i := slices.IndexFunc(d.g.p.Imports, func(r *ir.PackageRef) bool { return r.Name == pkg })
	if i < 0 || d.g.goEmitOf(pkg) == nil {
		d.g.failf(ErrMalformed, driverNoEmitFormat, d.g.at, pkg)
		return pkg
	}
	return fmt.Sprintf("ext%d", i)
}

// imports are the packages the driver names, sorted by their import names.
func (d *driver) imports() string {
	var b strings.Builder
	for _, pkg := range slices.SortedFunc(maps.Keys(d.aliases), func(a, b string) int { return strings.Compare(d.aliases[a], d.aliases[b]) }) {
		path := d.g.e.GoImport
		if pkg != d.g.p.Name {
			path = d.g.goEmitOf(pkg).GoImport
		}
		fmt.Fprintf(&b, "\t%s %q\n", d.aliases[pkg], path)
	}
	return b.String()
}

// tmp is a fresh local of the driver's functions.
func (d *driver) tmp() string {
	d.temps++
	return fmt.Sprintf("x%d", d.temps)
}
