package ir

import (
	"path"
	"strings"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// packageDir is the display path of a package's directory, `/`-separated (CODEGEN.md §2.4).
func packageDir(cp *check.Package) string {
	for _, f := range sourceFiles(cp) {
		if f.Src != nil {
			return path.Dir(f.Src.Path)
		}
	}
	return ""
}

// packageDoc is the package doc of every source file in path order, joined by a blank line (GRAMMAR.md §9.1).
func packageDoc(cp *check.Package) string {
	var docs []string
	for _, f := range sourceFiles(cp) {
		if f.Doc != nil && f.Doc.Text != "" {
			docs = append(docs, f.Doc.Text)
		}
	}
	return strings.Join(docs, docSep)
}

// local reports a `local` declaration; everything else is public.
func local(m *syntax.Modifiers) bool {
	return m != nil && m.Local.Valid()
}

// exported reports an `export fn` (SPEC §9.4).
func exported(d *syntax.FnDecl) bool { return d.Mods != nil && d.Mods.Export.Valid() }

// assemble builds u's types, constants, values and package fns, each list in declaration order (CODEGEN.md §2.7): every public type, constant and export fn, and every public value.
func (s *stage) assemble(u *unit) {
	for i, obj := range u.cp.Decls {
		s.assembleDecl(u, obj, i)
	}
	for _, v := range u.values {
		u.p.Values = append(u.p.Values, v.v)
	}
}

// assembleDecl adds one top-level declaration of u, if it is public (CODEGEN.md §2.7) and not broken: a broken declaration never enters the emit IR (decision 213), and everything naming it is broken too (TYPES.md §1, decision 209).
func (s *stage) assembleDecl(u *unit, obj check.Object, order int) {
	if s.info.Broken[obj] {
		return
	}
	switch d := obj.Decl().(type) {
	case *syntax.RecordDecl, *syntax.EnumDecl, *syntax.VariantDecl, *syntax.TypeDecl:
		if t := s.publicType(obj); t != nil {
			orderType(t, u.p.Name, order)
			u.p.Types = append(u.p.Types, t)
		}
	case *syntax.ConstDecl:
		s.assembleConst(u, obj, d, order)
	case *syntax.LetDecl:
		s.assembleLet(u, obj, d, order)
	case *syntax.FnDecl:
		s.assembleFn(u, obj, d)
	}
}

func (s *stage) assembleConst(u *unit, obj check.Object, d *syntax.ConstDecl, order int) {
	if local(d.Mods) {
		return
	}
	c := &constSite{c: s.constant(obj, d, !u.extra), obj: obj, decl: d}
	c.c.Order = order
	s.nodeSites[c.c] = declSite{file: obj.File(), node: d.Name}
	u.consts = append(u.consts, c)
	u.p.Consts = append(u.p.Consts, c.c)
}

func (s *stage) assembleLet(u *unit, obj check.Object, d *syntax.LetDecl, order int) {
	if local(d.Mods) {
		return
	}
	v := s.letValue(obj, d, !u.extra || isTable(obj.Type()))
	v.v.Order = order
	s.nodeSites[v.v] = v.span()
	u.values = append(u.values, v)
}

// isTable reports a let typed a table, whose entries are ids an importer's c output reads (DECISIONS 752 (5)).
func isTable(t types.Type) bool { return t.Kind() == types.Table }

// orderType sets the rank of a record, enum, variant or dependent type package pkg declares among its declarations, by file path then offset (CODEGEN.md §2.7, DECISIONS 752 (2)); another package's type keeps its own.
func orderType(t Type, pkg string, order int) {
	if PkgOf(t) != pkg {
		return
	}
	switch x := t.(type) {
	case *Record:
		x.Order = order
	case *Enum:
		x.Order = order
	case *Variant:
		x.Order = order
	case *Dependent:
		x.Order = order
	}
}

func (s *stage) assembleFn(u *unit, obj check.Object, d *syntax.FnDecl) {
	sig, ok := obj.Type().(*types.FuncType)
	if !ok || !exported(d) {
		return
	}
	site := s.exportFn(obj, d, sig, false)
	u.fns = append(u.fns, site)
	if annotation(d.Annotations, syntax.AnnText) != nil && check.TextPlaced(d, sig) {
		site.text = true
		u.p.TextFns = append(u.p.TextFns, site.fn)
		return
	}
	u.p.Fns = append(u.p.Fns, site.fn)
}

// publicType is the IR of a public record, enum, variant or dependent type; an alias and a type function without a match have no name in generated code (CODEGEN.md §4.4).
func (s *stage) publicType(obj check.Object) Type {
	if isLocalDecl(obj.Decl()) {
		return nil
	}
	switch t := obj.Type().(type) {
	case *types.RecordType:
		return s.record(t)
	case *types.EnumType:
		return s.enum(t)
	case *types.VariantType:
		return s.variant(t)
	case *types.DepUnionType:
		if t.Fn != nil && t.Fn.Scrutinee != nil {
			return s.dependent(t.Fn)
		}
	}
	return nil
}

// isLocalDecl reports a record, enum, variant, type, const, let or fn declared `local`; nothing generates it (TYPES.md §3.7).
func isLocalDecl(n syntax.Node) bool {
	switch d := n.(type) {
	case *syntax.RecordDecl:
		return local(d.Mods)
	case *syntax.EnumDecl:
		return local(d.Mods)
	case *syntax.VariantDecl:
		return local(d.Mods)
	case *syntax.TypeDecl:
		return local(d.Mods)
	case *syntax.ConstDecl:
		return local(d.Mods)
	case *syntax.LetDecl:
		return local(d.Mods)
	case *syntax.FnDecl:
		return local(d.Mods)
	}
	return false
}

// constant is a public const and its value.
func (s *stage) constant(obj check.Object, d *syntax.ConstDecl, force bool) *Const {
	c := s.constDecl(obj, d)
	if !force {
		return c
	}
	if v, ok := s.in.Host.Value(s.ctx, obj.Pkg(), obj.Name()); ok {
		c.V = v
	}
	return c
}

// letValue is a public let: its declared type, @reload, and when force its value and table ids (EMT-04); an extra package forces its tables alone, its other lets keeping a nil V (DECISIONS 752 (5), EVALUATION.md EVL-01 phase 2).
func (s *stage) letValue(obj check.Object, d *syntax.LetDecl, force bool) *valueSite {
	v := s.letDecl(obj, d)
	if !force {
		return &valueSite{v: v, obj: obj, decl: d, t: obj.Type()}
	}
	if val, ok := s.in.Host.Value(s.ctx, obj.Pkg(), obj.Name()); ok {
		v.V = val
		v.IDs = tableIDs(val)
	}
	return &valueSite{v: v, obj: obj, decl: d, t: obj.Type()}
}

// constDecl is a public const as declared, without its value.
func (s *stage) constDecl(obj check.Object, d *syntax.ConstDecl) *Const {
	c := &Const{Name: obj.Name(), Doc: docOf(d.Doc), Type: s.ref(obj.Type())}
	n := nameOverrides(d.Annotations)
	c.Go, c.Cpp, c.TS, c.C = n.goName, n.cpp, n.ts, n.c
	c.CppDefines, c.HasCppDefines = definesOf(d.Annotations)
	return c
}

// letDecl is a public let as declared: its type, a coded table's IDSet included, @reload and name overrides, without its value.
func (s *stage) letDecl(obj check.Object, d *syntax.LetDecl) *Value {
	v := &Value{Name: obj.Name(), Doc: docOf(d.Doc), Type: s.ref(obj.Type()), Reload: annotation(d.Annotations, syntax.AnnReload) != nil}
	v.Type.Coded = s.codedSet(obj.Pkg(), obj.Name())
	n := nameOverrides(d.Annotations)
	v.Go, v.Cpp, v.TS, v.C = n.goName, n.cpp, n.ts, n.c
	return v
}

func docOf(d *syntax.DocComment) string {
	if d == nil {
		return ""
	}
	return d.Text
}
