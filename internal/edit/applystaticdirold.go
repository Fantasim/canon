package edit

import (
	"bytes"
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/jsonsrc"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// typedNums is what a source path read as numbers in a JSON source: the bytes, and by span each
// number token's typed-canonical text (API.md M9; FORMATTER.md 14.1).
type typedNums struct {
	content []byte
	texts   map[source.Span]string
}

// oldValue is an old value an inverse carries back from a JSON source (API.md E23): its bytes,
// none when the file states no node for it, the file and span its findings lie in, and the
// root's refusal it keeps when it can be neither carried back nor left out (E19).
type oldValue struct {
	text    []byte
	display string
	at      source.Span
	cause   error
}

// old is the old value node n states in raw, the named entry's file; the whole file, with no
// bytes, for a node it does not state (nil).
func (t *dirTable) old(raw []byte, n *jsonsrc.Node) oldValue {
	if n == nil {
		return oldValue{display: t.display(), at: source.Span{End: source.Pos(math.MaxInt32)}, cause: t.cause}
	}
	return oldValue{text: raw[n.Span.Start:n.Span.End], display: t.display(), at: source.Span{Start: n.Span.Start, End: n.Span.End}, cause: t.cause}
}

// oldEntry is the named entry's object as an old value: its bytes without a `$retired` member, and
// whether that member retired it (WIRE.md 5.7, 6.5); no bytes when its file states no node for it,
// which only a value held in error can be (carryBack).
func (t *dirTable) oldEntry() (oldValue, bool, error) {
	raw, err := t.raw()
	if err != nil {
		return oldValue{}, false, err
	}
	n := t.node()
	old := t.old(raw, n)
	mark, err := retiredMember()
	switch {
	case err != nil:
		return oldValue{}, false, err
	case n == nil || n.Kind != jsonsrc.Object:
		return old, false, nil
	}
	i := objMember(n, mark.Key)
	if i < 0 {
		return old, false, nil
	}
	rest := detached(n)
	retired := rest.Members[i].Value.Text == mark.Value.Text
	rest.Members = slices.Delete(rest.Members, i, i+1)
	old.text = jsonsrc.Format(rest)
	return old, retired, nil
}

// carryBack records op carrying back old, printed as the valued path prints it (API.md E23), and
// returns the value it carried; none for a value an error finding inside it holds in error (E22;
// DECISIONS 273, 508), nor in a Draft (V13; 474), the root's refusal for any other it cannot carry (E19).
func (x *opCtx) carryBack(op Operation, old oldValue, ty types.Type, scope *types.Field) (value.Value, error) {
	if x.a.draft {
		return nil, nil
	}
	if old.text != nil {
		if v, ok := fitted(x, FromJSON(slices.Clone(old.text)), ty, scope); ok {
			lit, err := x.a.sourceLit(v, ty, x.reachFrame(0), scope, stated{})
			if err != nil {
				return nil, err
			}
			op.Value = lit
			x.inverse(op)
			return v, nil
		}
	}
	if x.a.snap.heldInError(x.res.root.pkg.Path, old.display, old.at.Start, old.at.End) {
		return nil, nil
	}
	return nil, old.cause
}

// holder is the node at the load's `at:` path in the named entry's file as edited so far: the
// entry's object for a load.dir, the table's for a single file (WIRE.md 6.3); nil when the file
// does not parse or has no node there.
func (t *dirTable) holder() *jsonsrc.Node {
	root := t.document()
	if root == nil {
		return nil
	}
	return descend(root, t.steps)
}

// document is the named entry's file as edited so far, parsed; nil when it does not parse.
func (t *dirTable) document() *jsonsrc.Node {
	root, err := t.x.a.jsonRoot(t.display())
	if err != nil {
		return nil
	}
	return root
}

// node is the named entry's node in its file as edited so far, nil when the file states none.
func (t *dirTable) node() *jsonsrc.Node {
	n := t.holder()
	if !t.member || n == nil {
		return n
	}
	return atChild(n, atStep{Kind: wire.AtName, Name: t.key})
}

// noteNumbers records the typed-canonical text of each number the entries' objects state in
// raw, each decoded by the declared type of the field it is, as a load reads them (M9), so the
// layout check judges the file as it judges one whose root has a value.
func (t *dirTable) noteNumbers(raw []byte) {
	texts := map[source.Span]string{}
	var objs []*jsonsrc.Node
	switch h := t.holder(); {
	case h == nil:
	case t.member:
		objs = itemNodes(h)
	default:
		objs = []*jsonsrc.Node{h}
	}
	for _, doc := range objs {
		typedTexts(t.x, texts, raw, typedNode{n: doc, ty: t.tt.Elem})
	}
	t.x.a.noteTexts(t.display(), raw, texts)
}

// noteTexts records texts, the typed-canonical text of number tokens by span, for the JSON source
// at display whose content is raw, which the layout check then reads (numbersRead).
func (a *applier) noteTexts(display string, raw []byte, texts map[source.Span]string) {
	if a.numbers == nil {
		a.numbers = map[string]typedNums{}
	}
	a.numbers[display] = typedNums{content: slices.Clone(raw), texts: texts}
}

// typedNode is a node of a JSON source read as a value of ty, in scope's wire rules.
type typedNode struct {
	n     *jsonsrc.Node
	ty    types.Type
	scope *types.Field
}

// typedTexts adds to texts the typed-canonical text of each number tn's node states in raw: read
// whole when it is a value of its type, else through the parts its type types, a record's plain
// fields, a list's elements or a table's or map's members (API.md M9; DECISIONS 508).
func typedTexts(x *opCtx, texts map[source.Span]string, raw []byte, tn typedNode) {
	tok := raw[tn.n.Span.Start:tn.n.Span.End]
	if v, ok := fitted(x, FromJSON(slices.Clone(tok)), tn.ty, tn.scope); ok {
		numberTexts(texts, v, tok, tn.n.Span.Start)
		return
	}
	for _, part := range typedParts(tn) {
		typedTexts(x, texts, raw, part)
	}
}

// typedParts are the parts of tn's node its type types: a record object's plain fields, an array's
// elements by a list's element type, an object's members by a table's element or a map's value.
func typedParts(tn typedNode) []typedNode {
	ty := present(tn.ty)
	var out []typedNode
	switch _, vt, isMap := mapTypes(ty); {
	case tn.n.Kind == jsonsrc.Object && isMap:
		for _, m := range tn.n.Members {
			out = append(out, typedNode{n: m.Value, ty: vt, scope: itemScope(tn.scope)})
		}
	case elemType(ty) != nil && (tn.n.Kind == jsonsrc.Array || tn.n.Kind == jsonsrc.Object):
		for _, c := range itemNodes(tn.n) {
			out = append(out, typedNode{n: c, ty: elemType(ty), scope: itemScope(tn.scope)})
		}
	case tn.n.Kind == jsonsrc.Object:
		for _, f := range fieldsOf(ty) {
			if i := objMember(tn.n, f.Wire); i >= 0 && f.Input == nil && !f.Inline && f.Pairs == nil && len(f.WirePath) == 1 {
				out = append(out, typedNode{n: tn.n.Members[i].Value, ty: f.Type, scope: f})
			}
		}
	}
	return out
}

// numberTexts adds to texts the typed-canonical text of each number token v and its parts state in
// raw, the bytes from offset at of their file (wire.NumberText).
func numberTexts(texts map[source.Span]string, v value.Value, raw []byte, at source.Pos) {
	stack := []value.Value{v}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = append(stack[:len(stack)-1], childValues(x)...)
		p := provOf(x)
		if p == nil || p.Kind != value.ProvJSON || int(p.Span.End) > len(raw) {
			continue
		}
		if text, ok := wire.NumberText(x, string(raw[p.Span.Start:p.Span.End])); ok {
			texts[source.Span{Start: at + p.Span.Start, End: at + p.Span.End}] = text
		}
	}
}

// numbersRead sets in root the typed-canonical number texts a source path read in the JSON
// source at display, when content is what it read (M9).
func (a *applier) numbersRead(display string, content []byte, root *jsonsrc.Node) {
	if nums, ok := a.numbers[display]; ok && bytes.Equal(nums.content, content) {
		setNumbers(root, nums.texts)
	}
}
