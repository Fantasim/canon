package edit

import (
	"sync"

	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// vagueWords are the places of the bare words the checker reported ambiguous, found once for all the lookups of a snapshot.
type vagueWords struct {
	once sync.Once
	at   map[source.Span]bool
}

// namesNeither reports the word at sp ambiguous in s: it names neither the entry nor the name in scope (TYPES.md 4.2).
func (s *Snapshot) namesNeither(sp source.Span) bool {
	s.vague.once.Do(s.findVague)
	return s.vague.at[sp]
}

// findVague finds the places of check.Info.Ambiguous's words, reading no file when there is none (DECISIONS 800).
func (s *Snapshot) findVague() {
	if len(s.info.Ambiguous) == 0 {
		return
	}
	s.vague.at = make(map[source.Span]bool, len(s.info.Ambiguous))
	for _, pkg := range s.pkgs {
		for _, f := range pkg.Files {
			syntax.Inspect(f, func(n syntax.Node) bool {
				if n != nil && s.info.Ambiguous[n] {
					s.vague.at[f.Span(n)] = true
				}
				return true
			})
		}
	}
}
