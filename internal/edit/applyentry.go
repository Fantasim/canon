package edit

import (
	"slices"

	"github.com/fantasim/canonlang/internal/build"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// addEntryOp adds an entry to a table or a map: a key that exists is
// ErrKeyExists (E3); a table whose entries live in files gets a new file (N1).
func addEntryOp(x *opCtx) error {
	if x.a.env.EditLayer != "" {
		return x.layerAddEntry()
	}
	switch t := x.res.Target.(type) {
	case *value.Table:
		return x.addTableEntry(t)
	case *value.Map:
		return x.addMapEntry(t)
	}
	return ErrBadOp
}

// entryParts is a new entry: its canonical segment, its key, its value, the collection with it, and for a
// map entry the frame its value's type arguments are read in (TYPES.md 11.5) and the declared types of both.
type entryParts struct {
	seg   Seg
	key   value.Value
	v     value.Value
	grown value.Value
	fr    *depFrame
	kt, t types.Type
}

// around is the frame e's value is read in, none for a table's entry.
func (e entryParts) around() depFrame {
	if e.fr == nil {
		return depFrame{}
	}
	return *e.fr
}

// newTableEntry types AddEntry's key and value for t; literal: a table literal holds it (§4.3).
func (x *opCtx) newTableEntry(t *value.Table, literal bool) (entryParts, error) {
	tt, ok := present(x.targetType()).Base().(*types.TableType)
	if !ok {
		return entryParts{}, ErrBadOp
	}
	kv, err := x.key(types.StringType)
	if err != nil {
		return entryParts{}, err
	}
	key := kv.CanonText()
	if err := x.tableKey(key, literal); err != nil {
		return entryParts{}, err
	}
	if entryIndex(t.Entries, key) >= 0 {
		return entryParts{}, ErrKeyExists
	}
	v, err := x.typed(x.op.Value, tt.Elem)
	if err != nil {
		return entryParts{}, err
	}
	rec, ok := v.(*value.Record)
	if !ok {
		return entryParts{}, ErrBadOp
	}
	rec.Ident = &value.Identity{Key: value.Key{S: key}}
	grown := &value.Table{T: t.T, Entries: slices.Concat(t.Entries, []*value.Record{rec}), P: t.P}
	x.a.pin(rec, tt.Elem, x.frameAt(len(x.res.Steps)).item(grown, len(t.Entries)))
	return entryParts{seg: entrySeg(rec.Ident.Key), key: kv, v: rec, grown: grown}, nil
}

func (x *opCtx) addTableEntry(t *value.Table) error {
	e, err := x.newTableEntry(t, x.ownCanon())
	if err != nil {
		return err
	}
	rec := e.v.(*value.Record)
	tt, isTable := t.T.Base().(*types.TableType)
	stable := isTable && tt.Stable
	if stable {
		x.inverse(Operation{Kind: OpRetire, Path: childPath(x.res.Canonical, e.seg)}) // its locked id is never removed (API.md E4, E23)
	} else {
		x.addInverse(e.seg)
	}
	if stable && len(x.res.Steps) == 0 {
		x.w.locked = append(x.w.locked, Locked{Name: x.res.root.lockName(), Key: rec.Ident.Key.Text()})
		x.a.held[childPath(x.res.Canonical, e.seg)] = true
	}
	c := x.j.last()
	if c.newFile {
		return x.newEntryFile(rec, e.key)
	}
	key := e.key.CanonText()
	count := len(t.Entries)
	it := newItem{v: rec, grown: e.grown, key: key, at: count, count: count, text: func() (string, error) { return x.a.entryText(key, rec, false) }}
	if c.files && c.mode == ModeCanon {
		return x.literalItem(c, it)
	}
	return x.insertItem(it)
}

// literalItem puts it into c's literal, which entries declared in the let's own file follow
// (W2): appended after the literal's items, or at a place among them (API.md N1).
func (x *opCtx) literalItem(c cursor, it newItem) error {
	n := it.count - len(c.entries)
	switch {
	case it.at == it.count:
		it.at = n
	case it.at > n:
		return &NotEditableError{Reason: ReasonOrder}
	}
	it.count = n
	return x.insertCanon(c, it)
}

// newMapEntry types AddEntry's key and value for map m.
func (x *opCtx) newMapEntry(m *value.Map) (entryParts, error) {
	kt, vt, ok := mapTypes(present(x.targetType()))
	if !ok {
		return entryParts{}, ErrBadOp
	}
	k, err := x.key(kt)
	if err != nil {
		return entryParts{}, err
	}
	if slices.ContainsFunc(m.Keys, func(o value.Value) bool { return sameValue(o, k) }) {
		return entryParts{}, ErrKeyExists
	}
	fr := x.frameAt(len(x.j.cur))
	if dm, isDep := present(x.targetType()).Base().(*types.DepMapType); isDep {
		fr = fr.bind(dm.Binder, k) // the new key's binder (log-2026-09-29 M4 B7-r3)
	}
	x.a.outer = fr.outer()
	v, err := x.typed(x.op.Value, x.itemType(vt, fr))
	if err == nil {
		err = x.readableItem(vt, fr, v)
	}
	if err != nil {
		return entryParts{}, err
	}
	grown := &value.Map{T: m.T, Keys: slices.Concat(m.Keys, []value.Value{k}), Vals: slices.Concat(m.Vals, []value.Value{v}), P: m.P}
	x.a.pin(v, vt, fr.item(grown, len(m.Keys)))
	return entryParts{seg: keySeg(k, kt), key: k, v: v, grown: grown, fr: &fr, kt: kt, t: vt}, nil
}

func (x *opCtx) addMapEntry(m *value.Map) error {
	e, err := x.newMapEntry(m)
	if err != nil {
		return err
	}
	if e.key, err = x.jsonKey(m, e.key); err != nil {
		return err
	}
	grown, count := e.grown.(*value.Map), len(m.Keys)
	grown.Keys[count] = e.key
	wkey, err := wireKey(e.key)
	if err != nil && x.j.last().mode == ModeJSON {
		return &ValueError{Expected: e.key.Type().String(), Got: e.key.CanonText(), Detail: err.Error()}
	}
	x.addInverse(e.seg)
	return x.insertItem(newItem{
		v: e.v, grown: grown, key: wkey, at: count, count: count, fr: e.fr, t: e.t,
		text: func() (string, error) { return x.a.mapItemText(e.key, e.v, e.kt, e.t, e.around()) },
	})
}

// jsonKey is k, a new key of m, as a JSON source writes it: a symbol as what it names in its
// record's branch (DEP-02); a key m holds under that name is ErrKeyExists (E3).
func (x *opCtx) jsonKey(m *value.Map, k value.Value) (value.Value, error) {
	if _, isSymbol := k.(*value.Symbol); !isSymbol || x.j.last().mode != ModeJSON {
		return k, nil
	}
	rk, err := x.frameAt(len(x.j.cur)).symbolsIn(k, nil, nil)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(m.Keys, func(o value.Value) bool { return sameValue(o, rk) }) {
		return nil, ErrKeyExists
	}
	return rk, nil
}

// sibling is the collection holding the path's target and the target's position there.
func (x *opCtx) sibling() (value.Value, int, bool) { return siblingOf(x.res) }

// siblingOf is the collection holding res's target and the target's position there.
func siblingOf(res resolution) (value.Value, int, bool) {
	n := len(res.Steps)
	if n == 0 {
		return nil, 0, false
	}
	parent := res.parent(n - 1)
	switch parent.(type) {
	case *value.List, *value.Map, *value.Table:
		return parent, position(parent, res.Target), true
	}
	return nil, 0, false
}

// stableTable reports a target that is an entry of a stable table (API.md E4).
func (x *opCtx) stableTable() bool { return stableIn(x.res) }

// stableIn reports res's target an entry of a stable table (API.md E4).
func stableIn(res resolution) bool {
	n := len(res.Steps)
	if n == 0 {
		return false
	}
	tt, ok := baseOf(res.Steps[n-1].Container).(*types.TableType)
	return ok && tt.Stable
}

// lockedKey reports a target that is an entry of a stable table whose id the lock holds or the
// request locks, or any under an edit layer (API.md E4, LOCK.md 6.1): one only pending is neither.
func (x *opCtx) lockedKey() bool { return x.a.snap.lockedIn(x.res, x.a.env.EditLayer, x.a.locked) }

// lockedIn is lockedKey of res under editLayer, the request having locked held.
func (s *Snapshot) lockedIn(res resolution, editLayer string, held []Locked) bool {
	rec, ok := res.Target.(*value.Record)
	if !stableIn(res) || !ok || rec.Ident == nil || len(res.Steps) != 1 || editLayer != "" {
		return stableIn(res)
	}
	id := Locked{Name: res.root.lockName(), Key: rec.Ident.Key.Text()}
	return slices.Contains(held, id) || s.a.LockHolds(build.LockID{Name: id.Name, Key: id.Key})
}

// siblingCount is how many elements or entries a collection holds.
func siblingCount(c value.Value) int {
	switch x := c.(type) {
	case *value.List:
		return len(x.Elems)
	case *value.Map:
		return len(x.Keys)
	case *value.Table:
		return len(x.Entries)
	}
	return 0
}

// parentPath is the canonical path of the collection holding the target.
func (x *opCtx) parentPath() string {
	p, _ := Parse(x.res.Canonical)
	p.Segs = p.Segs[:len(p.Segs)-1]
	return p.String()
}
