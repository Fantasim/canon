package cgen

import (
	_ "embed"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

var (
	//go:embed text/acquire_reads.txt
	acquireReadsText string
	//go:embed text/acquire_none.txt
	acquireNoneText string
	//go:embed text/wrapper_reads.txt
	wrapperReadsText string
)

// foreignPkg is an import whose types this emit names, from its own IR (DECISIONS 752 (1)): its emit c, plan, layout, and
// the type blocks and stamps its header writes (CS-04 rules 1 and 2, CS-16).
type foreignPkg struct {
	e      *ir.Emit
	pl     *ir.CNamePlan
	lay    *clayout.Package
	types  []typeText
	stamps []stampPair
}

// plan is the C name plan of the package declaring t: this emit's, or the emit c of the import declaring it, whose
// header the header then includes (CS-16).
func (g *gen) plan(t ir.Type) *ir.CNamePlan {
	return g.planOf(ir.PkgOf(t))
}

// planOf is the C name plan of package pkg's emit c as this emit names its types: its own, or an import's (planOf).
func (g *gen) planOf(pkg string) *ir.CNamePlan {
	if pkg == "" || pkg == g.p.Name {
		return g.pl
	}
	f := g.foreignOf(pkg)
	if f == nil {
		return g.pl // g.err says why; Generate returns it
	}
	g.includes[pkg] = true
	return f.pl
}

// importOf is import pkg's ref and its emit c as this generation's view leaves it: the importer's CopyOf view first, so
// every package another package's blocks name is the copy the importer's output includes (DECISIONS 754 (1)).
func (g *gen) importOf(pkg string) (*ir.PackageRef, *ir.Emit) {
	i := slices.IndexFunc(g.p.Imports, func(r *ir.PackageRef) bool { return r.Name == pkg })
	if i < 0 {
		return nil, nil
	}
	j := slices.IndexFunc(g.p.Imports[i].Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetC })
	if j < 0 {
		return g.p.Imports[i], nil
	}
	return g.p.Imports[i], g.p.Imports[i].Emits[j]
}

// foreignOf is import pkg's foreignPkg, made from its own IR when first named and shared by the whole generation; nil,
// with g.err set, when pkg is no import with an emit c and an IR (E8004 noEmit and kin, stage E's first) or meets
// itself (E2002).
func (g *gen) foreignOf(pkg string) *foreignPkg {
	if f, ok := g.foreign[pkg]; ok {
		if f == nil && g.err == nil {
			g.err = fmt.Errorf(fmtWrap, errMalformed, pkg)
		}
		return f
	}
	g.foreign[pkg] = nil
	ref, e := g.importOf(pkg)
	if ref == nil || e == nil || ref.Package == nil {
		g.err = fmt.Errorf(fmtWrap, errMalformed, pkg)
		return nil
	}
	f, err := g.typeBlocksOf(ref.Package, e)
	if err != nil {
		if g.err == nil {
			g.err = fmt.Errorf(fmtWrap, err, pkg)
		}
		return nil
	}
	g.foreign[pkg] = f
	return f
}

// typeBlocksOf writes package p's type blocks as its emit e writes them, to read their names, texts and stamps, through a
// view of p whose imports are this generation's: the importer's copies, transitively (DECISIONS 754 (1)). The cache it
// fills, g.foreign, lives for one Generate, that is one copy.
func (g *gen) typeBlocksOf(p *ir.Package, e *ir.Emit) (*foreignPkg, error) {
	view := *p
	view.Imports = slices.Clone(g.p.Imports)
	for _, ref := range p.Imports {
		if !slices.ContainsFunc(view.Imports, func(r *ir.PackageRef) bool { return r.Name == ref.Name }) {
			view.Imports = append(view.Imports, ref) // one the importer's view lacks names no block the importer names
		}
	}
	sub := &gen{p: &view, e: e, pl: ir.PlanCNames(&view, e), arrays: map[string]*cArray{}, foreign: g.foreign, includes: map[string]bool{}}
	lay, err := declaredOf(&view, e)
	if err != nil {
		return nil, err
	}
	sub.lay = lay
	if err := sub.typeBlocks(); err != nil {
		return nil, err
	}
	if sub.err != nil {
		return nil, sub.err
	}
	return &foreignPkg{e: e, pl: sub.pl, lay: lay, types: sub.types, stamps: sub.stamps}, nil
}

