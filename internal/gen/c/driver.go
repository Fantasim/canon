package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// A value's lines in the driver's main (CT-02).
var (
	//go:embed text/driver/put_literal.txt
	putLiteralFormat string
	//go:embed text/driver/run_end.txt
	runEndText string
	//go:embed text/driver/block_open_line.txt
	blockOpenLine string
	//go:embed text/driver/block_close_line.txt
	blockCloseLine string
	//go:embed text/driver/acquire.txt
	acquireFormat string
	//go:embed text/driver/class_call.txt
	classCallFormat string
	//go:embed text/driver/opt_coll_root.txt
	optCollRootFormat string
	//go:embed text/driver/opt_class_root.txt
	optClassRootFormat string
	//go:embed text/driver/opt_root.txt
	optRootFormat string
)

//go:embed text/driver.txt
var driverText string

// DriverSource is the test-only C twin of cppgen.BakedDriverSource for p's baked emit c (CODEGEN.md §8a.11 CT-02, CT-03, CT-09, CT-13, CT-14): per selected value `== <package>.<value>` and its CONFORMANCE.md §9.2 dump read through the getters and checked against Read and the views; `traps` lists its trap probes; for a data emit, the driver of its binary reader (binDriverSource).
func DriverSource(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	if e != nil && e.Mode == ir.ModeData {
		return binDriverSource(p, e)
	}
	d, err := newDriver(p, e)
	if err != nil {
		return nil, err
	}
	var items []driverItem
	for _, v := range p.Values {
		if e.Values == nil || slices.Contains(e.Values, v.Name) {
			items = append(items, d.valueItem(v))
		}
	}
	last := lastSegment(p.Name)
	src, err := d.source(last+cppruntime.HeaderSuffix, items)
	if err != nil {
		return nil, err
	}
	return []ir.File{{Path: last + driverSuffix, Content: []byte(src)}}, nil
}

// driverItem is one block the driver prints: its value (a name and, for a value, its type), container, acquisition and
// root position; a list or map constant's accessors take no container (bare); body, when set, prints it instead.
type driverItem struct {
	v                        *ir.Value
	container, acquire, root string
	bare                     bool
	body                     func(*driver) string
}

// driver writes one package's driver: the generation whose names it reads, the recursive classes and their cuts, the
// functions and statics written, the item being printed, and the trap probes met. A test program, it reads the
// reference-layout members of handles and views (at_, n_, <f>_, has_; CS-17, CS-21), which a user's code does not.
type driver struct {
	g                        *gen
	cuts                     map[string][]string
	recursive, done          map[string]bool
	fns, statics             strings.Builder
	value                    *ir.Value
	container, acquire, root string
	self                     string
	rootClass                ir.Type
	n                        int
	probes                   []probe
}

// newDriver is the driver of p's baked emit e: its plan and layout as Generate reads them, and every recursive class of
// p and of its imports (CL-02).
func newDriver(p *ir.Package, e *ir.Emit) (*driver, error) {
	if p == nil || e == nil || e.Target != ir.TargetC || e.Mode != ir.ModeBaked || p.Name == "" {
		return nil, ErrEmit
	}
	g := newGen(p, e, map[string]*foreignPkg{})
	if problems := g.pl.Problems(); len(problems) > 0 {
		return nil, fmt.Errorf(fmtWrap, ErrNames, problems[0].Name)
	}
	lay, err := clayout.Layout(p)
	if err != nil {
		return nil, err
	}
	g.lay = lay
	d := &driver{g: g, cuts: map[string][]string{}, recursive: map[string]bool{}, done: map[string]bool{}}
	classes := slices.Clone(lay.Classes)
	for _, ref := range p.Imports {
		if r, e := g.importOf(ref.Name); r == nil || e == nil || r.Package == nil {
			continue // an import with no emit c names no type of this package's values (E8004 noEmit)
		}
		f := g.foreignOf(ref.Name)
		if f == nil {
			return nil, g.err
		}
		classes = append(classes, f.lay.Classes...) // an import's recursive classes are its own (CL-02)
	}
	for _, c := range classes {
		d.recursive[c.Name] = true
		d.cuts[c.Name] = c.Cuts
	}
	return d, nil
}

