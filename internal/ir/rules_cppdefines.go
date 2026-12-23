package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// defineCheck is one package's walk over its defines: the first origin of each name, and the declarations already reported.
type defineCheck struct {
	s        *stage
	u        *unit
	consts   map[*Const]*constSite
	first    map[string]string
	reported map[any]bool
	c        bool // a c emit writes the defines too: its names meet C's keywords and the C runtime headers' (CN-08, DECISIONS 733)
	dataRun  bool // the run has a c data emit, and so canon_c_bin.h's names (cDataRun)
}

// checkCppDefines is the rules of @cpp(defines:) on a package with a cpp or c emit that writes them (CODEGEN.md §7.9, §8a.1 CS-01, §3.5 CN-08, DECISIONS 389, 390, 619, 733: defines judged for c, which writes C++'s bytes, C's own keywords and the runtime headers' names added, canon_c_bin.h's in a run with a c data emit, 779): E8012 `cppDefine` for a constant no #define holds, `definesTable` for a let that is no coded table; E8011 once per declaration, at its first bad name; E8005 for a name a line before wrote, at the later declaration. Every mode gen/cpp writes writes the defines, defines mode alone (DECISIONS 569 (D-CPPDEFINESONLY)), so a mode check refused keeps them judged (decision 213); an unbuilt one does not. The defines header is the package's, whichever of its cpp emits writes it (DECISIONS 612): it is judged once.
func (s *stage) checkCppDefines(u *unit) {
	writes := func(e *Emit) bool { return definesMode(e.Mode) && !unbuiltMode(e) }
	cWrites := anyEmit(u, TargetC, writes)
	if !anyEmit(u, TargetCpp, writes) && !cWrites {
		return
	}
	c := &defineCheck{s: s, u: u, consts: map[*Const]*constSite{}, first: map[string]string{}, reported: map[any]bool{}, c: cWrites, dataRun: s.cDataRun()}
	for _, site := range u.consts {
		c.consts[site.c] = site
	}
	lines := CppDefineLines(u.p)
	for _, d := range lines {
		c.line(d)
	}
	c.definesTables()
	if len(lines) == 0 {
		c.definesEmpty()
	}
}

// definesEmpty is E8009 `definesEmpty` at the target word of the package's first defines emit, once, when every public let with @cpp(defines:) is a coded table whose files write no entry: the emit would write no #define (CODEGEN.md §2.1, DECISIONS 695). With no such let it is check's finding; a let that is no coded table, or whose entries a load gives, is E8012's.
func (c *defineCheck) definesEmpty() {
	i := slices.IndexFunc(c.u.emits, func(es *emitSite) bool { return es.e.Target == TargetCpp && es.e.Mode == ModeDefines })
	if i >= 0 && c.onlyEmptyTables() {
		c.u.report(diag.E8009.AtDefinesEmpty(c.u.emits[i].span()))
	}
}

// onlyEmptyTables reports at least one public let with @cpp(defines:), each a coded table whose files write no entry.
func (c *defineCheck) onlyEmptyTables() bool {
	found := false
	for _, v := range c.u.values {
		if _, present := definesOf(v.decl.Annotations); !present || local(v.decl.Mods) {
			continue
		}
		keys, written := writtenEntries(sourceFiles(c.u.cp), v.decl)
		if !codedType(v.t) || !written || len(keys) > 0 {
			return false
		}
		found = true
	}
	return found
}

// definesTables is E8012 at each public let whose @cpp(defines:) has no written entries to define: `definesTable` at the let when it is no coded table, `definesLoaded` at the annotation when a load gives its entries, whose names the project scan cannot read (CODEGEN.md §7.9, DECISIONS 390, 619, 681); a local one is E1118's (checkTargetAnnotations).
func (c *defineCheck) definesTables() {
	for _, v := range c.u.values {
		_, present := definesOf(v.decl.Annotations)
		if !present {
			continue
		}
		if !codedType(v.t) {
			c.u.report(diag.E8012.AtDefinesTable(v.span().span(), v.v.Name))
		} else if _, written := writtenEntries(sourceFiles(c.u.cp), v.decl); !written {
			c.u.report(diag.E8012.AtDefinesLoaded(v.obj.File().Span(annotation(v.decl.Annotations, syntax.AnnCpp)), v.v.Name))
		}
	}
}

// line judges one define: its constant's type, then its name, then its duplicate.
func (c *defineCheck) line(d CppDefine) {
	if d.Const != nil && !hasDefineLiteral(d.Const.Type.Kind) {
		site := c.consts[d.Const]
		c.u.report(diag.E8012.AtCppDefine(site.span(), d.Const.Name, site.obj.Type()))
		return
	}
	if report := c.problem(d.Name); report != nil {
		if !c.reported[d.decl()] {
			c.reported[d.decl()] = true
			span := c.s.itemSpan(d.Member, c.s.itemSpan(d.decl(), source.Span{}))
			c.u.report(report(span, d.Name, d.origin()))
		}
		return
	}
	if prev, dup := c.first[d.Name]; dup {
		c.u.report(diag.E8005.AtDefine(c.s.itemSpan(d.decl(), source.Span{}), d.Name, prev, d.origin()))
		return
	}
	c.first[d.Name] = d.origin()
}

// problem is the E8011 a define name of this package earns: C++'s (defineProblem), then, when a c emit writes the defines, cReserved for a keyword of C23 that C++20 lacks (restrict, _Bool, …) or a runtime header's name (cRuntimeNames), which a macro would rewrite (CODEGEN.md §3.5 CN-08, DECISIONS 733, 739, 779).
func (c *defineCheck) problem(name string) func(source.Span, string, string) *diag.Builder {
	if report := defineProblem(name); report != nil || !c.c || !cDefineReserved(name, c.dataRun) {
		return report
	}
	return func(span source.Span, n, origin string) *diag.Builder { return diag.E8011.AtCReserved(span, n, origin) }
}

