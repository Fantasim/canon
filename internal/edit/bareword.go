package edit

import (
	"bytes"
	"slices"
	"strings"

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
	item   *syntax.BraceLit    // the literal a `word:` is an item of, nil for a name
	text   *syntax.Interp      // the interpolation of a translated text it lies in, where its errors are (I18N.md T2), else nil
	scoped bool                // by the text alone, a name in scope there may have the word (wordWalk, wordsOf)
	errs   map[source.Span]int // its package's errors at each place, none when it is not analyzed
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

// errorPlaces are package pkg's errors at each place, whatever limit cuts what a call reports, none when s did not analyze it.
func (s *Snapshot) errorPlaces(pkg string) map[source.Span]int {
	out := map[source.Span]int{}
	for _, f := range s.a.Whole(pkg) {
		if f.Severity == diag.Error {
			out[f.Span]++
		}
	}
	return out
}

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

// namesKey reports w read as a table's entry, or as what its branch names.
func (w bareWord) namesKey() bool {
	o := w.in.info.ObjectOf(w.node)
	return w.symbolic() || o != nil && o.Kind() == check.ObjEntry
}

// symbolic reports w against a dependent type, a value or a map literal's key, read as what its record's branch names (TYPES.md
// 11.4): no name in scope, and for a key none of a collection whose keys are dynamic.
func (w bareWord) symbolic() bool {
	switch x := w.node.(type) {
	case *syntax.IdentExpr:
		return w.in.info.Symbols[x]
	case *syntax.Ident:
		if w.item != nil && w.in.info.NameUses[x] == nil && w.in.info.NameKeys[x] == nil {
			_, _, isMap := mapTypes(w.in.info.Types[w.item])
			return isMap
		}
	}
	return false
}

// hidesName reports w read as an entry where a name in scope has the word too: what w names once the entry is gone.
func (w bareWord) hidesName() bool { return w.namesKey() && w.scoped && !w.inError() }

// inError reports an error of its package's analysis on w; in a translated text, whose interpolation has the errors of all its
// words (I18N.md T2), that w is ambiguous alone: another is keyTaken.mended's to judge.
func (w bareWord) inError() bool {
	if w.text != nil {
		return w.in.info.Ambiguous[w.node]
	}
	return w.errs[w.file.Span(w.node)] > 0
}

// holder names the declaration and the entry of its file w lies in, "" for those without a name.
func (w bareWord) holder() string {
	var names []string
	for _, n := range chainTo(w.file, w.file, w.file.Span(w.node)) {
		if d, isDecl := n.(syntax.Decl); isDecl {
			if id, _ := declName(d); id != nil {
				names = append(names, id.Name)
			}
		}
		if key := statedKey(n); key != "" {
			names = append(names, key)
		}
	}
	return strings.Join(names, dotSeg)
}

// alike are s's words of w's spelling in its file, near in the declaration and entry w lies in alone, in order, whether or not s
// analyzed them.
func (s *Snapshot) alike(w bareWord, near bool) []bareWord {
	units := s.a.Units()
	i := project.UnitIndex(units, w.pkg)
	if i < 0 {
		return nil
	}
	holder := w.holder()
	return slices.DeleteFunc(s.wordsOf(units[i], []string{w.word}), func(u bareWord) bool {
		return u.file.Src.Path != w.file.Src.Path || near && u.holder() != holder
	})
}
