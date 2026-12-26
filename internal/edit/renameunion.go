package edit

import (
	"strings"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// besideRef reports k, a renamed item's new key, the text or the wire text of a literal some union has beside refs.
func (s *Snapshot) besideRef(k value.Value) bool {
	texts := s.besideRefs()
	word, err := wireKey(k)
	return texts[k.CanonText()] || err == nil && texts[word]
}

// renameBack is the inverse of a Rename, a Rename back, which cascades as this one does (API.md E23).
func (x *opCtx) renameBack(parent, old value.Value, renamed string) {
	x.a.beside = x.a.beside || x.a.snap.besideRef(old)
	back := keyLit(old)
	if m, isMap := parent.(*value.Map); isMap {
		kt, _, _ := mapTypes(m.T)
		back = x.a.keyBack(old, kt)
	}
	x.inverse(Operation{Kind: OpRename, Path: renamed, Key: back})
}

// besideLiteral reports the renamed map entry's new key a ref or a member whose string, word, is a literal of the key's union.
func (r *renaming) besideLiteral(word string) bool {
	switch r.to.(type) {
	case *value.Ref, *value.Member:
		return depFrame{}.literalAt(r.kt, word)
	}
	return false
}

// unionKey is the new key of a map keyed by a union as written over n, before a map's `:` with key: the literal a string, a
// member or a ref beside a literal of its text a word; false for any other key, written as in every map. A ref no bare word
// names refuses the rename (DECISIONS 790).
func (r *renaming) unionKey(f *syntax.File, n syntax.Node, key bool) (string, bool, error) {
	if _, isUnion := baseOf(r.kt).(*types.LitUnionType); !isUnion {
		return "", false, nil
	}
	word := r.to.CanonText()
	switch r.to.(type) {
	case *value.Str:
		return quoted(r.to), true, nil
	case *value.Member:
		text, ok := wordText(word, key)
		return text, ok, nil
	}
	if !r.besideLiteral(word) {
		return "", false, nil
	}
	text, ok := r.x.a.snap.scopeOf(f, n).bareText(word, key)
	if !ok {
		return "", false, literalClash(r.x.a.snap.placeText(f.Span(n)), word)
	}
	return text, true, nil
}

// unionItem writes unionKey over the key of map item it, the whole item when the key takes another form.
func (r *renaming) unionItem(f *syntax.File, it syntax.Node) (bool, error) {
	var key syntax.Node
	inside := false
	switch x := it.(type) {
	case *syntax.FieldItem:
		key = x.Name
	case *syntax.MapItem:
		inner := syntax.Unparen(x.Key)
		_, isString := constString(inner)
		key, inside = inner, inner != x.Key || !isString // `(word)` keeps its parentheses, `Q.m` its place
	default:
		return false, nil
	}
	text, beside, err := r.unionKey(f, key, !inside)
	if err != nil || !beside {
		return false, err
	}
	_, named := it.(*syntax.FieldItem)
	if isText := strings.HasPrefix(text, jsonQuote); inside || named != isText {
		return true, r.replace(f, key, text, false)
	}
	return true, r.replaceItem(f, it, text)
}

// unionSeg writes unionKey over segment i of an amend path, `.k` as `["…"]` for a string.
func (r *renaming) unionSeg(f *syntax.File, seg *syntax.AmendSegment, i int) (bool, error) {
	if seg.Name == nil && seg.Key == nil {
		return false, nil
	}
	n := syntax.Node(seg.Name)
	if seg.Name == nil {
		n = syntax.Unparen(seg.Key)
	}
	text, beside, err := r.unionKey(f, n, false)
	if err != nil || !beside {
		return false, err
	}
	if word := r.to.CanonText(); seg.Name != nil {
		if !strings.HasPrefix(text, jsonQuote) && (i > 0 || lineWord(word)) {
			return true, r.replace(f, seg.Name, word, true)
		}
		return true, r.replace(f, seg, string(bracketOpen)+text+bracketClose, false)
	}
	return true, r.replace(f, n, text, false)
}
