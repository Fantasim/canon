package edit

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/syntax"
)

// boundKinds are the objects the nodes around a word bind.
var boundKinds = map[check.ObjKind]bool{check.ObjParam: true, check.ObjLocal: true, check.ObjField: true, check.ObjMethod: true}

// UnboundNames are the names of s the checker declares in a scope that scopeNames gives no node around them, by kind of the node
// holding them the names it does give, and how many of each it met.
func UnboundNames(s *Snapshot) (missing []string, met map[string]int) {
	met = map[string]int{}
	for _, u := range s.a.Units() {
		for _, f := range u.Files {
			w := binderWalk{s: s, file: f, given: map[*syntax.Ident]string{}}
			syntax.Inspect(f, w.visit)
			missing = append(missing, w.tally(met)...)
		}
	}
	return missing, met
}

// tally counts in met the names w's file declares by the kind of the node giving them, and returns those none gives.
func (w *binderWalk) tally(met map[string]int) (missing []string) {
	for _, id := range w.declared {
		if kind, ok := w.given[id]; ok {
			met[kind]++
		} else {
			missing = append(missing, w.s.placeText(w.file.Span(id))+" "+id.Name)
		}
	}
	return missing
}

// binderWalk lists the names a file declares in a scope, and those scopeNames gives, by the kind of the node giving them.
type binderWalk struct {
	s        *Snapshot
	file     *syntax.File
	given    map[*syntax.Ident]string
	declared []*syntax.Ident
}

func (w *binderWalk) visit(n syntax.Node) bool {
	if n == nil {
		return true
	}
	for _, id := range scopeNames(n) {
		w.given[id] = n.Kind().String()
	}
	if id, ok := n.(*syntax.Ident); ok {
		if o := w.s.info.Defs[id]; o != nil && boundKinds[o.Kind()] {
			w.declared = append(w.declared, id)
		}
	}
	return true
}

// UnscopedWords are the bare words of s the checker reads as a value of their scope that wordsOf finds no name in scope for, and
// how many words it reads so.
func UnscopedWords(s *Snapshot) (missing []string, read int) {
	for _, u := range s.a.Units() {
		for _, w := range s.wordsOf(u, spelledWords(u)) {
			if !w.namesValue() || check.IsRefinementName(w.word) {
				continue
			}
			read++
			if !w.scoped {
				missing = append(missing, fmt.Sprintf("%s %s", s.placeText(w.file.Span(w.node)), w.word))
			}
		}
	}
	return missing, read
}

// EntryWords are the places of the bare words of s spelling word that it reads as an entry, or as what a branch names.
func EntryWords(s *Snapshot, word string) []string {
	var out []string
	for _, u := range s.a.Units() {
		for _, w := range s.wordsOf(u, []string{word}) {
			if w.namesKey() {
				out = append(out, s.placeText(w.file.Span(w.node)))
			}
		}
	}
	return out
}

// spelledWords are the bare words of u's files, some twice.
func spelledWords(u *project.Unit) []string {
	var out []string
	for _, f := range u.Files {
		syntax.Inspect(f, func(n syntax.Node) bool {
			switch x := n.(type) {
			case *syntax.IdentExpr:
				out = append(out, x.Name)
			case *syntax.FieldItem:
				out = append(out, x.Name.Name)
			}
			return true
		})
	}
	return out
}
