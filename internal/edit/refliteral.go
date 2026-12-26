package edit

import (
	"errors"
	"slices"
	"sync"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// refTexts are the literals of a project's unions over a ref: the only keys DECISIONS 790 concerns. members reports a union
// over an enum with a literal that is a member's string, which a JSON source writes alike.
type refTexts struct {
	once    sync.Once
	texts   map[string]bool
	members bool
}

// besideRefs are the texts of s's literals that stand in a union with a ref, or with a type a value computes.
func (s *Snapshot) besideRefs() map[string]bool {
	s.beside.once.Do(func() {
		s.beside.texts = map[string]bool{}
		for _, t := range s.info.TypeExprs { //canon:unordered fills a set
			u, isUnion := baseOf(t).(*types.LitUnionType)
			s.beside.members = s.beside.members || isUnion && namesMember(u)
			if !isUnion || !refBranch(u.Of) {
				continue
			}
			for _, text := range u.Literals {
				s.beside.texts[text] = true
			}
		}
	})
	return s.beside.texts
}

// namesMember reports a literal of u that is the string of a member of the enum u is over.
func namesMember(u *types.LitUnionType) bool {
	e, isEnum := baseOf(u.Of).(*types.EnumType)
	return isEnum && slices.ContainsFunc(e.Members, func(m *types.Member) bool { return slices.Contains(u.Literals, m.Wire) })
}

// refBranch reports t a ref, a union of one, or a type a value computes.
func refBranch(t types.Type) bool {
	switch b := present(t).Base().(type) {
	case *types.RefType:
		return true
	case *types.LitUnionType:
		return refBranch(b.Of)
	}
	return dependent(present(t))
}

// literalAt reports word a literal of the union a value declared t is read in (TYP-09), a type a value computes read in
// fr: there a string is the literal and a word the ref. Where fr computes none, any branch's literal counts.
func (fr depFrame) literalAt(t types.Type, word string) bool {
	for range maxLitDepth {
		if t == nil {
			return false
		}
		ct, inner, ok := fr.computedIn(t)
		if !ok {
			return anyLiteral(t, word, nil)
		}
		u, isUnion := present(ct).Base().(*types.LitUnionType)
		if !isUnion || slices.Contains(u.Literals, word) {
			return isUnion
		}
		t, fr = u.Of, inner
	}
	return false
}

// anyLiteral is literalAt in any branch t computes, each function met once.
func anyLiteral(t types.Type, word string, met []*types.TypeFunc) bool {
	var fn *types.TypeFunc
	switch b := present(t).Base().(type) {
	case *types.LitUnionType:
		return slices.Contains(b.Literals, word) || anyLiteral(b.Of, word, met)
	case *types.TypeAppType:
		fn = b.Fn
	case *types.DepUnionType:
		fn = b.Fn
	}
	if fn == nil || slices.Contains(met, fn) {
		return false
	}
	met = append(slices.Clip(met), fn)
	return slices.ContainsFunc(types.Branches(fn), func(br types.Type) bool { return anyLiteral(br, word, met) })
}

// literalKey reports k, a key of type kt, a ref or a member whose text is a literal of kt's union: a string that would name it
// is the literal, and the JSON form of an operation's key is a string (API.md E25).
func literalKey(k value.Value, kt types.Type) bool {
	switch x := k.(type) {
	case *value.Ref:
		return !x.Key.IsInt && depFrame{}.literalAt(kt, x.Key.S)
	case *value.Member:
		return depFrame{}.literalAt(kt, x.CanonText())
	}
	return false
}

// wordText is word as a ref is written bare: the WORD before a map's `:`, else as a value (GRAMMAR.md 2.3); false for no word.
func wordText(word string, key bool) (string, bool) {
	if key {
		return word, isWord(word)
	}
	return syntax.ValueText(word)
}

// bareText is wordText at ws, false too where a name in scope there would be read instead (DECISIONS 496, 790).
func (ws writeScope) bareText(word string, key bool) (string, bool) {
	text, ok := wordText(word, key)
	return text, ok && (text != word || !ws.names(word))
}

// refBeside writes v, a ref at a position declared t, bare where its string would be a literal of t's union, key for a map's
// key; a *ValueError where it cannot be, and in a JSON source; false for any other value (DECISIONS 790).
func (p *canonPrinter) refBeside(v value.Value, t types.Type, key bool) bool {
	if sym, isSym := v.(*value.Symbol); isSym && t != nil && p.around.literalAt(t, sym.CanonText()) {
		p.beside = true // a word a cascade drops, a ref again once the Undo sets its driver back (E15)
	}
	if p.json {
		return p.jsonBeside(v, t, key)
	}
	x, isRef := v.(*value.Ref)
	if !isRef || t == nil || x.Key.IsInt || !p.around.literalAt(t, x.Key.S) {
		return false
	}
	text, ok := p.scope().bareText(x.Key.S, key)
	if !ok {
		p.clash(t, x, detailBeside)
	}
	p.beside = true
	p.b.WriteString(text)
	return true
}

// jsonBeside refuses v, a ref or an enum member at a position declared t, for a JSON source, where its string is a literal of
// t's union, key for a map's key; false for any other value (TYPES.md 13.2; DECISIONS 790).
func (p *canonPrinter) jsonBeside(v value.Value, t types.Type, key bool) bool {
	ref, isRef := v.(*value.Ref)
	_, isMember := v.(*value.Member)
	if t == nil || !isRef && !isMember || isRef && !key && ref.Key.IsInt {
		return false
	}
	word, err := wireKey(v)
	if err != nil || !p.around.literalAt(t, word) {
		return false
	}
	p.clash(t, v, detailBesideJSON)
	return true
}

// namedRef is v, a symbol an operation gave a position declared t whose branch is a ref, as that ref where its word is not
// read as the key: beside a name of it in scope, and in a JSON source (DECISIONS 496, 790); any other value as it is.
func (p *canonPrinter) namedRef(v value.Value, t types.Type) value.Value {
	sym, isSym := v.(*value.Symbol)
	if !isSym || t == nil || sym.P != nil || !p.json && !p.scope().names(sym.Name) {
		return v
	}
	et, _ := p.around.branchFor(t)
	if rt, isRef := baseOf(et).(*types.RefType); isRef {
		return &value.Ref{Key: value.Key{S: sym.Name}, T: rt}
	}
	return v
}

// clash refuses x, a ref or a member at a position declared t, whose string is a literal there.
func (p *canonPrinter) clash(t types.Type, x value.Value, detail string) {
	if p.err == nil {
		p.err = &ValueError{Expected: t.String(), Got: x.CanonText(), Detail: detail}
	}
}

// jsonRefs refuses v, declared t and read in fr, for a JSON source when a ref or a member it writes has a literal's string
// there (DECISIONS 790).
func (a *applier) jsonRefs(v value.Value, t types.Type, fr depFrame) error {
	if len(a.snap.besideRefs()) == 0 && !a.snap.beside.members {
		return nil
	}
	fr.a = a
	p := &canonPrinter{a: a, at: t, around: fr, json: true}
	p.value(v)
	var ve *ValueError
	if errors.As(p.err, &ve) {
		return ve
	}
	return nil
}

// itemRefs is jsonRefs of the item v that grown, the operation's collection with it, holds at position at, its key included.
func (x *opCtx) itemRefs(grown, v value.Value, at int) error {
	one := v
	switch g := grown.(type) {
	case *value.Map:
		one = &value.Map{T: g.T, Keys: g.Keys[at : at+1], Vals: []value.Value{v}}
	case *value.List:
		one = &value.List{T: g.T, Elems: []value.Value{v}}
	}
	k := len(x.res.Steps)
	if one == v {
		return x.a.jsonRefs(v, nil, x.frameAt(k))
	}
	return x.a.jsonRefs(one, x.declaredAt(k), x.frameAt(k))
}

// jsonValue is typedValue for a value a JSON source takes, a ref or member of it beside a literal of its string refused
// (DECISIONS 790).
func jsonValue(x *opCtx, lit Lit, ty types.Type, scope *types.Field) (value.Value, error) {
	v, err := typedValue(x, lit, ty, scope)
	if err != nil {
		return nil, err
	}
	return v, x.a.jsonRefs(v, ty, depFrame{})
}

// unionOr is t, or u where t is unknown and u a literal union, which says how a ref there is written (DECISIONS 790).
func unionOr(t, u types.Type) types.Type {
	if t != nil || u == nil {
		return t
	}
	if _, isUnion := present(u).Base().(*types.LitUnionType); isUnion {
		return u
	}
	return nil
}

// elemsAt is the declared type of l's elements at a position declared at, nil when unknown.
func elemsAt(at types.Type, l *value.List) types.Type {
	return unionOr(listItemType(declaredOr(at, l)), listItemType(l.T))
}

// itemsAt are the declared types of m's keys and values at a position declared at, nil when unknown.
func itemsAt(at types.Type, m *value.Map) (kt, vt types.Type) {
	own, ownVal, _ := mapTypes(present(m.T))
	kt, vt, _ = mapTypes(present(declaredOr(at, m)))
	return unionOr(kt, own), unionOr(vt, ownVal)
}

// at is fr where a value of m at key k is read, m declared t or nil: its dependent map's binder bound (TYPES.md 11.5).
func (fr depFrame) at(m *value.Map, t types.Type, k value.Value) depFrame {
	if dm, isDep := declaredBase(t, m.T).(*types.DepMapType); isDep {
		return fr.bind(dm.Binder, k)
	}
	return fr
}

// itemIn is fr where item i of c, a collection declared t or nil, is read (at), and the item's declared type, nil when unknown;
// c's own type for t where a type function gives that one.
func (fr depFrame) itemIn(c value.Value, t types.Type, i int) (depFrame, types.Type) {
	if t != nil && dependent(present(t)) {
		t = nil
	}
	switch x := c.(type) {
	case *value.List:
		return fr, elemsAt(t, x)
	case *value.Map:
		_, vt := itemsAt(t, x)
		return fr.at(x, t, x.Keys[i]), vt
	}
	return fr, nil
}

// lineKeys refuses an amend line whose path would name a ref bare where a name in scope reads its word, its string being a
// literal of its union (DECISIONS 790); f is the layer's file, nil for a new one.
func (x *opCtx) lineKeys(steps []Step, f *syntax.File) error {
	ws := writeScope{s: x.a.snap, pkg: x.res.root.pkg.Path, file: f}
	for _, st := range steps {
		kt := keyTypeIn(st.Container)
		if st.Seg.Kind != SegKey || st.Seg.Key.Kind != KeyWord || kt == nil || !(depFrame{}).literalAt(kt, st.Seg.Key.Text) {
			continue
		}
		if _, ok := ws.bareText(st.Seg.Key.Text, false); !ok {
			return &ValueError{Expected: kt.String(), Got: st.Seg.Key.Text, Detail: detailBeside}
		}
	}
	return nil
}
