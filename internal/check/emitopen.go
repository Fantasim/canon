package check

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// emitOpen is `open: [E, …]` of a go, cpp or ts emit: in types mode only, a non-empty list of the package's public enums and public coded tables' lets, each listed once and no enum ordered (E8009, DECISIONS 339, 362, 619).
func (c *checker) emitOpen(env *env, e *syntax.EmitDecl, fi *syntax.FieldItem, target string) {
	if mode, known := emitModeWord(e, target); known && mode != ModeTypes {
		c.report(env, diag.E8009.AtOpenMode(env.span(fi.Name), target, mode))
	}
	list, ok := fi.Value.(*syntax.ListLit)
	if !ok {
		c.report(env, diag.E8009.AtKind(env.span(fi.Value), fi.Name.Name, target, diag.KindEnumNames))
		return
	}
	if len(list.Elems) == 0 { // omit open to keep every enum and coded id closed
		c.report(env, diag.E8009.AtOpenEmpty(env.span(list), target))
		return
	}
	seen := map[string]bool{}
	for _, x := range list.Elems {
		c.openName(env, x, target, seen)
	}
}

// openName is one name of open: a word naming a public enum of the package or the let of a public coded table, not listed before, no enum ordered; a table whose ids carry no code is `openTable`, and `open` names the word, never a record or an id's name (E8009 `open`, `openTable`, `openTwice`, `openOrdered`; DECISIONS 339, 362, 619).
func (c *checker) openName(env *env, x syntax.Expr, target string, seen map[string]bool) {
	id, isName := x.(*syntax.IdentExpr)
	if !isName {
		c.report(env, diag.E8009.AtKind(env.span(x), OptOpen, target, diag.KindEnumNames))
		return
	}
	o := env.pkg.names[id.Name]
	d, isEnum := publicEnum(o)
	table := publicTableLet(o)
	coded := types.CodeField(table) != nil
	if isEnum || coded {
		c.info.Uses[id] = o // recorded for the name index, as values' names are (DECISIONS 275)
	}
	switch {
	case table != nil && !coded: // types mode already holds its ids as strings
		c.report(env, diag.E8009.AtOpenTable(env.span(id), target, id.Name))
	case !isEnum && !coded:
		c.report(env, diag.E8009.AtOpen(env.span(id), target, id.Name))
	case seen[id.Name]:
		c.report(env, diag.E8009.AtOpenTwice(env.span(id), target, id.Name))
	case isEnum && d.Ordered.Valid(): // a string type would compare its members wrongly
		c.report(env, diag.E8009.AtOpenOrdered(env.span(id), target, id.Name))
	}
	seen[id.Name] = true
}

// publicEnum is o's declaration when o is a public enum of the package.
func publicEnum(o *object) (*syntax.EnumDecl, bool) {
	if o == nil || o.kind != ObjTypeName || o.local {
		return nil, false
	}
	d, ok := o.decl.(*syntax.EnumDecl)
	return d, ok
}

// publicTableLet is the table type of o when o is a public let of the package declaring one, else nil.
func publicTableLet(o *object) *types.TableType {
	if o == nil || o.kind != ObjLet || o.local || o.typ == nil {
		return nil
	}
	t, _ := o.typ.Base().(*types.TableType)
	return t
}

// emitModeWord is the mode an emit of target is in: its written mode, else the default baked; false for a mode check refuses (E8009 `mode`).
func emitModeWord(e *syntax.EmitDecl, target string) (string, bool) {
	opt := EmitOption(e, OptMode)
	if opt == nil {
		return ModeBaked, true
	}
	id, ok := opt.(*syntax.IdentExpr)
	if !ok || !slices.Contains(emitSpecs[target].modes, id.Name) {
		return "", false
	}
	return id.Name, true
}
