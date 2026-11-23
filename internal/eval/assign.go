package eval

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// compound is the operator of each compound assignment (TYPES.md §7.1).
var compound = map[syntax.TokenKind]syntax.TokenKind{
	syntax.TokAddAssign: syntax.TokPlus, syntax.TokSubAssign: syntax.TokMinus,
	syntax.TokMulAssign: syntax.TokStar, syntax.TokDivAssign: syntax.TokSlash,
}

// execAssign rebinds a var, an element at any depth copied on write (EVALUATION.md §4.1).
func execAssign(r *run, s syntax.Stmt) flow {
	x := s.(*syntax.AssignStmt)
	root, segs := assignPath(x.Target)
	obj := r.ev.info.Uses[root]
	cur, ok := r.fr.get(obj)
	if root == nil || obj == nil || !ok {
		r.bug(s)
		return flowAbort
	}
	keys := make([]value.Value, len(segs))
	for i, seg := range segs {
		if keys[i] = r.eval(seg.Index); keys[i] == nil {
			return flowAbort
		}
	}
	t := obj.Type()
	for range segs {
		t = elementType(t)
	}
	v := r.assigned(x, cur, keys, t)
	if v == nil {
		return flowAbort
	}
	owned := len(keys) > 0 && r.fr.owner(obj)
	next := r.setAt(cur, keys, v, x, owned)
	if next == nil {
		return flowAbort
	}
	r.rebind(obj, next, owned || len(keys) > 0 && next != cur)
	return flowNext
}

// rebind binds obj to v, owned by the frame when an element assignment made v: a copy, or the
// collection the frame already owned, updated in place (owned.go).
func (r *run) rebind(obj check.Object, v value.Value, owned bool) {
	r.fr.set(obj, v)
	if owned {
		r.fr.own(obj, v)
		return
	}
	r.fr.disown(obj)
}

// assignedValue evaluates an assignment's right-hand side: the stored value, or a compound one's operand (TYPES.md §6.2).
func (r *run) assignedValue(e syntax.Expr, compound bool) value.Value {
	if compound {
		return r.eval(e)
	}
	return r.evalStored(e, nil)
}

// assigned is e, or `old op e` with old read before e is evaluated (EVALUATION.md §2.2).
func (r *run) assigned(x *syntax.AssignStmt, cur value.Value, keys []value.Value, t types.Type) value.Value {
	op, isCompound := compound[x.Op]
	var old value.Value
	if isCompound {
		if old = r.getAt(cur, keys, x); old == nil {
			return nil
		}
	}
	rhs := r.assignedValue(x.Value, isCompound)
	if rhs == nil {
		return nil
	}
	s := objSite(r.ev.info.Uses[rootOf(x.Target)])
	if !isCompound {
		return r.store(rhs, t, s, nil)
	}
	return r.store(r.binop(op, old, rhs, x, t), t, s, nil)
}

// rootOf is the root name of an assignment target.
func rootOf(e syntax.Expr) *syntax.IdentExpr {
	root, _ := assignPath(e)
	return root
}

// objSite is the declaration of a var or a top-level let with a written type, `n: Int`.
func objSite(obj check.Object) site {
	switch d := obj.Decl().(type) {
	case *syntax.VarStmt:
		return declSite(obj.File(), d.Name, d.Type)
	case *syntax.LetDecl:
		return declSite(obj.File(), d.Name, d.Type)
	}
	return site{}
}

// assignPath is the root name of an assignment target and its index segments, root first.
func assignPath(e syntax.Expr) (*syntax.IdentExpr, []*syntax.IndexExpr) {
	var segs []*syntax.IndexExpr
	for {
		switch x := e.(type) {
		case *syntax.IdentExpr:
			for i, j := 0, len(segs)-1; i < j; i, j = i+1, j-1 {
				segs[i], segs[j] = segs[j], segs[i]
			}
			return x, segs
		case *syntax.IndexExpr:
			segs = append(segs, x)
			e = x.X
		case *syntax.ParenExpr:
			e = x.X
		default:
			return nil, nil
		}
	}
}

