package conform

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// site is a fn that gets vectors, with its declaration. owner names its record or case as messages do (`Potion`, `Reward.item`),
// "" for a package fn; label names the fn (`Potion.healFor`); structured marks each structured parameter; keys, edges and fusions
// are what its body adds (DECISIONS 531, 544); table is a lookup's, nil for a translated fn (DECISIONS 530).
type site struct {
	fn         *ir.ExportFn
	obj        check.Object
	sig        *types.FuncType
	decl       *syntax.FnDecl
	owner      string
	label      string
	pkg        string
	method     bool
	structured []bool
	keys       []value.Value
	edges      edgeSet
	fusions    []fusionShape
	table      *ir.LookupTable
}

// hasInputs reports structured inputs, a receiver or a structured parameter, whose values only test calls give (CONFORMANCE.md §6.1).
func (s *site) hasInputs() bool {
	return s.method || slices.Contains(s.structured, true)
}

// span is the fn's name in its declaration, where E9008 and E9009 point.
func (s *site) span() source.Span {
	return s.obj.File().Span(s.decl.Name)
}

// fnKey is an export fn by owner and name.
type fnKey struct {
	owner, name string
}

// translated is every fn of p that gets vectors, translated fns and package lookups over a bounded integer (CONFORMANCE.md §6): methods of its own types in order, then package fns; one the checker left broken is skipped, its findings reported.
func translated(prog *check.Program, p *ir.Package) ([]*site, error) {
	c := &collector{defs: declared(prog, p.Name), info: prog.Info, pkg: p.Name, reach: refusedReach{}}
	for _, t := range p.Types {
		for _, m := range ownMethods(p.Name, t) {
			if err := c.add(m.owner, m.fns); err != nil {
				return nil, err
			}
		}
	}
	if err := c.add("", p.Fns); err != nil {
		return nil, err
	}
	return c.sites, nil
}

// collector gathers the translated fns of one package.
type collector struct {
	defs  map[fnKey]*syntax.FnDecl
	info  *check.Info
	pkg   string
	sites []*site
	reach refusedReach
}

// add adds the fns among fns, declared under owner, that get vectors: translated fns, and package lookups over a bounded integer, whose entry checks and index are generated code (CONFORMANCE.md §6, DECISIONS 530 (D-INTLOOKUP)).
func (c *collector) add(owner string, fns []*ir.ExportFn) error {
	for _, fn := range fns {
		lookup := intLookup(owner, fn)
		if fn.Kind != ir.FnTranslated && !lookup {
			continue
		}
		s, err := newSite(c.defs, c.info, c.pkg, owner, fn)
		if err != nil {
			return err
		}
		switch {
		case s == nil:
		case lookup: // a lookup is data: its vectors read its table (DECISIONS 530)
			s.table = fn.Table
			c.sites = append(c.sites, s)
		case !c.reach.reaches(fn): // a refused fn, or one reaching one, gets no vector (CONFORMANCE.md §6.5, DECISIONS 523 (D-CTLREC), 579)
			s.readBody(fn.Body)
			c.sites = append(c.sites, s)
		}
	}
	return nil
}

// methodSet is the export methods of one record or case.
type methodSet struct {
	owner string
	fns   []*ir.ExportFn
}

// ownMethods is the methods of a record, or of each case of a variant, declared in package pkg.
func ownMethods(pkg string, t ir.Type) []methodSet {
	switch x := t.(type) {
	case *ir.Record:
		if x.Pkg == pkg {
			return []methodSet{{owner: x.Name, fns: x.Methods}}
		}
	case *ir.Variant:
		if x.Pkg != pkg {
			return nil
		}
		out := make([]methodSet, len(x.Cases))
		for i, c := range x.Cases {
			out[i] = methodSet{owner: x.Name + ownerSep + c.Name, fns: c.Methods}
		}
		return out
	}
	return nil
}

// newSite is fn with its declaration, nil when the checker left it broken (TYPES.md §1).
func newSite(defs map[fnKey]*syntax.FnDecl, info *check.Info, pkg, owner string, fn *ir.ExportFn) (*site, error) {
	s := &site{fn: fn, owner: owner, label: fn.Name, pkg: pkg, method: owner != ""}
	if s.method {
		s.label = owner + ownerSep + fn.Name
	}
	s.decl = defs[fnKey{owner, fn.Name}]
	if s.decl == nil {
		return nil, fmt.Errorf(fmtNamed, ErrNoDecl, pkg+ownerSep+s.label)
	}
	s.obj = info.Defs[s.decl.Name]
	if s.obj == nil || info.Broken[s.obj] {
		return nil, nil
	}
	sig, ok := s.obj.Type().(*types.FuncType)
	if !ok || len(sig.Params) != len(fn.Params) {
		return nil, nil
	}
	s.sig = sig
	s.structured = make([]bool, len(sig.Params))
	for i, p := range sig.Params {
		s.structured[i] = structuredType(p)
	}
	return s, nil
}

