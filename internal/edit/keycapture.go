package edit

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/format"
	"github.com/fantasim/canonlang/internal/source"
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
	taken := ch.captured(words, after)
	i := slices.IndexFunc(taken, func(k keyTaken) bool { return !k.mended(taken) })
	if i < 0 {
		return nil
	}
	text, at := fmtWouldName, taken[i].was
	if a.replaying {
		text, at = fmtUndoWouldName, a.asFound(at)
	}
	key := ch.entry(at.word)
	entry, err := taken[i].is.entryNamed(a.ctx, key)
	if err != nil {
		return err
	}
	return &NameError{Err: ErrNameClash, Detail: fmt.Sprintf(text, at.in.placeText(at.file.Span(at.node)), entry), key: key}
}

// entry is the path of the entry of ch's table keyed by a word.
func (ch keyChange) entry(word string) string {
	return childPath(ch.root.qualified(), entrySeg(value.Key{S: word}))
}

// entryNamed is the path of the entry w names in a value of its snapshot: where w's type is computed (TYPES.md 11.4), the one its
// record's branch reads, which may be another table's; key when no value states w.
func (w bareWord) entryNamed(ctx context.Context, key string) (string, error) {
	if !w.symbolic() {
		return key, nil
	}
	entry, at := key, w.place()
	named := func(_ rootRef, v, _ value.Value, _ []Seg) bool {
		r, isRef := v.(*value.Ref)
		if !isRef || r.P == nil || w.in.tokenOf(r.P.Span) != at {
			return false
		}
		if p, ofLet := entryPath(r.T, r.Key); ofLet {
			entry = p.String()
		}
		return true
	}
	walk := w.in.newWalk(named, false)
	walk.onKey = named
	err := walk.run(ctx, w.in)
	return entry, err
}

// uncover has the edit's Undo judged when a word names a key ch takes away where a name of its scope has the word too, and
// notes the operation that takes it; a package the edit does not analyze is taken to have one where its text allows it
// (bareWord.scoped).
func (a *applier) uncover(ch keyChange) {
	read, unread := a.snap.spelling(ch.root, ch.gone)
	read = ch.kept(slices.DeleteFunc(read, func(w bareWord) bool { return !w.hidesName() }))
	a.beside = a.beside || len(unread)+len(read) > 0
	for _, word := range ch.gone {
		a.taken[ch.entry(word)] = a.step
	}
}

// asFound is w, a word an inverse meets, where the edit whose Undo is replayed found it, as a line the edit takes away moves the
// others: the one of its rank among those of its spelling in its declaration and entry, else, where the edit renames that one, in
// its file; w where the edit wrote or took out one of them.
func (a *applier) asFound(w bareWord) bareWord {
	if a.found == nil {
		return w
	}
	for _, near := range []bool{true, false} {
		now, then := w.in.alike(w, near), a.found.alike(w, near)
		if i := slices.IndexFunc(now, func(u bareWord) bool { return u.node == w.node }); i >= 0 && len(now) == len(then) {
			return then[i]
		}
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

// valueWords are the bare words spelling a key ch brings that name a value of their scope today, of any type: which one a place
// takes is the checker's to say (captured). A package importing the table's outside the edit's scope is analyzed if it may hold
// one (E17a); a word in error names none (E19).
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
	return ch.kept(slices.DeleteFunc(words, func(w bareWord) bool { return !w.namesValue() })), nil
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

// keyTaken is a word a new key takes: as it was, naming a value of its scope, and as it is.
type keyTaken struct{ was, is bareWord }

// captured are the words that after, the state with ch's keys, reads as one of them; one it reports in error is no silent
// change, and the re-check's (E19, E35).
func (ch keyChange) captured(words []bareWord, after *Snapshot) []keyTaken {
	at := map[tokenPlace]bareWord{}
	now, _ := after.spelling(ch.root, ch.added)
	for _, w := range now {
		at[w.place()] = w
	}
	var out []keyTaken
	for _, w := range words {
		if n, ok := at[w.place()]; ok && n.namesKey() && !n.inError() {
			out = append(out, keyTaken{was: w, is: n})
		}
	}
	return out
}

// mended reports k in error before the key (E19): in a translated text, whose errors are all at the interpolation (I18N.md T2),
// when that one loses an error for each word of taken it holds. A word that had none is a silent change, whatever else is mended.
func (k keyTaken) mended(taken []keyTaken) bool {
	if k.was.text == nil {
		return false
	}
	held := 0
	for _, o := range taken {
		if o.was.text == k.was.text {
			held++
		}
	}
	return k.was.textErrors()-k.is.textErrors() >= held
}

// textErrors are the errors at the interpolation of the translated text w lies in.
func (w bareWord) textErrors() int { return w.errs[w.file.Span(w.text)] }

// kept is words but those in what a Set writes over, takes out or deletes with its file.
func (ch keyChange) kept(words []bareWord) []bareWord {
	if ch.set == nil {
		return words
	}
	removed, written := map[string]bool{}, map[string][]source.Span{}
	for _, r := range ch.set.removes {
		removed[r.display] = true
	}
	return slices.DeleteFunc(words, func(w bareWord) bool {
		path := w.file.Src.Path
		if _, read := written[path]; !read {
			written[path] = ch.written(w.file)
		}
		return removed[path] || coversPlace(written[path], w.file.Span(w.node))
	})
}

// written are the places of f a Set writes over or takes out, by start, each ending where the last one it follows does.
func (ch keyChange) written(f *syntax.File) []source.Span {
	var out []source.Span
	for _, c := range ch.set.canon[f.Src.Path] {
		if c.Kind == format.Replace || c.Kind == format.Remove {
			out = append(out, f.Span(c.Node))
		}
	}
	slices.SortFunc(out, func(x, y source.Span) int { return cmp.Compare(x.Start, y.Start) })
	for i := 1; i < len(out); i++ {
		out[i].End = max(out[i].End, out[i-1].End)
	}
	return out
}

// coversPlace reports one of spans, as written gives them, holding at.
func coversPlace(spans []source.Span, at source.Span) bool {
	i, _ := slices.BinarySearchFunc(spans, at.Start+1, func(s source.Span, p source.Pos) int { return cmp.Compare(s.Start, p) })
	return i > 0 && at.End <= spans[i-1].End
}