// valueItem is value v as the driver prints it: its container, acquisition and root position (CS-04, CS-10).
func (d *driver) valueItem(v *ir.Value) driverItem {
	pl := d.g.pl
	return driverItem{v: v, container: pl.Container(v), acquire: pl.Acquire(v), root: pl.RootPosition(v)}
}

// source is the driver's text: the frame with its statics, functions, misses, probes and each item's run.
func (d *driver) source(header string, items []driverItem) (string, error) {
	var runs strings.Builder
	for _, it := range items {
		d.enter(it)
		fmt.Fprintf(&runs, putLiteralFormat, quote(runHead+d.g.p.Name+qnameSep+it.v.Name+newline, true))
		runs.WriteString(d.root0(it))
		runs.WriteString(runEndText)
		if !it.bare && it.body == nil {
			d.valueProbes(it)
		}
	}
	misses := d.misses()
	names, cases := d.probeTexts()
	if d.g.err != nil {
		return "", d.g.err
	}
	return fmt.Sprintf(driverText, header, d.statics.String(), d.fns.String(), misses, names, cases, runs.String()), nil
}

// enter makes it the item being printed: its value, container, root, and the class of a recursive record or variant value.
func (d *driver) enter(it driverItem) {
	d.value, d.container, d.acquire, d.root, d.rootClass, d.self = it.v, it.container, it.acquire, it.root, nil, selfName
	if it.bare {
		d.self = ""
	}
	if c := classOf(bare(&it.v.Type)); c != nil && d.recursive[c.QName()] {
		d.rootClass = c
	}
}

// root0 prints an item from its acquisition: a scalar's getter, a record's or variant's one instance, a collection.
func (d *driver) root0(it driverItem) string {
	switch {
	case it.body != nil:
		return it.body(d)
	case it.bare:
		return blockOpenLine + d.rootColl(it.root, &it.v.Type) + blockCloseLine
	}
	t := &it.v.Type
	if c := classOf(bare(t)); t.Kind == types.Optional && c != nil {
		return fmt.Sprintf(optClassRootFormat, it.container, it.acquire, d.classFn(it.root, "", c)) // NULL when none (DECISIONS 764)
	}
	if t.Kind == types.Optional && t.Elem != nil && containedKinds[t.Elem.Kind] {
		return fmt.Sprintf(optCollRootFormat, it.container, it.acquire, d.rootColl(it.root, t.Elem)) // NULL when none (DECISIONS 764)
	}
	if t.Kind == types.Optional && t.Elem != nil {
		return fmt.Sprintf(optRootFormat, d.leafType(t.Elem), it.acquire, d.leaf(t.Elem, optRootVar))
	}
	if !containedKinds[t.Kind] {
		return d.leaf(t, it.acquire+callMark)
	}
	acq := fmt.Sprintf(acquireFormat, it.container, it.acquire)
	if c := classOf(t); c != nil {
		return acq + fmt.Sprintf(classCallFormat, d.classFn(it.root, "", c))
	}
	return acq + d.rootColl(it.root, t) + blockCloseLine
}

// arg is the arguments of a call on the item: the container, then rest; rest alone for a constant (CS-08).
func (d *driver) arg(rest string) string {
	switch {
	case d.self == "":
		return rest
	case rest == "":
		return d.self
	}
	return d.self + argSep + rest
}

// fresh is a C local named s and a number no other local of the driver has, so that no block shadows another.
func (d *driver) fresh(s string) string {
	d.n++
	return fmt.Sprintf(freshFormat, s, d.n)
}

// malformed records IR no valid program gives, which Generate would refuse first.
func (d *driver) malformed(what string) {
	if d.g.err == nil {
		d.g.err = fmt.Errorf(fmtWrap, errMalformed, what)
	}
}