// elementType is the type of an element of a list, a value of a map, an entry of a table.
func elementType(t types.Type) types.Type {
	switch x := t.Base().(type) {
	case *types.ListType:
		return x.Elem
	case *types.MapType:
		return x.Value
	case *types.TableType:
		return x.Elem
	}
	return t
}

// getAt reads the element at keys.
func (r *run) getAt(v value.Value, keys []value.Value, at syntax.Node) value.Value {
	for _, k := range keys {
		i, found := r.slot(v, k, at, false)
		if !found {
			return nil
		}
		v = slotValue(v, i)
	}
	return v
}

// setAt is v with the element at keys replaced (EVALUATION.md §4.1), in place when owned.
func (r *run) setAt(v value.Value, keys []value.Value, nv value.Value, at syntax.Node, owned bool) value.Value {
	if len(keys) == 0 {
		return nv
	}
	i, found := r.slot(v, keys[0], at, len(keys) == 1)
	if !found {
		return nil
	}
	inner := nv
	if len(keys) > 1 {
		if inner = r.setAt(slotValue(v, i), keys[1:], nv, at, false); inner == nil { // below the root, always a copy
			return nil
		}
	} else if !r.keepsKey(v, i, nv, at) {
		return nil
	}
	if owned {
		return r.ev.updated(v, i, keys[0], inner)
	}
	return r.ev.replaced(v, i, keys[0], inner)
}

// slot finds key k in v: the position of a list element, a map entry (-1 for a new key when
// adding is allowed) or a keyed entry; E4002 when it is missing.
func (r *run) slot(v, k value.Value, at syntax.Node, adding bool) (int, bool) {
	switch x := v.(type) {
	case *value.Map:
		r.site = r.span(at)
		if i, ok := std.MapIndex(r.host(), x, k); !ok || i >= 0 {
			return i, ok
		}
		if adding {
			return -1, true
		}
	case *value.List:
		if n, ok := k.(*value.Int); ok && !std.Keyed(x) {
			return r.listSlot(x, n.V, at)
		}
		return r.keyedSlot(v, k, at)
	case *value.Table:
		return r.keyedSlot(v, k, at)
	}
	r.fail(diag.E4002.AtKey(r.span(at), k, r.typeOfNode(v)))
	return 0, false
}

// listSlot is position n of a plain list, negative from the end; E4002 when it is missing.
func (r *run) listSlot(l *value.List, n int64, at syntax.Node) (int, bool) {
	i := n
	if i < 0 {
		i += int64(len(l.Elems))
	}
	if i >= 0 && i < int64(len(l.Elems)) {
		return int(i), true
	}
	r.fail(diag.E4002.AtIndex(r.span(at), n, int64(len(l.Elems))))
	return 0, false
}

func (r *run) keyedSlot(v, k value.Value, at syntax.Node) (int, bool) {
	key, _ := std.KeyOf(k)
	if i := keyedPos(v, key); i >= 0 {
		return i, true
	}
	r.fail(diag.E4002.AtKey(r.span(at), k, r.typeOfNode(v)))
	return 0, false
}

// keyedPos is the position of the first entry of key k of a table or keyed list, -1 when none.
func keyedPos(v value.Value, k value.Key) int {
	if t, ok := v.(*value.Table); ok {
		return slices.IndexFunc(t.Entries, func(rec *value.Record) bool { return hasKey(rec, k) })
	}
	return slices.IndexFunc(std.Elems(v), func(e value.Value) bool {
		rec, ok := e.(*value.Record)
		return ok && hasKey(rec, k)
	})
}

// hasKey reports an entry of key k.
func hasKey(rec *value.Record, k value.Key) bool {
	return rec.Ident != nil && rec.Ident.Key == k
}

// typeOfNode names a collection by its type, for E4002 in an assignment.
func (r *run) typeOfNode(v value.Value) string {
	return v.Type().String()
}

func slotValue(v value.Value, i int) value.Value {
	if m, ok := v.(*value.Map); ok {
		return m.Vals[i]
	}
	return std.Elems(v)[i]
}

