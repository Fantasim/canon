package edit

import (
	"bytes"
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// bareWord is a bare word in a value position of a file, as in analyzed it: a name, or a map literal's key.
type bareWord struct {
	in     *Snapshot
	pkg    string
	file   *syntax.File
	node   syntax.Node
	word   string
	item   *syntax.BraceLit     // the literal a `word:` is an item of, nil for a name
	text   *syntax.Interp       // the interpolation of a translated text it lies in, where its errors are (I18N.md T2), else nil
	scoped bool                 // by the text alone, a name in scope there may have the word (wordWalk, wordsOf)
	errs   map[source.Span]bool // the places of its package's errors, none when it is not analyzed
}

// spelling are the bare words spelling one of keys in the package of root and in those importing it, in the files' order, and
// the packages s did not analyze that hold one a name in scope may have: whether s analyzed one never decides more.
func (s *Snapshot) spelling(root rootRef, keys []string) (read []bareWord, unread []string) {
	for _, u := range importing(s.a.Units(), root.pkg.Path) {
		words := s.wordsOf(u, keys)
		switch {
		case s.a.Bag(u.Name) != nil:
			read = append(read, words...)
		case slices.ContainsFunc(words, func(w bareWord) bool { return w.scoped }):
			unread = append(unread, u.Name)
		}
	}
	return read, unread
}

// wordsOf are the bare words of u's files spelling one of keys. A name in scope may have a word when a node around it binds it
// (wordWalk), a declaration of u does, or an import of the file (TYPES.md 3.3, steps 2 to 5); a built-in name is no value.
func (s *Snapshot) wordsOf(u *project.Unit, keys []string) []bareWord {
	w := wordWalk{want: make(map[string]bool, len(keys)), open: map[string]int{}}
	for _, k := range keys {
		w.want[k] = true
	}
	for _, f := range u.Files {
		if len(keys) != 1 || bytes.Contains(f.Src.Content, []byte(keys[0])) {
			w.at = bareWord{in: s, pkg: u.Name, file: f}
			syntax.Inspect(f, w.visit)
		}
	}
	if len(w.out) == 0 {
		return nil
	}
	stated, errs := statedNames(u), s.errorPlaces(u.Name)
	for i := range w.out {
		x := &w.out[i]
		x.scoped, x.errs = x.scoped || stated[x.word] || (writeScope{file: x.file}).imports(x.word), errs
	}
	return w.out
}

// statedNames are the names u's top-level declarations bind.
func statedNames(u *project.Unit) map[string]bool {
	out := map[string]bool{}
	for _, f := range u.Files {
		for _, d := range f.Decls {
			if name, _ := declName(d); name != nil {
				out[name.Name] = true
			}
		}
	}
	return out
}

// errorPlaces are the places of package pkg's errors, none when s did not analyze it.
func (s *Snapshot) errorPlaces(pkg string) map[source.Span]bool {
	out := map[source.Span]bool{}
	for _, f := range s.reported(pkg) {
		out[f.Span] = out[f.Span] || f.Severity == diag.Error
	}
	return out
}

// reported are package pkg's findings, whatever limit cuts what a call reports, none when s did not analyze it.
func (s *Snapshot) reported(pkg string) []diag.Finding { return s.a.Whole(pkg) }

// wordWalk reads the bare words of a file spelling a wanted one, meeting each node once: open counts the scopes around the
// walk that bind each, fielded those whose words may name a field written elsewhere (namesFields).
type wordWalk struct {
	at      bareWord
	want    map[string]bool
	open    map[string]int
	fielded int
	text    *syntax.Interp
	around  []syntax.Node
	out     []bareWord
}

func (w *wordWalk) visit(n syntax.Node) bool {
	if n == nil {
		last := len(w.around) - 1
		w.scope(w.around[last], -1)
		if w.around[last] == syntax.Node(w.text) {
			w.text = nil
		}
		w.around = w.around[:last]
		return true
	}
	switch x := n.(type) {
	case *syntax.IdentExpr:
		w.meet(x, x.Name, nil)
	case *syntax.FieldItem:
		item, _ := w.around[len(w.around)-1].(*syntax.BraceLit)
		w.meet(x.Name, x.Name.Name, item)
	case *syntax.Interp:
		if w.text == nil && w.at.file.FileKind == syntax.FileTranslation {
			w.text = x
		}
	}
	w.around = append(w.around, n)
	w.scope(n, 1)
	return true
}

// meet keeps the bare word at n when it is wanted.
func (w *wordWalk) meet(n syntax.Node, word string, item *syntax.BraceLit) {
	if w.want[word] {
		x := w.at
		x.node, x.word, x.item, x.text, x.scoped = n, word, item, w.text, w.fielded > 0 || w.open[word] > 0
		w.out = append(w.out, x)
	}
}

// scope opens the scope n makes, by 1, or closes it, by -1.
func (w *wordWalk) scope(n syntax.Node, by int) {
	if namesFields(n) {
		w.fielded += by
	}
	for _, id := range scopeNames(n) {
		if w.want[id.Name] {
			w.open[id.Name] += by
		}
	}
}

// place is where w stands.
func (w bareWord) place() tokenPlace { return w.in.tokenOf(w.file.Span(w.node)) }

// namesValue reports w read as a value of its scope, not as a record literal's field, nor in error. A local, a parameter or a
// field counts too: a key of its word is E2101 only where its type fits, and never beside a map literal's key (TYPES.md 4.2).
func (w bareWord) namesValue() bool {
	o := w.in.info.ObjectOf(w.node)
	if o == nil || !scopeKinds[o.Kind()] {
		return false
	}
	if o.Kind() == check.ObjField && w.item != nil {
		if _, _, isMap := mapTypes(w.in.info.Types[w.item]); !isMap {
			return false
		}
	}
	return !w.inError()
}

// namesKey reports w read as a table's entry, or against a dependent type as what its branch names (TYPES.md 11.4).
func (w bareWord) namesKey() bool {
	if x, isName := w.node.(*syntax.IdentExpr); isName && w.in.info.Symbols[x] {
		return true
	}
	o := w.in.info.ObjectOf(w.node)
	return o != nil && o.Kind() == check.ObjEntry
}

// hidesName reports w read as an entry where a name in scope has the word too: what w names once the entry is gone.
func (w bareWord) hidesName() bool { return w.namesKey() && w.scoped && !w.inError() }

// inError reports an error of its package's analysis on w, or on the interpolation of a translated text it lies in.
func (w bareWord) inError() bool {
	if w.text != nil {
		return w.errs[w.file.Span(w.text)]
	}
	return w.errs[w.file.Span(w.node)]
}
