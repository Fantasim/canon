package ir

import (
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// keyMethod is a method that reads a value by key: its form, and whether a table or keyed list (keyed), a map (mapped) reads by key through it.
type keyMethod struct {
	form          KeyForm
	keyed, mapped bool
}

// keyColl is the let a key read reads: its object, its key and element types, mapped for a map, keyField a keyed list's key field.
type keyColl struct {
	obj       check.Object
	key, elem types.Type
	mapped    bool
	keyField  *types.Field
}

// keyChain is a key read as written: its key, its form, and its `.f` or `?.f` steps from the element, in order.
type keyChain struct {
	key   syntax.Expr
	form  KeyForm
	steps []*syntax.SelectorExpr
}

// e9001At builds an E9001 finding in one variant.
type e9001At = func(span, construct source.Span, fn string) *diag.Builder

// keyCollOf is the let e names when its type is a table, a keyed list or a map, which a translated body reads by key (DECISIONS 531 (D-KEYREAD)); false for any other expression.
func (t *translator) keyCollOf(e syntax.Expr) (keyColl, bool) {
	var o check.Object
	switch x := syntax.Unparen(e).(type) {
	case *syntax.IdentExpr:
		o = t.s.info.Uses[x]
	case *syntax.SelectorExpr:
		if x.Name != nil {
			o = t.s.info.NameUses[x.Name]
		}
	}
	if o == nil || o.Kind() != check.ObjLet || o.Type() == nil {
		return keyColl{}, false
	}
	c := keyColl{obj: o}
	switch x := o.Type().Base().(type) {
	case *types.TableType:
		c.key, c.elem = types.StringType, x.Elem
	case *types.ListType:
		if x.KeyedBy == nil {
			return keyColl{}, false
		}
		c.key, c.elem, c.keyField = x.KeyedBy.Type, x.Elem, x.KeyedBy
	case *types.MapType:
		c.key, c.elem, c.mapped = x.Key, x.Value, true
	default:
		return keyColl{}, false
	}
	return c, true
}

// keyCall is the key method x calls with one positional argument on a let read by key, when that let's collection reads by key through it (keyMethods); false for any other call.
func (t *translator) keyCall(x *syntax.CallExpr) (keyMethod, keyColl, bool) {
	sel, isSel := x.Fun.(*syntax.SelectorExpr)
	c := t.s.info.Calls[x]
	if !isSel || sel.X == nil || c == nil || c.Kind != check.CalleeBuiltin || len(x.Args) != 1 || x.Args[0].Name != nil {
		return keyMethod{}, keyColl{}, false
	}
	m, isKey := keyMethods[c.Builtin]
	coll, isColl := t.keyCollOf(sel.X)
	if !isKey || !isColl || coll.mapped && !m.mapped || !coll.mapped && !m.keyed {
		return keyMethod{}, keyColl{}, false
	}
	return m, coll, true
}

// keyChainOf is e as `c[k]`, `c.get(k)` or `c.find(k)` on a let read by key, then its `.f` and `?.f` steps; false for any other expression.
func (t *translator) keyChainOf(e syntax.Expr) (keyChain, keyColl, bool) {
	var ch keyChain
	e = syntax.Unparen(e)
	for sel, isSel := e.(*syntax.SelectorExpr); isSel && sel.X != nil && sel.Name != nil; sel, isSel = e.(*syntax.SelectorExpr) {
		ch.steps = append(ch.steps, sel)
		e = syntax.Unparen(sel.X)
	}
	slices.Reverse(ch.steps)
	switch x := e.(type) {
	case *syntax.IndexExpr:
		c, ok := t.keyCollOf(x.X)
		ch.key = x.Index
		return ch, c, ok
	case *syntax.CallExpr:
		m, c, ok := t.keyCall(x)
		ch.form = m.form
		if ok {
			ch.key = x.Args[0].Value
		}
		return ch, c, ok && m.form == KeyGet
	}
	return keyChain{}, keyColl{}, false
}

// keyIndex is `c[k]` on a let read by key, no step after it (KeyIndex); false for any other index, a list's or a slice.
func (t *translator) keyIndex(x *syntax.IndexExpr) (PExpr, bool) {
	c, ok := t.keyCollOf(x.X)
	if _, isRange := syntax.Unparen(x.Index).(*syntax.RangeExpr); !ok || isRange {
		return nil, false
	}
	return t.keyRead(x, keyChain{key: x.Index, form: KeyIndex}, c), true
}

// keyStep is `c[k]` with its `.f` steps, or `c.get(k)?.f` outside the `??` that would close it (E9001); false for any other selector.
func (t *translator) keyStep(x *syntax.SelectorExpr) (PExpr, bool) {
	ch, c, ok := t.keyChainOf(x)
	switch {
	case !ok:
		return nil, false
	case ch.form == KeyGet:
		t.unclosed(x, ch, c)
		return nil, true
	}
	return t.keyRead(x, ch, c), true
}

// keyTest is `c.hasKey(k)` or `c.contains(k)` (KeyHas), or `c.get(k)` and `c.find(k)` outside the `??` that would close them (E9001); false for any other call.
func (t *translator) keyTest(x *syntax.CallExpr) (PExpr, bool) {
	m, c, ok := t.keyCall(x)
	if !ok {
		return nil, false
	}
	ch := keyChain{key: x.Args[0].Value, form: m.form}
	if m.form == KeyGet {
		t.unclosed(x, ch, c)
		return nil, true
	}
	return t.keyRead(x, ch, c), true
}

// keyIn is `k in c` on a map read by key (KeyHas); false for any other `in`, an element's membership included (DECISIONS 317).
func (t *translator) keyIn(x *syntax.BinaryExpr) (PExpr, bool) {
	c, ok := t.keyCollOf(x.Y)
	if x.Op != syntax.KwIn || !ok || !c.mapped {
		return nil, false
	}
	return t.keyRead(x, keyChain{key: x.X, form: KeyHas}, c), true
}

// keyGet is the left of the `??` closing `c.get(k)` or `c.find(k)` and its steps (KeyGet); false for any other left.
func (t *translator) keyGet(left syntax.Expr) (PExpr, bool) {
	ch, c, ok := t.keyChainOf(left)
	if !ok || ch.form != KeyGet {
		return nil, false
	}
	return t.keyRead(left, ch, c), true
}

// unclosed refuses a `get` or `find` no `??` closes: its optional never escapes as a value (E9001; `value` first for a let no generated code holds).
func (t *translator) unclosed(e syntax.Expr, ch keyChain, c keyColl) {
	if _, ok := t.keyValue(e, ch, c); ok {
		t.refuseScan(e, ch.key)
	}
}

// keyRead is the key read ch of c written e (CONFORMANCE.md §2.2; DECISIONS 531 (D-KEYREAD)): its steps, its key, of the let's key type and no ref, and its value, a public let of the package; nil, reported, when refused or broken.
func (t *translator) keyRead(e syntax.Expr, ch keyChain, c keyColl) PExpr {
	v, ok := t.keyValue(e, ch, c)
	if !ok {
		return nil
	}
	path, at := t.keyPath(ch, c.elem)
	if at == nil && !t.keyTyped(ch.key, c.key) {
		at = diag.E9001.AtConstruct
	}
	if at != nil {
		t.refuseScanAs(e, at, ch.key)
		return nil
	}
	if t.keyBigint(e, c, path) {
		t.within(func() { t.expr(ch.key) })
		return nil
	}
	key := t.exprWith(ch.key, false) // at its own type: `k in m` checks k as an optional key
	if !present(key) {
		return nil
	}
	return &KeyRead{T: t.typ(e), Value: v, Form: ch.form, Key: presentKey(key), Path: path}
}

// keyBigint is E9006 `bigintRead` at e for a key read into a list keyed by a @ts(bigint) field, or stepping through one, outside a fn with @ts(bigint) (DECISIONS 595); the field is named after the let.
func (t *translator) keyBigint(e syntax.Expr, c keyColl, path []*Field) bool {
	if c.keyField != nil && t.bigintUse(e, bigField(c.keyField), c.obj.Name()+qnameSep+c.keyField.Name) {
		return true
	}
	names := []string{c.obj.Name()}
	for _, f := range path {
		names = append(names, f.Name)
		if t.bigintUse(e, f.BigInt, strings.Join(names, qnameSep)) {
			return true
		}
	}
	return false
}

// keyValue is the IR of c's let, a public let of the package; another package's let or a local one is E9001 `value`, no generated code of the package holding it; false when refused or broken.
func (t *translator) keyValue(e syntax.Expr, ch keyChain, c keyColl) (*Value, bool) {
	o := c.obj
	switch {
	case t.s.info.Broken[o]:
		t.broken = true
		return nil, false
	case o.Pkg() != t.site.pkg || isLocalDecl(o.Decl()):
		name := o.Name()
		if o.Pkg() != t.site.pkg {
			name = o.Pkg() + qnameSep + name
		}
		t.refuseScanAs(e, func(sp, construct source.Span, fn string) *diag.Builder {
			return diag.E9001.AtValue(sp, construct, name, fn)
		}, ch.key)
		return nil, false
	}
	for _, vs := range t.u.values {
		if vs.obj == o {
			return vs.v, true
		}
	}
	t.broken = true
	return nil, false
}

// keyPath are the fields ch steps through from elem, none for a key test, or the E9001 variant refusing it: a step through anything but a plain record's field, an input field or, after `c[k]`, an optional field or `?.`; an end that is no scalar, a record or a ref left whole being `record`.
func (t *translator) keyPath(ch keyChain, elem types.Type) ([]*Field, e9001At) {
	if ch.form == KeyHas {
		return nil, nil
	}
	ty, path := elem, make([]*Field, 0, len(ch.steps))
	for _, st := range ch.steps {
		rec := structuredRecord(ty)
		var f *types.Field
		if rec != nil {
			f = fieldNamed(rec.Fields, st.Name.Name)
		}
		if f == nil || f.Input != nil || st.Optional && ch.form == KeyIndex {
			return nil, diag.E9001.AtConstruct
		}
		inner, optional := unwrapOptional(f.Type)
		if optional && ch.form == KeyIndex {
			return nil, diag.E9001.AtConstruct
		}
		path, ty = append(path, t.s.record(rec).Fields[f.Index]), inner
	}
	switch {
	case portableScalar(ty):
		return path, nil
	case recordValueKinds[ty.Base().Kind()]:
		return nil, diag.E9001.AtRecord
	}
	return nil, diag.E9001.AtConstruct
}

// keyTyped reports a key read whose key type is a String, an integer or an enum, written as a value of one (keyOperand): never a ref into the collection, an optional or `none` (STDLIB.md §5, §6; DECISIONS 531 (D-KEYREAD)).
func (t *translator) keyTyped(key syntax.Expr, keyType types.Type) bool {
	return keyKinds[keyType.Base().Kind()] && t.keyOperand(key)
}

// keyOperand reports a key that is a value of a key kind, converted at most into the optional `k in m` checks it as; an `if`, a `match` or a `??` the checker typed that optional is one when every value it gives is (keyGives): `k` is an expression of the key type (CONFORMANCE.md §2.2).
func (t *translator) keyOperand(key syntax.Expr) bool {
	key = syntax.Unparen(key)
	ty, conv := t.s.info.Types[key], t.s.info.Conv[key]
	switch {
	case conv != nil && (conv.Kind != check.ConvWrap || conv.Inner != nil):
		return false
	case ty == nil || keyKinds[ty.Base().Kind()]:
		return true
	}
	inner, optional := unwrapOptional(ty)
	return optional && keyKinds[inner.Base().Kind()] && t.keyGives(key)
}

// keyGives reports an `if` whose branches, a `match` whose arms, or a `??` whose default are each a key value (keyOperand); false for any other expression, which may be none.
func (t *translator) keyGives(key syntax.Expr) bool {
	switch x := key.(type) {
	case *syntax.IfExpr:
		switch {
		case x.Then == nil:
			return false
		case x.ElseIf != nil:
			return t.keyOperand(x.Then.X) && t.keyOperand(x.ElseIf)
		}
		return x.Else != nil && t.keyOperand(x.Then.X) && t.keyOperand(x.Else.X)
	case *syntax.MatchExpr:
		return !slices.ContainsFunc(x.Arms, func(a *syntax.MatchArm) bool { return !t.keyOperand(a.Body) })
	case *syntax.BinaryExpr:
		return x.Op == syntax.TokCoalesce && t.keyOperand(x.Y)
	}
	return false
}

// presentKey is a key keyOperand accepted at its present type: an `if`, a `match`, a `??` or the Let a Bool match binds its scrutinee in, typed the optional `in` checks the key as, gives each value without its wrap, so every target's helper takes the key type (CONFORMANCE.md §2.2); any other node is n.
func presentKey(n PExpr) PExpr {
	if w, isWrap := n.(*Wrap); isWrap {
		return w.X
	}
	ty := n.Type()
	if ty.Kind != types.Optional || ty.Elem == nil {
		return n
	}
	switch x := n.(type) {
	case *If:
		return &If{T: *ty.Elem, Cond: x.Cond, Then: presentKey(x.Then), Else: presentKey(x.Else)}
	case *Match:
		arms := make([]*MatchArm, len(x.Arms))
		for i, a := range x.Arms {
			arms[i] = &MatchArm{Members: a.Members, Default: a.Default, X: presentKey(a.X)}
		}
		return &Match{T: *ty.Elem, X: x.X, Arms: arms}
	case *Coalesce:
		return &Coalesce{T: *ty.Elem, X: x.X, Y: presentKey(x.Y)}
	case *Let:
		return &Let{T: *ty.Elem, Name: x.Name, Value: x.Value, Body: presentKey(x.Body)}
	}
	return n
}
