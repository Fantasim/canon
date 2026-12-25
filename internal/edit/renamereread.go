package edit

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/format"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// reread is what a Rename checks once written, where a union of the project holds the new key's text as a literal: the strings
// it wrote in .canon files for refs, which the state it leaves may read as that literal (DECISIONS 790).
type reread struct {
	word  string
	files map[string][]strung // by display path before the rename
	after []string            // the renamed item's path and those of the elements it moves
}

// strung is a string written for a ref: its rank among the file's strings spelling the key, and its place before the rename.
type strung struct {
	nth   int
	place string
}

// keyString is a string literal of a file, and the map item it is the key of, nil for none.
type keyString struct {
	e    syntax.Expr
	item *syntax.MapItem
}

// watch keeps ref, whose token r rewrites, for the check after the rename; one in a JSON source, where it is a string, refuses
// the rename at once when that string is a literal of its union (DECISIONS 790).
func (r *renaming) watch(ref Ref) error {
	if r.refs == nil {
		return nil
	}
	if r.x.a.snap.files[ref.Span.File] != nil {
		r.refs[r.x.a.snap.tokenOf(ref.Span)] = r.after
		return nil
	}
	word, err := wireKey(r.to)
	if err != nil || !r.x.a.readsLiteral(ref, word) {
		return err
	}
	return literalClash(r.x.a.snap.placeText(ref.Span), word)
}

// readsLiteral reports word a literal where ref, a value or a map's key, stands.
func (a *applier) readsLiteral(ref Ref, word string) bool {
	res, err := a.snap.openText(ref.Package + packageMark + ref.Path)
	if err != nil {
		return false
	}
	x, k := &opCtx{a: a, res: res}, len(res.Steps)
	if ref.Kind == RefKey && k > 0 {
		return x.frameAt(k-1).literalAt(keyTypeIn(res.Steps[k-1].Container), word)
	}
	return x.frameAt(k).literalAt(typeAtDepth(res, k), word)
}

// tokenOf is the token at sp as a token place.
func (s *Snapshot) tokenOf(sp source.Span) tokenPlace {
	return tokenPlace{file: s.display(sp.File), start: sp.Start, end: sp.End}
}

// placeText is where sp starts, as `file:line:col` (API.md E35).
func (s *Snapshot) placeText(sp source.Span) string {
	line, col := s.a.Files().Position(sp.File, sp.Start)
	return fmt.Sprintf(fmtPlace, s.display(sp.File), line, col)
}

// literalClash refuses a Rename for the ref at place, whose new key's string would be the literal word (E35; DECISIONS 790).
func literalClash(place, word string) error {
	return &NameError{Err: ErrNameClash, Detail: fmt.Sprintf(fmtWouldBe, place, canonQuote(word))}
}

// noteStrings leaves the operation's work what to read again of the strings r writes for the refs it watches.
func (r *renaming) noteStrings() {
	if len(r.refs) == 0 {
		return
	}
	out := &reread{word: r.to.CanonText(), files: map[string][]strung{}}
	files, after := map[string]bool{}, map[string]bool{}
	for at, path := range r.refs { //canon:unordered fills two sets
		files[at.file], after[path] = true, true
	}
	for path := range files { //canon:unordered fills a map by name
		if f := r.x.a.snap.tree(path); f != nil {
			out.files[path] = r.strungIn(f, out.word)
		}
	}
	out.after = slices.Sorted(maps.Keys(after))
	r.x.w.reread = out
}

// placedAs is rr with its strings at the places first gives them, the same plan's before its files were laid out canonically
// (API.md M9), and what the next plan is placed as; nil for none.
func (rr *reread) placedAs(first *reread) *reread {
	if rr == nil || first == nil {
		return cmp.Or(rr, first)
	}
	for path, was := range first.files { //canon:unordered fills each file's own strings
		if now := rr.files[path]; len(now) == len(was) {
			rr.files[path] = was
		}
	}
	return rr
}

// strungIn are the strings r writes in f for refs, counted among every string spelling word f holds once written.
func (r *renaming) strungIn(f *syntax.File, word string) []strung {
	texts := map[syntax.Node]string{}
	for _, c := range r.text[f.Src.Path] {
		texts[c.Node] = c.Text
	}
	for it, k := range r.items { //canon:unordered fills a map by node
		texts[itemKey(it)] = k.key
	}
	var out []strung
	nth := 0
	syntax.Inspect(f, func(n syntax.Node) bool {
		text, written := texts[n]
		switch {
		case n == nil || written && !strings.HasPrefix(strings.TrimPrefix(text, string(bracketOpen)), jsonQuote):
			return false
		case !written && !spells(n, word):
			return true
		}
		sp := f.Span(n)
		if seg, isSeg := n.(*syntax.AmendSegment); isSeg {
			_, tok := segToken(seg)
			sp = f.Span(tok)
		}
		if _, isRef := r.refs[r.x.a.snap.tokenOf(sp)]; isRef {
			out = append(out, strung{nth: nth, place: r.x.a.snap.placeText(sp)})
		}
		nth++
		return false
	})
	return out
}

