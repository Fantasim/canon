package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/syntax"
)

// writtenEntries are the entry keys of table let d as its package's files write them (DECISIONS 619, 681): its table literal's entries, then each `entry <let>.<key>` declaration in file then source order, retired ones included, read without evaluating the table; false when its value is no table literal of entries (a load, a comprehension, any other expression), whose keys exist only once evaluated.
func writtenEntries(files []*syntax.File, d *syntax.LetDecl) ([]string, bool) {
	if !WrittenTable(d) {
		return nil, false
	}
	lit := d.Value.(*syntax.BraceLit)
	var keys []string
	for _, it := range lit.Items {
		keys = append(keys, it.(*syntax.EntryItem).Key.Name)
	}
	return append(keys, entryDeclKeys(files, d.Name.Name)...), true
}

// WrittenTable reports whether let d's value is a table literal of keyed entries, whose keys its package's files write: false for a load, a comprehension or any other expression, whose keys exist only once evaluated (E8012 `definesLoaded`'s reading, DECISIONS 619, 681).
func WrittenTable(d *syntax.LetDecl) bool {
	lit, ok := d.Value.(*syntax.BraceLit)
	if !ok || len(lit.Clauses) > 0 || d.Name == nil {
		return false
	}
	return !slices.ContainsFunc(lit.Items, func(it syntax.BraceItem) bool {
		e, isEntry := it.(*syntax.EntryItem)
		return !isEntry || e.Key == nil
	})
}

// entryDeclKeys are the keys of files' `entry table.<key>` declarations, in file then source order.
func entryDeclKeys(files []*syntax.File, table string) []string {
	var keys []string
	for _, f := range files {
		for _, decl := range f.Decls {
			e, ok := decl.(*syntax.EntryDecl)
			if !ok || e.Table == nil || e.Table.Name != table {
				continue
			}
			if k, isName := e.Key.(*syntax.Ident); isName {
				keys = append(keys, k.Name)
			}
		}
	}
	return keys
}

// stableTableType reports a type written `stable table T`, which only a top-level let's whole type may be (E6003): the declarations alone tell a table whose defines may be written (DECISIONS 681).
func stableTableType(t syntax.Type) bool {
	tt, ok := t.(*syntax.TableType)
	return ok && tt.Stable.Valid()
}

// addTableDefines records the defines of public stable table let d of pkg carrying @cpp(defines:): its entry keys as written, by the member rule (CODEGEN.md §7.9, DECISIONS 619, 681), the same whether or not the run loaded pkg; one whose entries a load gives writes none (its package's E8012 `definesLoaded`).
func (s *stage) addTableDefines(pkg string, files []*syntax.File, d *syntax.LetDecl) {
	prefix, present := definesOf(d.Annotations)
	if !present || local(d.Mods) || d.Name == nil || s.broken(d.Name) || !stableTableType(d.Type) {
		return
	}
	keys, written := writtenEntries(files, d)
	if !written {
		return
	}
	for _, k := range keys {
		s.addDefine(defineName(prefix, k), defineSource{pkg, pkg + qnameSep + d.Name.Name + qnameSep + k})
	}
}
