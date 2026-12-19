package golden

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
)

// shellFile is one bash or env file a package's emit writes, with the checked program its let and const types come from.
type shellFile struct {
	pkg             *ir.Package
	e               *ir.Emit
	display, golden string
	prog            *check.Program
	irs             []*ir.Package
}

// shellFiles are the bash and env files of the selected packages' emits, each listed in MANIFEST.
func (r roundTripper) shellFiles(t *testing.T) []shellFile {
	t.Helper()
	a, err := r.p.Analyze(context.Background(), r.selectors)
	if err != nil {
		t.Fatal(err)
	}
	selected := a.Selected()
	var files []shellFile
	for _, pkg := range a.IR() {
		if !slices.Contains(selected, pkg.Name) {
			continue
		}
		for _, e := range pkg.Emits {
			if e.Target != ir.TargetBash && e.Target != ir.TargetEnv {
				continue
			}
			at, ok := r.layout.Resolve(e.Out, e.From, source.Span{}, diag.NewBag(nil, ""))
			if !ok || !slices.ContainsFunc(r.entries, func(m manifestEntry) bool { return m.display == at.Display }) {
				t.Fatalf(notListedFmt, e.Out)
			}
			files = append(files, shellFile{pkg, e, at.Display, manifestGolden(at.Display), a.Program(), a.IR()})
		}
	}
	return files
}

// declTypes are the declared types of the lets and the consts of the package path in prog, by name: a value's own type may not say it (none).
func declTypes(prog *check.Program, path string) (lets, consts map[string]types.Type) {
	lets, consts = map[string]types.Type{}, map[string]types.Type{}
	for _, p := range prog.Packages {
		if p.Path != path {
			continue
		}
		for _, o := range p.Decls {
			switch o.Kind() {
			case check.ObjLet:
				lets[o.Name()] = o.Type()
			case check.ObjConst:
				consts[o.Name()] = o.Type()
			}
		}
	}
	return lets, consts
}

// selDecl is one declaration a bash or env emit writes: a const or a let.
type selDecl struct {
	name  string
	konst *ir.Const
	let   *ir.Value
}

// selection is what a bash or env emit writes (SH-04): every public const, then every public let, or the names of values in its order.
func selection(p *ir.Package, e *ir.Emit) []selDecl {
	var out []selDecl
	if e.Values == nil {
		for _, c := range p.Consts {
			out = append(out, selDecl{name: c.Name, konst: c})
		}
		for _, v := range p.Values {
			out = append(out, selDecl{name: v.Name, let: v})
		}
		return out
	}
	for _, name := range e.Values {
		i := slices.IndexFunc(p.Consts, func(c *ir.Const) bool { return c.Name == name })
		if i >= 0 {
			out = append(out, selDecl{name: name, konst: p.Consts[i]})
			continue
		}
		j := slices.IndexFunc(p.Values, func(v *ir.Value) bool { return v.Name == name })
		if j >= 0 {
			out = append(out, selDecl{name: name, let: p.Values[j]})
		}
	}
	return out
}

// shellRef is the reference of one shell file: the names and bytes it must define.
type shellRef struct {
	f    shellFile
	vars *shellVars
}

// reference is the reference of f: each selected let's emit json golden read with the let's type, each const's evaluated value, then SHELL.md §4 applied (ADR-0029 §5.4).
func (r roundTripper) reference(t *testing.T, f shellFile) shellRef {
	t.Helper()
	dec := newDecoder(t)
	dec.lets = r.letReader(t, f, map[string]*rv{})
	lets, consts := declTypes(f.prog, f.pkg.Name)
	var decls []refDecl
	for _, s := range selection(f.pkg, f.e) {
		if s.konst != nil {
			decls = append(decls, refDecl{s.name, consts[s.name], convValue(t, s.konst.V)})
			continue
		}
		decls = append(decls, refDecl{s.name, lets[s.name], dec.value(lets[s.name], r.letJSON(t, f.pkg, s.name), wireCtx{})})
	}
	return shellRef{f: f, vars: referenceVars(t, decls, f.e.Prefix)}
}

// letReader reads a let of any package of the project from its emit json golden, once: the target of a ref a dependent type reads through.
func (r roundTripper) letReader(t *testing.T, f shellFile, cache map[string]*rv) func(pkg, name string) (*rv, types.Type) {
	return func(pkg, name string) (*rv, types.Type) {
		t.Helper()
		lets, _ := declTypes(f.prog, pkg)
		if v, ok := cache[pkg+"."+name]; ok {
			return v, lets[name]
		}
		i := slices.IndexFunc(f.irs, func(p *ir.Package) bool { return p.Name == pkg })
		if i < 0 {
			t.Fatalf(noEmitFmt, pkg, name)
		}
		sub := newDecoder(t)
		sub.lets = r.letReader(t, f, cache)
		v := sub.value(lets[name], r.letJSON(t, f.irs[i], name), wireCtx{})
		cache[pkg+"."+name] = v
		return v, lets[name]
	}
}

// letJSON is the value of the let's first emit json golden that MANIFEST lists: the document's rows, else its value.
func (r roundTripper) letJSON(t *testing.T, pkg *ir.Package, let string) *jnode {
	t.Helper()
	mates, err := r.jsonGoldens(pkg, let)
	if err != nil {
		t.Fatal(err)
	}
	for _, mate := range mates {
		if !slices.ContainsFunc(r.entries, func(e manifestEntry) bool { return e.golden == mate }) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(r.expected, filepath.FromSlash(mate)))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := parseJSON(data)
		if err != nil {
			t.Fatalf(toolFmt, mate, err)
		}
		if rows := doc.get(docRows); rows != nil {
			return rows
		}
		return doc.get(docValue)
	}
	t.Fatalf(noEmitFmt, pkg.Name, let)
	return nil
}
