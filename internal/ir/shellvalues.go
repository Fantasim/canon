package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/verify"
	"github.com/fantasim/canonlang/internal/wire"
)

// shellItem is one element of a collection as SH-11 writes it: its index, its entry key for its path, the key value written (a map's key, a keyed list's key field), its value, whether a table retired it, and the map it is of.
type shellItem struct {
	at      int
	ident   *value.Key
	key     value.Value
	val     value.Value
	retired bool
	m       *value.Map
}

// shellValueWalk is the value walk of one bash or env emit (SHELL.md SH-25): the package's findings, the target, the declaration walked and where its findings go, and the element assignments counted so far (W8032).
type shellValueWalk struct {
	u      *unit
	env    bool
	target string
	d      ShellDecl
	span   source.Span
	count  int
}

// checkShellValues walks the evaluated value of every selected declaration, var by var in file order: E8156 at the declaration for each var's first string a shell or rule B refuses, by SH-25's precedence; a refused part has no var, so its values are never walked. It returns the file's element assignments.
func (s *stage) checkShellValues(u *unit, es *emitSite, pl *ShellPlan) int {
	w := &shellValueWalk{u: u, env: es.e.Target == TargetEnv, target: targetWords[es.e.Target]}
	for _, d := range pl.Decls {
		if d.value() == nil {
			continue // its evaluation failed, with its own finding
		}
		w.d = d
		w.span, _ = s.shellDeclSite(u, d)
		for _, v := range d.Vars {
			w.judgeVar(v)
		}
	}
	return w.count
}

// value is d's evaluated value, nil when it has none.
func (d ShellDecl) value() value.Value {
	if d.Const != nil {
		return d.Const.V
	}
	return d.Value.V
}

// judgeVar judges and counts the elements one var writes: a none on its way to them writes none (SH-10).
func (w *shellValueWalk) judgeVar(v ShellVar) {
	t, x, ok := shellFollow(w.d.typeRef(), w.d.value(), v.Outer)
	switch {
	case !ok, v.Kind == ShellLen:
	case v.Kind == ShellScalar:
		w.leaf(v, x, nil)
	default:
		found := false
		for _, it := range shellItems(t, x) {
			found = w.item(v, t, &it, found)
		}
	}
}

// item counts it in v's array and, until v has its finding (found), judges it: a key in _KEYS, a leaf in a leaf's array; it reports whether v has its finding now.
func (w *shellValueWalk) item(v ShellVar, t TypeRef, it *shellItem, found bool) bool {
	switch v.Kind {
	case ShellKeys:
		w.count++
		return found || w.key(v, it)
	case ShellRetired:
		if it.retired {
			w.count++
		}
	case ShellIndexed, ShellAssoc:
		if _, leaf, ok := shellFollow(*t.Elem, it.val, v.Inner); ok {
			w.count++
			return found || w.leaf(v, leaf, it)
		}
	case ShellScalar, ShellLen: // no element: judgeVar's own
	}
	return found
}

// key judges one key of a bash array (SH-11, SH-25): U+0000 at the entry's path, an empty key at the collection's; it reports whether it found one.
func (w *shellValueWalk) key(v ShellVar, it *shellItem) bool {
	text, ok := it.keyText()
	verdict := bashVerdict(text, true)
	switch {
	case !ok || verdict.why == shellOK:
		return false
	case verdict.why == refuseEmptyKey:
		w.report(verdict, shellPath(w.d, v, nil, false))
	default:
		w.report(verdict, shellPath(w.d, v, it, false))
	}
	return true
}

// leaf judges one leaf x that SH-09 writes as a string, it its element or nil for a scalar: rule B under env, U+0000 under bash; it reports whether it found one.
func (w *shellValueWalk) leaf(v ShellVar, x value.Value, it *shellItem) bool {
	text, ok := shellText(x)
	if !ok {
		return false
	}
	verdict := bashVerdict(text, false)
	if w.env {
		verdict = envVerdict(v.Name, text)
	}
	if verdict.why == shellOK {
		return false
	}
	w.report(verdict, shellPath(w.d, v, it, true))
	return true
}

// report is the E8156 variant of verdict at the declaration walked, naming path.
func (w *shellValueWalk) report(verdict shellVerdict, path string) {
	switch verdict.why {
	case refuseNul:
		w.u.report(diag.E8156.AtNul(w.span, w.target, path))
	case refuseEmptyKey:
		w.u.report(diag.E8156.AtEmptyKey(w.span, path))
	case refuseEnvChar:
		w.u.report(diag.E8156.AtEnvChar(w.span, path, verdict.char))
	case refuseEnvEnd:
		w.u.report(diag.E8156.AtEnvEnd(w.span, path))
	case refuseEnvLine:
		w.u.report(diag.E8156.AtEnvLine(w.span, path, int64(verdict.n), envLineMax))
	case shellOK: // written: nothing to report
	}
}

