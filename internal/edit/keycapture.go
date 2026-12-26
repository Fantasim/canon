package edit

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/format"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// keyChange is what an operation does to the static keys of a let, the ones a bare word where a ref to it is expected names
// before any name in scope (TYPES.md 4.1): those it brings, those it takes away, and the work of a Set, whose text drops words,
// nil for an operation that keeps them all.
type keyChange struct {
	root        rootRef
	added, gone []string
	set         *work
}

// bareWord is a bare word in a value position of a file, as in analyzed it: a name, or a map literal's key.
type bareWord struct {
	in   *Snapshot
	pkg  string
	file *syntax.File
	node syntax.Node
	word string
}

// keysFree refuses op, planned as w, that brings a key which a bare word naming a value of its scope today would name instead
// (API.md E3, E11). One that takes away a key such a word names has its Undo, which brings it back, judged (undoReplayed).
func (a *applier) keysFree(op Operation, w *work) error {
	ch, err := a.keyChange(op, w)
	if err != nil {
		return err
	}
	if len(ch.gone) > 0 && !a.draft {
		a.uncover(ch)
	}
	if len(ch.added) == 0 {
		return nil
	}
	words, err := a.valueWords(ch)
	if err != nil || len(words) == 0 {
		return err
	}
	after, err := a.withKeys(ch, words)
	if err != nil {
		return err
	}
	at, taken := ch.captured(words, after)
	if !taken {
		return nil
	}
	text := fmtWouldName
	if a.replaying {
		text, at = fmtUndoWouldName, a.asFound(at)
	}
	entry := childPath(ch.root.qualified(), entrySeg(value.Key{S: at.word}))
	return &NameError{Err: ErrNameClash, Detail: fmt.Sprintf(text, at.in.placeText(at.file.Span(at.node)), entry)}
}

// uncover has the edit's Undo judged when a word names a key ch takes away where a name of its scope has the word too, and
// keeps those words; a package the edit does not analyze is taken to have one where its syntax allows it (mayName).
func (a *applier) uncover(ch keyChange) {
	read, unread := a.snap.spelling(ch.root, ch.gone)
	read = slices.DeleteFunc(read, func(w bareWord) bool { return !w.hidesName() || ch.drops(w) })
	a.beside = a.beside || len(unread)+len(read) > 0
	a.uncovered = append(a.uncovered, read...)
}

// asFound is w, a word an inverse meets, where the edit whose Undo is replayed found it: a line it takes away moves the others.
func (a *applier) asFound(w bareWord) bareWord {
	same := func(u bareWord) bool { return u.word == w.word && u.file.Src.Path == w.file.Src.Path }
	if i := slices.IndexFunc(a.uncovered, same); i >= 0 {
		return a.uncovered[i]
	}
	return w
}

// keyChange is what op, planned as w, does to the static keys of the table let it names: none under an edit layer, whose
// entries are no static key, for a table no literal states, and for any other operation or root, a map's keys being no entries.
func (a *applier) keyChange(op Operation, w *work) (keyChange, error) {
	p, err := Parse(op.Path)
	if err != nil {
		return keyChange{}, err
	}
	h, known := keyChanges[sourceShape{op.Kind, len(p.Segs)}]
	if !known || a.env.EditLayer != "" {
		return keyChange{}, nil
	}
	root, err := a.snap.lookup(p)
	if err != nil || root.enum != nil || root.obj.Kind() != check.ObjLet {
		return keyChange{}, err
	}
	if _, isTable := root.obj.Type().Base().(*types.TableType); !isTable {
		return keyChange{}, nil
	}
	stated, literal := a.snap.statedEntries(root)
	if !literal {
		return keyChange{}, nil
	}
	ch := keyChange{root: root}
	err = h(a, &ch, keyStep{op: op, path: p, w: w, stated: stated})
	return ch, err
}

// keyStep is an operation a keyChange is read from: its path, its work, and the entries its table's literal and entry
// declarations state.
type keyStep struct {
	op     Operation
	path   Path
	w      *work
	stated []item
}

// broughtKey is the key of an AddEntry or a Rename, brought to the table.
func (a *applier) broughtKey(ch *keyChange, s keyStep) error {
	k, err := a.typer(ch.root.pkg.Path).Key(a.ctx, s.op.Key, types.StringType)
	if err == nil && isWord(k.CanonText()) {
		ch.added = []string{k.CanonText()}
	}
	return err
}

// takenKey is the key of a Remove, taken from the table.
func (a *applier) takenKey(ch *keyChange, s keyStep) error {
	if key, ok := entrySegKey(s.path.Segs[0]); ok && isWord(key) {
		ch.gone = []string{key}
	}
	return nil
}

