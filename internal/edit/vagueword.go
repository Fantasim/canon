package edit

import (
	"sync"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// vagueWords are the places of the bare words a snapshot reports ambiguous, read once for all its lookups.
type vagueWords struct {
	once sync.Once
	at   map[source.Span]bool
}

// namesNeither reports the word at sp ambiguous in s: it names neither the entry nor the name in scope (TYPES.md 4.2).
func (s *Snapshot) namesNeither(sp source.Span) bool {
	s.vague.once.Do(func() {
		s.vague.at = map[source.Span]bool{}
		for _, pkg := range s.pkgs {
			s.vagueIn(pkg)
		}
	})
	return s.vague.at[sp]
}

// vagueIn adds pkg's ambiguous words: those of its E2101, and in a translated text those of an interpolation it is E1703 at.
func (s *Snapshot) vagueIn(pkg *check.Package) {
	texts := map[source.Span]bool{}
	for _, f := range s.reported(pkg.Path) {
		switch f.Code {
		case diag.E2101.Def().Code:
			s.vague.at[f.Span] = true
		case diag.E1703.Def().Code:
			texts[f.Span] = true
		}
	}
	if len(texts) == 0 {
		return
	}
	for _, f := range pkg.Files {
		for _, e := range f.Entries {
			syntax.Inspect(e, func(n syntax.Node) bool {
				in, isText := n.(*syntax.Interp)
				if isText && texts[f.Span(in)] {
					s.vagueText(f, in)
				}
				return !isText
			})
		}
	}
}

// vagueText adds the words of in, reported at whole with the word at fault in its message alone (I18N.md T2), that read as an
// entry where a name in scope has the word too: left as written, one that was not ambiguous is an error still.
func (s *Snapshot) vagueText(f *syntax.File, in *syntax.Interp) {
	syntax.Inspect(in, func(n syntax.Node) bool {
		x, isName := n.(*syntax.IdentExpr)
		if isName && (bareWord{in: s, node: x}).namesKey() {
			ws := s.scopeOf(f, x)
			s.vague.at[f.Span(x)] = ws.encloses(x.Name) || ws.brought(x.Name)
		}
		return true
	})
}