// shellText is the text SH-09 and SH-11 write as a string for x: a string or an asset's path, an enum member's wire value, a ref's key chain leaf (wire.RefLeaf), an enum leaf's wire value and never its code (SH-09); false for a number, a Bool, a none.
func shellText(x value.Value) (string, bool) {
	switch v := x.(type) {
	case *value.Str:
		return v.V, true
	case *value.Member:
		return v.Enum.Members[v.Index].Wire, true
	case *value.Ref:
		leaf, err := wire.RefLeaf(v)
		if err != nil || v.Key.IsInt {
			return "", false
		}
		return shellText(leaf)
	}
	return "", false
}

// keyText is the text an element's key is written with as a string (SH-11): its key value's, else its entry key's; false for an integer key.
func (it *shellItem) keyText() (string, bool) {
	if it.key != nil {
		return shellText(it.key)
	}
	if it.ident != nil && !it.ident.IsInt {
		return it.ident.S, true
	}
	return "", false
}

// shellFollow reads the positions pos from x of type t, through records: false when a none, or no value, is met on the way (SH-10). The type returned has no outer optional.
func shellFollow(t TypeRef, x value.Value, pos []int) (TypeRef, value.Value, bool) {
	for _, i := range pos {
		t = shellUnwrap(t)
		r, isRecord := x.(*value.Record)
		rec, _ := t.Named.(*Record)
		if !isRecord || rec == nil || i >= len(r.Fields) || i >= len(rec.Fields) {
			return t, nil, false
		}
		x, t = r.Fields[i], rec.Fields[i].Type
	}
	_, none := x.(*value.None)
	return shellUnwrap(t), x, x != nil && !none
}

// shellUnwrap is t without its optionals.
func shellUnwrap(t TypeRef) TypeRef {
	for t.Kind == types.Optional && t.Elem != nil {
		t = *t.Elem
	}
	return t
}

// shellItems are the elements of the collection x of type t, in entry order (SH-07).
func shellItems(t TypeRef, x value.Value) []shellItem {
	var out []shellItem
	switch c := x.(type) {
	case *value.List:
		keyAt := shellKeyField(t)
		for i, e := range c.Elems {
			out = append(out, shellItem{at: i, val: e})
			if r, ok := e.(*value.Record); ok && keyAt >= 0 && r.Ident != nil && keyAt < len(r.Fields) {
				out[i].ident, out[i].key = &r.Ident.Key, r.Fields[keyAt]
			}
		}
	case *value.Table:
		for i, e := range c.Entries {
			out = append(out, shellItem{at: i, val: e})
			if e.Ident != nil {
				out[i].ident, out[i].retired = &e.Ident.Key, e.Ident.Retired
			}
		}
	case *value.Map:
		for i := range c.Keys {
			out = append(out, shellItem{at: i, key: c.Keys[i], val: c.Vals[i], m: c})
		}
	}
	return out
}

// shellKeyField is the position of a keyed list's key field in its element record, -1 for a plain list.
func shellKeyField(t TypeRef) int {
	if t.KeyedBy == nil || t.Elem == nil {
		return -1
	}
	rec, _ := shellUnwrap(*t.Elem).Named.(*Record)
	if rec == nil {
		return -1
	}
	return slices.IndexFunc(rec.Fields, func(f *Field) bool { return f.Name == t.KeyedBy.Name })
}

// shellPath is the value path a finding names (EVALUATION.md §13, API-02): the declaration, the fields of v's Outer, then for an element it its segment and, with inner, the fields of v's Inner.
func shellPath(d ShellDecl, v ShellVar, it *shellItem, inner bool) string {
	t, p := shellFieldPath(d.typeRef(), verify.Root(d.name()), v.Outer)
	if it == nil {
		return p.String()
	}
	p = it.segment(p)
	if inner && t.Elem != nil {
		_, p = shellFieldPath(*t.Elem, p, v.Inner)
	}
	return p.String()
}

// shellFieldPath is p followed by the Canon names of the fields at pos from t, with the type reached.
func shellFieldPath(t TypeRef, p *verify.Path, pos []int) (TypeRef, *verify.Path) {
	for _, i := range pos {
		t = shellUnwrap(t)
		rec, _ := t.Named.(*Record)
		if rec == nil || i >= len(rec.Fields) {
			break
		}
		p, t = p.Field(rec.Fields[i].Name), rec.Fields[i].Type
	}
	return shellUnwrap(t), p
}

// segment is p followed by it: a map entry by its key, a table entry or keyed-list element by its entry key, a list element by its index (API-02).
func (it *shellItem) segment(p *verify.Path) *verify.Path {
	switch {
	case it.m != nil:
		return p.MapKey(it.key, shellMapKeyType(it.m))
	case it.ident != nil && it.key == nil:
		return p.Entry(*it.ident)
	case it.ident != nil:
		return p.Key(*it.ident)
	}
	return p.Index(it.at)
}

// shellMapKeyType is the key type m is declared with, nil for a dependent map's, keyed by refs.
func shellMapKeyType(m *value.Map) types.Type {
	if m.T == nil {
		return nil
	}
	if mt, ok := m.T.Base().(*types.MapType); ok {
		return mt.Key
	}
	return nil
}
