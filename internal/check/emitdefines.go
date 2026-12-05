package check

import (
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
)

// definesMode reports an emit cpp whose mode word is defines (CODEGEN.md §2.1, §2.2, DECISIONS 569).
func definesMode(e *syntax.EmitDecl, target string) bool {
	mode, known := emitModeWord(e, target)
	return known && target == TargetCpp && mode == ModeDefines
}

// emitDefinesOptions is E8009 `definesOption` at the first `namespace` and the first `values` of a defines emit, whose values are not judged; a repeat is `optionTwice` (CODEGEN.md §2.1, DECISIONS 569).
func (c *checker) emitDefinesOptions(env *env, e *syntax.EmitDecl, target string) {
	if !definesMode(e, target) {
		return
	}
	seen := map[string]bool{}
	for _, it := range e.Options.Items {
		fi, ok := it.(*syntax.FieldItem)
		if !ok || fi.Name == nil || !definesUnwritten(fi.Name.Name) {
			continue
		}
		c.recordValues(env, fi)
		if seen[fi.Name.Name] {
			continue
		}
		seen[fi.Name.Name] = true
		c.report(env, diag.E8009.AtDefinesOption(env.span(fi.Name), fi.Name.Name))
	}
}

// recordValues records the let names of a `values` option in the name index without judging them (DECISIONS 275, 569).
func (c *checker) recordValues(env *env, fi *syntax.FieldItem) {
	list, ok := fi.Value.(*syntax.ListLit)
	if !ok || fi.Name.Name != OptValues {
		return
	}
	for _, x := range list.Elems {
		if id, isName := x.(*syntax.IdentExpr); isName {
			if o := env.pkg.names[id.Name]; o != nil && o.kind == ObjLet {
				c.info.Uses[id] = o
			}
		}
	}
}

// emitDefinesEmpty is E8009 `definesEmpty`, once per package, at the target word of a defines emit when nothing would be written: no public enum with a member and `@cpp(defines:)`, no public const or let with it; it reports whether it fired (CODEGEN.md §2.1, §2.2, §7.9, DECISIONS 569, 619).
func (c *checker) emitDefinesEmpty(env *env, p *pkgState, e *syntax.EmitDecl, done bool) bool {
	if done || e.Target == nil || !definesMode(e, e.Target.Name) || packageDefines(p) {
		return done
	}
	c.report(env, diag.E8009.AtDefinesEmpty(env.span(e.Target)))
	return true
}

// packageDefines reports a public enum, const or let of p with `@cpp(defines:)`.
func packageDefines(p *pkgState) bool {
	for _, f := range p.files {
		for _, d := range f.Decls {
			if declDefines(d) {
				return true
			}
		}
	}
	return false
}

// declDefines reports d a public enum with a member, a const or a let, whose own annotations carry `@cpp(defines:)`: a let's is a coded table's defines, else ir's E8012 `definesTable` (CODEGEN.md §7.9, DECISIONS 619).
func declDefines(d syntax.Decl) bool {
	var anns []*syntax.Annotation
	var mods *syntax.Modifiers
	switch x := d.(type) {
	case *syntax.EnumDecl:
		if len(x.Members) == 0 {
			return false
		}
		anns, mods = x.Annotations, x.Mods
	case *syntax.ConstDecl:
		anns, mods = x.Annotations, x.Mods
	case *syntax.LetDecl:
		anns, mods = x.Annotations, x.Mods
	default:
		return false
	}
	if mods != nil && mods.Local.Valid() {
		return false
	}
	return named(annotation(anns, syntax.AnnCpp), syntax.ArgDefines) != nil
}

// definesUnwritten reports an option a defines-mode emit writes nothing for (CODEGEN.md §2.1, DECISIONS 569).
func definesUnwritten(option string) bool { return option == OptNamespace || option == OptValues }