// keepsKey is false, after a hard E4004, when nv answers in slot i to another key (EVALUATION.md §4.1; DECISIONS 512).
func (r *run) keepsKey(v value.Value, i int, nv value.Value, at syntax.Node) bool {
	old := slotEntry(v, i)
	rec, isRec := nv.(*value.Record)
	if !keyedColl(v) || !isRec || old == nil || old.Ident == nil {
		return true
	}
	for _, got := range assignedKeys(v, rec) {
		if got != old.Ident.Key {
			r.fail(diag.E4004.AtSlot(r.span(at), keyArg(old.Ident.Key), keyArg(got)))
			return false
		}
	}
	return true
}

// assignedKeys are the keys rec answers to in a slot of v, a keyed list or a table, identity
// first: its identity key when it is an entry, then its key field in a keyed list.
func assignedKeys(v value.Value, rec *value.Record) []value.Key {
	var out []value.Key
	if rec.Ident != nil {
		out = append(out, rec.Ident.Key)
	}
	l, isList := v.(*value.List)
	if !isList {
		return out
	}
	if f := keyOfList(l); f != nil && fieldAt(rec, f.Index) != nil {
		if k, ok := std.KeyOf(fieldAt(rec, f.Index)); ok {
			out = append(out, k)
		}
	}
	return out
}

// slotEntry is the record in slot i of a list or a table, nil for any other slot.
func slotEntry(v value.Value, i int) *value.Record {
	switch x := v.(type) {
	case *value.Table:
		return x.Entries[i]
	case *value.List:
		rec, _ := x.Elems[i].(*value.Record)
		return rec
	}
	return nil
}

// keyArg is a key as the value argument of a finding, printed as its text.
type keyArg value.Key

func (k keyArg) CanonText() string { return value.Key(k).Text() }

// replaced copies v with slot i set to nv; slot -1 of a map appends key k.
func (e *Evaluator) replaced(v value.Value, i int, k, nv value.Value) value.Value {
	switch x := v.(type) {
	case *value.Map:
		return x.Replaced(i, k, nv)
	case *value.List:
		elems := append([]value.Value(nil), x.Elems...)
		elems[i] = e.slotIdent(x, nv)
		return &value.List{T: x.T, Elems: elems, P: x.P}
	case *value.Table:
		entries := append([]*value.Record(nil), x.Entries...)
		if rec, ok := e.entryIdent(x, i, nv).(*value.Record); ok {
			entries[i] = rec
		}
		return &value.Table{T: x.T, Entries: entries, P: x.P}
	}
	return v
}

// slotIdent is nv put in a slot of l, never with the replaced one's identity (TYPES.md §6.3; DECISIONS 510).
func (e *Evaluator) slotIdent(l *value.List, nv value.Value) value.Value {
	rec, isRec := nv.(*value.Record)
	lt, isList := l.T.Base().(*types.ListType)
	if !isRec || rec.Ident != nil || !isList || lt.KeyedBy == nil {
		return nv
	}
	if lt.KeyedBy.Index >= len(rec.Fields) || rec.Fields[lt.KeyedBy.Index] == nil {
		return nv
	}
	// an entry kept its own; any other record gets one by its key, in a collection of its own as keyedElems gives
	k, _ := std.KeyOf(rec.Fields[lt.KeyedBy.Index])
	return e.withIdentity(rec, &value.Identity{Coll: &types.Collection{Kind: types.CollLet, Elem: lt.Elem, KeyedBy: lt.KeyedBy}, Key: k}, false)
}

// entryIdent is nv in slot i of t: an entry keeps its own identity, a record takes the slot's key apart (DECISIONS 512).
func (e *Evaluator) entryIdent(t *value.Table, i int, nv value.Value) value.Value {
	rec, isRec := nv.(*value.Record)
	tt, isTable := t.T.Base().(*types.TableType)
	old := t.Entries[i]
	if !isRec || rec.Ident != nil || !isTable || old.Ident == nil {
		return nv
	}
	return e.withIdentity(rec, &value.Identity{Coll: &types.Collection{Kind: types.CollLet, Elem: tt.Elem}, Key: old.Ident.Key}, false)
}