// spells reports n a string literal that is word.
func spells(n syntax.Node, word string) bool {
	e, isExpr := n.(syntax.Expr)
	if !isExpr {
		return false
	}
	s, isConst := constString(e)
	return isConst && s == word
}

// stringsOf are f's string literals spelling word, in source order.
func stringsOf(f *syntax.File, word string) []keyString {
	var out []keyString
	keys := map[syntax.Node]*syntax.MapItem{}
	syntax.Inspect(f, func(n syntax.Node) bool {
		if it, isItem := n.(*syntax.MapItem); isItem {
			keys[syntax.Unparen(it.Key)] = it
		}
		if !spells(n, word) {
			return n != nil
		}
		e, _ := n.(syntax.Expr)
		out = append(out, keyString{e: e, item: keys[n]})
		return false
	})
	return out
}

// renameLeft finishes a Rename on the state w leaves: the strings it wrote for refs read again, then its files placed.
func (a *applier) renameLeft(w *work) error {
	if w.reread != nil {
		if err := a.rereadRefs(w.reread, w.moves); err != nil {
			return err
		}
	}
	if len(w.places) == 0 {
		return nil
	}
	return a.placeRenamed(w.places)
}

// rereadRefs writes bare each string a Rename wrote for a ref that the state it leaves reads as a literal; where no bare word
// names the ref, the Rename is refused (DECISIONS 790).
func (a *applier) rereadRefs(rr *reread, moves []fileMove) error {
	if err := a.settle(); err != nil {
		return err
	}
	listed, all, err := a.refTokens(rr.after)
	if err != nil {
		return err
	}
	r := newRenaming(&opCtx{a: a, w: newWork()}, "", nil, &value.Str{V: rr.word, T: types.StringType})
	stays := func(f *syntax.File, e syntax.Expr) bool {
		return a.snap.readAsRef(e) || listed[a.snap.tokenOf(f.Span(e))] || !all && !a.snap.readAsLiteral(e)
	}
	for _, path := range slices.Sorted(maps.Keys(rr.files)) {
		if err := r.unquoteIn(a.snap.tree(movedTo(moves, path)), rr.files[path], stays); err != nil {
			return err
		}
	}
	r.flush()
	return a.commit(r.x.w)
}

// unquoteIn is unquote for each string of f that written lists but those stays reports still read as the ref.
func (r *renaming) unquoteIn(f *syntax.File, written []strung, stays func(*syntax.File, syntax.Expr) bool) error {
	if f == nil {
		return errNoTree
	}
	found := stringsOf(f, r.to.CanonText())
	for _, s := range written {
		if s.nth >= len(found) {
			return errNoTree
		}
		if k := found[s.nth]; !stays(f, k.e) {
			if err := r.unquote(f, k, s.place); err != nil {
				return err
			}
		}
	}
	return nil
}

// refTokens are the tokens of the refs to the items at paths, and whether every one could be listed.
func (a *applier) refTokens(paths []string) (map[tokenPlace]bool, bool, error) {
	out, all := map[tokenPlace]bool{}, true
	for _, path := range paths {
		res, err := a.snap.openText(path)
		if err != nil {
			all = false
			continue
		}
		l, err := a.snap.refsOf(a.ctx, res.Resolved)
		switch {
		case err != nil && a.ctx.Err() != nil:
			return nil, false, err
		case err != nil:
			all = false
			continue
		}
		for _, ref := range l.refs {
			out[a.snap.tokenOf(ref.Span)] = true
		}
	}
	return out, all, nil
}

// readAsRef reports string e read as a key of a ref's collection.
func (s *Snapshot) readAsRef(e syntax.Expr) bool {
	_, isRef := baseOf(s.info.Types[e]).(*types.RefType)
	return isRef || s.info.Keys[e] != nil
}

// readAsLiteral reports string e typed as its union (TYPES.md 13.2).
func (s *Snapshot) readAsLiteral(e syntax.Expr) bool {
	_, isUnion := baseOf(s.info.Types[e]).(*types.LitUnionType)
	return isUnion
}

// movedTo is where moves took the file at path.
func movedTo(moves []fileMove, path string) string {
	for _, m := range moves {
		if m.from == path {
			path = m.to
		}
	}
	return path
}

// unquote writes string k of f, the new key of a ref placed at place before the rename, as its bare word.
func (r *renaming) unquote(f *syntax.File, k keyString, place string) error {
	word := r.to.CanonText()
	text, ok := r.x.a.snap.scopeOf(f, k.e).bareText(word, k.item != nil)
	if !ok {
		return literalClash(place, word)
	}
	path := f.Src.Path
	r.pkgs[path] = r.x.a.snap.packageOf(path)
	if k.item != nil {
		r.items[k.item] = keyedName{f: f, key: text}
		return nil
	}
	r.text[path] = append(r.text[path], format.Change{Kind: format.Replace, Node: k.e, Text: text})
	return nil
}