// defineProblem is the E8011 a define name earns, nil for a name a #define can hold: an identifier that is no keyword, no reserved name, no name the runtime headers use nor a standard-library name generated code writes (neither can be wrapped, CODEGEN.md §2.3, §7.9) and no macro of the standard library; the `_`-uppercase and `__` shapes stay allowed, a define names a legacy macro (CODEGEN.md §7.9, DECISIONS 389).
func defineProblem(name string) func(source.Span, string, string) *diag.Builder {
	switch {
	case !identPattern.MatchString(name):
		return func(span source.Span, n, origin string) *diag.Builder {
			return diag.E8011.AtDerived(span, n, origin, check.TargetCpp)
		}
	case cppStdMacros[name]:
		return func(span source.Span, n, origin string) *diag.Builder { return diag.E8011.AtMacro(span, n, origin) }
	case CppReserved(name) || cppRuntimeNames()[name] || cppStdNames()[name]:
		return func(span source.Span, n, origin string) *diag.Builder { return diag.E8011.AtReserved(span, n, origin) }
	}
	return nil
}

// targetAnnotations are the annotations that configure generated code; on a declaration no generator writes, each is E1118 (GRAMMAR.md §8.3, DECISIONS 443, 550; @c: CODEGEN.md §3.5 CN-10).
var targetAnnotations = []string{syntax.AnnGo, syntax.AnnTS, syntax.AnnCpp, syntax.AnnC}

// checkTargetAnnotations is E1118 for a @go, @ts, @cpp or @c annotation on a declaration no generator writes (GRAMMAR.md §8.3, DECISIONS 390, 443, 550 (D-UNGENANN)): a local declaration or anything inside one, an unexported fn or method, a @text fn, a check, a plain alias. A broken declaration is skipped.
func (s *stage) checkTargetAnnotations(u *unit) {
	for _, obj := range u.cp.Decls {
		if s.info.Broken[obj] {
			continue
		}
		if isLocalDecl(obj.Decl()) {
			reportLocalAnnotations(u, obj)
			continue
		}
		syntax.Inspect(obj.Decl(), func(n syntax.Node) bool {
			if kind, ok := ungeneratedPosition(obj, n); ok {
				reportAnnotations(u, obj, annotationsOf(n), kind)
			}
			return holdsMethods(n)
		})
	}
}

// reportLocalAnnotations is the `local` rule: every target annotation of the declaration and of what it holds (TYPES.md §3.7, DECISIONS 443).
func reportLocalAnnotations(u *unit, obj check.Object) {
	syntax.Inspect(obj.Decl(), func(n syntax.Node) bool {
		a, ok := n.(*syntax.Annotation)
		if ok {
			reportAnnotations(u, obj, []*syntax.Annotation{a}, diag.KindLocal)
		}
		return !ok
	})
}

// reportAnnotations reports each target annotation of list at kind.
func reportAnnotations(u *unit, obj check.Object, list []*syntax.Annotation, kind diag.Kind) {
	for _, a := range list {
		if a.Name != nil && slices.Contains(targetAnnotations, a.Name.Name) {
			u.report(diag.E1118.At(obj.File().Span(a), a.Name.Name, kind))
		}
	}
}

// holdsMethods reports a node the walk descends into: a declaration's body can hold methods and checks, an expression, a block or a type never does, so the walk never reaches a data literal or a fn body.
func holdsMethods(n syntax.Node) bool {
	switch n.(type) {
	case syntax.Expr, syntax.Type, *syntax.Block, *syntax.Annotation:
		return false
	}
	return true
}

// annotationsOf is the annotations written before a fn, check or type declaration.
func annotationsOf(n syntax.Node) []*syntax.Annotation {
	switch d := n.(type) {
	case *syntax.FnDecl:
		return d.Annotations
	case *syntax.CheckDecl:
		return d.Annotations
	case *syntax.TypeDecl:
		return d.Annotations
	}
	return nil
}

// ungeneratedPosition is the Kind of a declaration no generator writes (GRAMMAR.md §8.3, DECISIONS 550): a fn without export (a method inside the top-level declaration is a method), a @text fn, a check or warn, a type whose body is no match. The top-level declaration is obj's own.
func ungeneratedPosition(obj check.Object, n syntax.Node) (diag.Kind, bool) {
	switch d := n.(type) {
	case *syntax.FnDecl:
		return fnPosition(obj, d)
	case *syntax.CheckDecl:
		return diag.KindCheck, true
	case *syntax.TypeDecl:
		_, dependent := d.Type.(*syntax.MatchType)
		return diag.KindTypeAlias, !dependent
	}
	return 0, false
}

// fnPosition is the Kind of a fn no generator writes: an unexported function or method, or a top-level @text fn.
func fnPosition(obj check.Object, d *syntax.FnDecl) (diag.Kind, bool) {
	top := obj.Decl() == syntax.Node(d)
	switch {
	case !exported(d) && top:
		return diag.KindUnexportedFunction, true
	case !exported(d):
		return diag.KindUnexportedMethod, true
	case top && annotation(d.Annotations, syntax.AnnText) != nil:
		sig, ok := obj.Type().(*types.FuncType)
		return diag.KindTextFunction, ok && check.TextPlaced(d, sig)
	}
	return 0, false
}