// structuredType reports a structured parameter's type: a record, an optional record or a variant (CONFORMANCE.md §2.1).
func structuredType(t types.Type) bool {
	b := t.Base()
	if o, isOpt := b.(*types.OptionalType); isOpt {
		return o.Elem.Base().Kind() == types.Record
	}
	return b.Kind() == types.Record || b.Kind() == types.Variant
}

// declared is every fn declaration of package pkg: top level, and in record and case bodies.
func declared(prog *check.Program, pkg string) map[fnKey]*syntax.FnDecl {
	out := map[fnKey]*syntax.FnDecl{}
	for _, cp := range prog.Packages {
		if cp.Path != pkg {
			continue
		}
		for _, f := range cp.Files {
			for _, d := range f.Decls {
				declaredIn(out, d)
			}
		}
	}
	return out
}

// brokenTests reports a test of pkg the checker left broken: an error of its own or of what it names.
func brokenTests(prog *check.Program, pkg string) bool {
	for _, cp := range prog.Packages {
		if cp.Path != pkg {
			continue
		}
		for _, obj := range cp.Decls {
			if obj.Kind() == check.ObjTest && prog.Info.Broken[obj] {
				return true
			}
		}
	}
	return false
}

func declaredIn(out map[fnKey]*syntax.FnDecl, d syntax.Decl) {
	switch x := d.(type) {
	case *syntax.FnDecl:
		if x.Name != nil {
			out[fnKey{"", x.Name.Name}] = x
		}
	case *syntax.RecordDecl:
		if x.Name != nil && x.Body != nil {
			bodyFns(out, x.Name.Name, x.Body.Items)
		}
	case *syntax.VariantDecl:
		for _, it := range x.Items {
			c, ok := it.(*syntax.VariantCase)
			if ok && x.Name != nil && c.Name != nil && c.Body != nil {
				bodyFns(out, x.Name.Name+ownerSep+c.Name.Name, c.Body.Items)
			}
		}
	}
}

func bodyFns(out map[fnKey]*syntax.FnDecl, owner string, items []syntax.RecordItem) {
	for _, it := range items {
		if d, ok := it.(*syntax.FnDecl); ok && d.Name != nil {
			out[fnKey{owner, d.Name.Name}] = d
		}
	}
}

// objects is the declared object of each site, in order.
func objects(sites []*site) []check.Object {
	out := make([]check.Object, len(sites))
	for i, s := range sites {
		out[i] = s.obj
	}
	return out
}

// methodTable finds the precomputed methods (export, no parameter) of any record or case of the program, read like fields of self or a structured parameter (CONFORMANCE.md §2.2).
type methodTable struct {
	prog  *check.Program
	decls map[string]map[fnKey]*syntax.FnDecl
}

// ownerKey is a record or case by package and owner name (`Potion`, `Reward.item`).
type ownerKey struct {
	pkg, owner string
}

// newMethodTable is the table over the checked program, whose declarations it indexes per package when first asked.
func newMethodTable(prog *check.Program) *methodTable {
	return &methodTable{prog: prog, decls: map[string]map[fnKey]*syntax.FnDecl{}}
}

// of is root's precomputed method name, nil when root is no record or case value, its type has no such method, or the checker left it broken.
func (m *methodTable) of(root value.Value, name string) check.Object {
	k, methods, ok := ownerOf(root)
	if !ok || !slices.ContainsFunc(methods, func(x *types.Method) bool { return x.Name == name && precomputedMethod(x) }) {
		return nil
	}
	defs, known := m.decls[k.pkg]
	if !known {
		defs = declared(m.prog, k.pkg)
		m.decls[k.pkg] = defs
	}
	d := defs[fnKey{k.owner, name}]
	if d == nil {
		return nil
	}
	if obj := m.prog.Info.Defs[d.Name]; obj != nil && !m.prog.Info.Broken[obj] {
		return obj
	}
	return nil
}

// precomputedMethod reports an export method without parameters, which the build computes per receiver (SPEC §9.4).
func precomputedMethod(x *types.Method) bool {
	return x.Export && x.Type != nil && len(x.Type.Params) == 0
}

// ownerOf is the record or case of a value as declared keys its methods, and its methods.
func ownerOf(v value.Value) (ownerKey, []*types.Method, bool) {
	rec, ok := v.(*value.Record)
	if !ok || rec.T == nil {
		return ownerKey{}, nil, false
	}
	switch t := rec.T.Base().(type) {
	case *types.RecordType:
		return ownerKey{t.Pkg, t.Name}, t.Methods, true
	case *types.AppliedRecord:
		return ownerKey{t.Rec.Pkg, t.Rec.Name}, t.Rec.Methods, true
	case *types.CaseType:
		return ownerKey{t.Variant.Pkg, t.Variant.Name + ownerSep + t.Name}, t.Methods, true
	}
	return ownerKey{}, nil, false
}
