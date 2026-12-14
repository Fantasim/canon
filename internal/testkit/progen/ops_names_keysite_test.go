package progen_test

import (
	"slices"

	"github.com/fantasim/canonlang/internal/syntax"
)

// keyReads are the methods whose single argument is a key (TYPES.md §4.1).
func keyReads() []string { return []string{"get", "find", "hasKey"} }

// plainType tells a list, or a map whose key is no ref (a ref key is read as a symbolic key, TYPES.md §4.1).
func plainType(typ syntax.Type) bool {
	if m, ok := typ.(*syntax.MapType); ok {
		_, ref := m.Key.(*syntax.RefType)
		return !ref
	}
	_, list := typ.(*syntax.ListType)
	return list
}

// plainReceivers: names all declared with a plain list or map type (TYPES.md §4.1, §1).
func plainReceivers(tg target) map[string]bool {
	plain := map[string]bool{}
	seen := func(name *syntax.Ident, typ syntax.Type) {
		known, ok := plain[name.Name]
		plain[name.Name] = plainType(typ) && (known || !ok)
	}
	for _, p := range nodes[*syntax.Param](tg) {
		seen(p.Name, p.Type)
	}
	for _, l := range nodes[*syntax.LetStmt](tg) {
		seen(l.Name, l.Type)
	}
	for _, p := range peers(tg) {
		for _, d := range nodes[*syntax.LetDecl](p) {
			seen(d.Name, d.Type)
		}
	}
	return plain
}

// keyOperands: names in a key position of a receiver not known plain (TYPES.md §4.1, §1).
func keyOperands(tg target) map[*syntax.IdentExpr]bool {
	plain := plainReceivers(tg)
	skip := map[*syntax.IdentExpr]bool{}
	known := func(recv syntax.Expr) bool {
		id := bareIdent(recv)
		return id != nil && plain[id.Name]
	}
	for _, x := range nodes[*syntax.IndexExpr](tg) {
		if !known(x.X) {
			skip[bareIdent(x.Index)] = true
		}
	}
	for _, c := range nodes[*syntax.CallExpr](tg) {
		sel, ok := c.Fun.(*syntax.SelectorExpr)
		if ok && slices.Contains(keyReads(), sel.Name.Name) && len(c.Args) == 1 && !known(sel.X) {
			skip[bareIdent(c.Args[0].Value)] = true
		}
	}
	delete(skip, nil)
	return skip
}