// setKeys are the keys a Set of a whole table brings and takes away, by the entries its sources state before it.
func (a *applier) setKeys(ch *keyChange, s keyStep) error {
	ch.set = s.w
	had, has := make([]string, 0, len(s.stated)), []string{}
	for _, it := range s.stated {
		had = append(had, statedKey(it.node))
	}
	if t, isTable := s.w.set.(*value.Table); isTable {
		for _, e := range t.Entries {
			has = append(has, e.Ident.Key.Text())
		}
	}
	ch.added, ch.gone = lacking(has, had), lacking(had, has)
	return nil
}

// lacking are the words of keys that others lacks: a bare word spells no other key.
func lacking(keys, others []string) []string {
	held := map[string]bool{}
	for _, k := range others {
		held[k] = true
	}
	var out []string
	for _, k := range keys {
		if isWord(k) && !held[k] {
			out = append(out, k)
		}
	}
	return out
}

// valueWords are the bare words spelling a key ch brings that name a value of their scope today which the key could replace, a
// word in error naming none (E19). A package importing the table's outside the edit's scope is analyzed if it may hold one (E17a).
func (a *applier) valueWords(ch keyChange) ([]bareWord, error) {
	words, unread := a.snap.spelling(ch.root, ch.added)
	if len(unread) > 0 {
		s, err := a.analyzed(a.overlay(), unread)
		if err != nil {
			return nil, err
		}
		more, _ := s.spelling(ch.root, ch.added)
		words = append(words, slices.DeleteFunc(more, func(w bareWord) bool { return !slices.Contains(unread, w.pkg) })...)
	}
	return slices.DeleteFunc(words, func(w bareWord) bool { return !w.namesValue() || !ch.takes(w) || ch.drops(w) }), nil
}

// analyzed is the project over the files over, analyzed for pkgs.
func (a *applier) analyzed(over *overlayFS, pkgs []string) (*Snapshot, error) {
	an, err := a.env.Project.Over(over).AnalyzeOnly(a.ctx, pkgs)
	if err != nil {
		return nil, asIO(err)
	}
	return NewSnapshot(an), nil
}

// withKeys is the current state with each key ch brings stated by an empty entry at the end of the let's file, where it moves
// no word, analyzed for the packages of words.
func (a *applier) withKeys(ch keyChange, words []bareWord) (*Snapshot, error) {
	f := ch.root.obj.File()
	abs, ok := a.env.Project.Abs(f.Src.Path)
	if !ok {
		return nil, &PathError{Seg: rootSeg, Err: ErrBadPath}
	}
	var text bytes.Buffer
	text.Write(f.Src.Content)
	for _, key := range ch.added {
		text.WriteString(newline + entryWord + space + ch.root.obj.Name() + dotSeg + key + space + emptyBrace + newline)
	}
	over := a.overlay()
	over.files[abs] = text.Bytes()
	pkgs := make([]string, 0, len(words))
	for _, w := range words {
		pkgs = append(pkgs, w.pkg)
	}
	slices.Sort(pkgs)
	return a.analyzed(over, slices.Compact(pkgs))
}

// captured is the first of words that after, the state with ch's keys, reads as one of them; one it reports in error is no
// silent change, and the re-check's (E19, E35).
func (ch keyChange) captured(words []bareWord, after *Snapshot) (bareWord, bool) {
	at := map[tokenPlace]bareWord{}
	now, _ := after.spelling(ch.root, ch.added)
	for _, w := range now {
		at[w.place()] = w
	}
	for _, w := range words {
		if n, ok := at[w.place()]; ok && n.namesKey() && !n.inError() {
			return w, true
		}
	}
	return bareWord{}, false
}

// takes reports the value w names of a type a ref to the table may be written with, so that the key could stand in w's place:
// such a ref, a union over one, an entry, or a type a value computes (TYPES.md 6.2, 13.2).
func (ch keyChange) takes(w bareWord) bool {
	t := present(w.in.info.ObjectOf(w.node).Type())
	if u, isUnion := t.Base().(*types.LitUnionType); isUnion {
		t = u.Of
	}
	if ref, isRef := t.Base().(*types.RefType); isRef {
		c := ref.Target
		return c.Pkg == ch.root.pkg.Path && c.Name == ch.root.obj.Name() && len(c.FieldPath) == 0
	}
	root, err := w.in.lookup(Path{Package: ch.root.pkg.Path, Root: ch.root.obj.Name()})
	if err != nil || dependent(t) {
		return true
	}
	table, isTable := root.obj.Type().Base().(*types.TableType)
	return !isTable || types.Assignable(t, table.Elem)
}

// drops reports w in what a Set writes over, takes out or deletes with its file.
func (ch keyChange) drops(w bareWord) bool {
	if ch.set == nil {
		return false
	}
	at := w.file.Span(w.node)
	return slices.ContainsFunc(ch.set.removes, func(r removal) bool { return r.display == w.file.Src.Path }) ||
		slices.ContainsFunc(ch.set.canon[w.file.Src.Path], func(c format.Change) bool {
			if c.Kind != format.Replace && c.Kind != format.Remove {
				return false
			}
			sp := w.file.Span(c.Node)
			return sp.Start <= at.Start && at.End <= sp.End
		})
}