// declaredOf is what p's type blocks read under emit e (DECISIONS 756 (1)): a baked emit's tables' id blocks, enums and
// classes, none of its values; a types emit's layout, which reads no value already.
func declaredOf(p *ir.Package, e *ir.Emit) (*clayout.Package, error) {
	if e.Mode == ir.ModeBaked {
		return clayout.Declared(p), nil
	}
	return layoutOf(p, e)
}

// includeLines are the headers of the imports the header names, by relative path, in byte order (CS-01, CS-16, §2.8).
func (g *gen) includeLines() string {
	var headers []string
	for pkg := range g.includes { //canon:unordered sorted below
		if _, e := g.importOf(pkg); e != nil {
			headers = append(headers, path.Join(ir.RelPath(g.e.Dir, e.Dir), lastSegment(pkg)+cppruntime.HeaderSuffix))
		}
	}
	slices.Sort(headers)
	var w writer
	for _, h := range headers {
		w.write(fmt.Sprintf(includeLineFormat, h))
	}
	return w.String()
}

// foreignStamps are the stamped names of every import's blocks the generation met, in package order.
func (g *gen) foreignStamps() []stampPair {
	var out []stampPair
	for _, pkg := range slices.Sorted(maps.Keys(g.foreign)) {
		if f := g.foreign[pkg]; f != nil {
			out = append(out, f.stamps...)
		}
	}
	return out
}

// named are the type blocks whose names text holds, this package's and its imports', in package-path order, then
// declaration order (CS-04 rule 2; DECISIONS 751 (3)).
func (g *gen) named(text string) []typeText {
	words := map[string]bool{}
	for _, w := range wordPattern.FindAllString(text, -1) {
		words[w] = true
	}
	all := slices.Clone(g.types)
	for _, pkg := range slices.Sorted(maps.Keys(g.foreign)) {
		if f := g.foreign[pkg]; f != nil {
			all = append(all, f.types...)
		}
	}
	var out []typeText
	for _, t := range all {
		if slices.ContainsFunc(t.names, func(n string) bool { return words[n] }) {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b typeText) int {
		if c := strings.Compare(a.pkg, b.pkg); c != 0 {
			return c
		}
		return a.rank - b.rank
	})
	return out
}

// stampReads are the redeclarations of the stamp objects of the other packages' type blocks text names, and the lines
// reading each once through a volatile pointer, in rule 2's order (CS-04 rule 4).
func (g *gen) stampReads(text string) (externs, reads string) {
	var e, r writer
	for _, t := range g.named(text) {
		if t.pkg != g.p.Name {
			e.line(0, externStampFormat, t.object)
			r.line(1, volatileReadFormat, t.object)
		}
	}
	return e.String(), r.String()
}

// acquireText is Get<V>(): the container's address, NULL for an optional value that is none, after a volatile read of
// its own stamp object, then of each other package's type stamp object the value's block names (CS-04 rule 4; DECISIONS 753 (2), 764).
func acquireText(container, acquire, object, reads string, none bool) string {
	var own writer
	own.line(1, volatileReadFormat, object)
	if none {
		return fmt.Sprintf(acquireNoneText, container, acquire, object, own.String()+reads)
	}
	return fmt.Sprintf(acquireReadsText, container, acquire, object, own.String()+reads)
}

// wrapper is a container-less accessor's static inline wrapper of its stamped definition: its result, name, parameters,
// the stamped name it calls and the arguments it passes.
type wrapper struct {
	ret, name, params, stamped, args string
}

// text is the wrapper, after the volatile reads (CS-04 rule 4).
func (w wrapper) text(reads string) string {
	if reads == "" {
		return fmt.Sprintf(wrapperFormat, w.ret, w.name, w.params, w.stamped, w.args) + newline
	}
	return fmt.Sprintf(wrapperReadsText, w.ret, w.name, w.params, w.stamped, w.args, reads)
}