// spelling are the bare words spelling one of keys in the package of root and in those importing it, in the files' order, and
// the packages s did not analyze that hold one a name may have.
func (s *Snapshot) spelling(root rootRef, keys []string) (read []bareWord, unread []string) {
	for _, u := range importing(s.a.Units(), root.pkg.Path) {
		held := len(read)
		for _, f := range u.Files {
			if len(keys) > 1 || bytes.Contains(f.Src.Content, []byte(keys[0])) {
				read = appendWords(read, bareWord{in: s, pkg: u.Name, file: f}, keys)
			}
		}
		if s.a.Bag(u.Name) != nil {
			continue
		}
		if mayName(u, read[held:]) {
			unread = append(unread, u.Name)
		}
		read = read[:held]
	}
	return read, unread
}

// appendWords is out with the bare words of at's file spelling one of keys, in source order.
func appendWords(out []bareWord, at bareWord, keys []string) []bareWord {
	want := make(map[string]bool, len(keys))
	for _, k := range keys {
		want[k] = true
	}
	syntax.Inspect(at.file, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.IdentExpr:
			at.node, at.word = x, x.Name
		case *syntax.FieldItem:
			at.node, at.word = x.Name, x.Name.Name
		default:
			return n != nil
		}
		if want[at.word] {
			out = append(out, at)
		}
		return true
	})
	return out
}

// mayName reports one of words, of package u, that may name a value, by the syntax alone: a constant or a let of u, an imported
// name, one the declaration around the word binds, or any in a view, its target's fields being names (TYPES.md 3.3).
func mayName(u *project.Unit, words []bareWord) bool {
	stated := map[string]bool{}
	for _, f := range u.Files {
		for _, d := range f.Decls {
			stated[stateName(d)] = true
		}
	}
	return slices.ContainsFunc(words, func(w bareWord) bool {
		return stated[w.word] || (writeScope{file: w.file}).imports(w.word) || w.bound()
	})
}

// bound reports a declaration around w that binds its word, or is a view.
func (w bareWord) bound() bool {
	return slices.ContainsFunc(w.file.Decls, func(d syntax.Decl) bool {
		_, isView := d.(*syntax.ViewDecl)
		return contains(w.file.Span(d), w.file.Span(w.node)) && (isView || binds(d, w.word))
	})
}

// stateName is the name of the value d declares, "" for no value.
func stateName(d syntax.Decl) string {
	switch x := d.(type) {
	case *syntax.ConstDecl:
		return x.Name.Name
	case *syntax.LetDecl:
		return x.Name.Name
	}
	return ""
}

// binds reports a name word in d that is no literal's field or key nor a selector's: one it may declare.
func binds(d syntax.Decl, word string) bool {
	found, apart := false, map[*syntax.Ident]bool{}
	syntax.Inspect(d, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.FieldItem:
			apart[x.Name] = true
		case *syntax.SelectorExpr:
			apart[x.Name] = true
		case *syntax.Ident:
			found = found || x.Name == word && !apart[x]
		}
		return !found
	})
	return found
}

// place is where w stands.
func (w bareWord) place() tokenPlace { return w.in.tokenOf(w.file.Span(w.node)) }

// namesValue reports w read as a value of its scope, not as a record literal's field, nor in error. A local, a parameter or a
// field counts too: a key of its word is E2101 only where its type fits, and never beside a map literal's key (TYPES.md 4.2).
func (w bareWord) namesValue() bool {
	o := w.in.info.ObjectOf(w.node)
	if o == nil || !scopeKinds[o.Kind()] || w.inError() {
		return false
	}
	id, isKey := w.node.(*syntax.Ident)
	if !isKey || o.Kind() != check.ObjField {
		return true
	}
	item, _ := w.in.mapItemOf(w.file, id)
	return item != nil
}

// hidesName reports w read as an entry where a name of its scope has the word too: what w names once the entry is gone.
func (w bareWord) hidesName() bool {
	return w.namesKey() && w.in.scopeOf(w.file, w.node).names(w.word) && !w.inError()
}

// inError reports an error of its package's analysis on w.
func (w bareWord) inError() bool {
	at := w.file.Span(w.node)
	return slices.ContainsFunc(w.in.a.Bag(w.pkg).Findings(), func(f diag.Finding) bool { return f.Severity == diag.Error && f.Span == at })
}

// namesKey reports w read as a table's entry, or against a dependent type as what its branch names (TYPES.md 11.4).
func (w bareWord) namesKey() bool {
	if x, isName := w.node.(*syntax.IdentExpr); isName && w.in.info.Symbols[x] {
		return true
	}
	o := w.in.info.ObjectOf(w.node)
	return o != nil && o.Kind() == check.ObjEntry
}
