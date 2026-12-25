package edit

import (
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// sourceLit is v, at a position of declared type pos read in fr, as the literal Undo carries (API.md E23, M7):
// Source, single-line (E26), the tokens at writes for it as written; FromJSON of its wire, in
// scope's rules, when a JSON source states it with a decoded symbol (M4 B7-r, B10-r2).
func (a *applier) sourceLit(v value.Value, pos types.Type, fr depFrame, scope *types.Field, at stated) (Lit, error) {
	return a.notedLit(v, pos, fr, scope, a.noteSpellings(v, at))
}

// notedLit is sourceLit with the tokens notes spells as written.
func (a *applier) notedLit(v value.Value, pos types.Type, fr depFrame, scope *types.Field, notes spellings) (Lit, error) {
	fr.a = a
	a.pin(v, pos, fr)
	raw, ok, err := a.readWire(v, scope)
	switch {
	case err != nil:
		return nil, err
	case ok:
		return FromJSON(raw), nil
	}
	p := &canonPrinter{a: a, notes: notes, at: pos, around: fr}
	p.value(v)
	if p.err != nil {
		return nil, p.err
	}
	a.beside = a.beside || p.beside
	text := flatText(p.b.String())
	if p.unread != nil && a.unread == nil {
		a.unread = &ValueError{Expected: p.unread.String(), Got: text, Detail: detailOtherBranch}
	}
	return Source(text), nil
}

// resetUndoes reports a Reset of the path editable: an edit layer's Reset of a field of an entry
// only the layer has is not (resetRow), so its inverse is a Set.
func (x *opCtx) resetUndoes() bool {
	return x.a.env.EditLayer == "" || x.a.judgeOp(x.res, OpReset).reason() == ReasonNone
}

// undoSet is the inverse of a Set or Reset of the path (E23): a Set of the field the edit layer's
// literal leaves out (layerAbsent); Reset when the field was left to its default and a Reset can
// edit it; else Set to the old value. A Draft builds none, so none refuses it (V13; DECISIONS 474).
func (x *opCtx) undoSet() error {
	if x.a.draft {
		return nil
	}
	if k, ok := x.layerAbsent(); ok && x.undoAt(k) == nil {
		return nil
	}
	if rec, f, ok := x.field(); ok && !rec.Set[f.Index] && x.j.last().state == stAbsent && hasDefault(f) && x.resetUndoes() {
		x.inverse(Operation{Kind: OpReset, Path: x.res.Canonical})
		return nil
	}
	path, v, k := x.res.Canonical, x.res.Target, len(x.res.Steps)
	if x.inWhole(k) {
		k--
		path, v = x.pathAt(k), x.valueAt(k) // an element of a bits list, which keeps no order: the list (WIRE.md 5.3)
	}
	scope, notes := x.scopeAt(k, true), x.a.noteSpellings(v, x.statedAt(k))
	pos := x.declaredAt(k)
	lit, err := x.a.notedLit(v, pos, x.frameAt(k), scope, notes)
	if err != nil {
		return err
	}
	if x.lockHeld(v, k) {
		lit = heldValue{old: v, pos: pos, scope: scope, lit: lit, notes: notes} // the edit's lock facts are kept (E23)
	}
	x.inverse(Operation{Kind: OpSet, Path: path, Value: lit})
	return nil
}

// layerAbsent is the cursor of the field the edit layer's literal leaves out on the path, nearest
// the root: its Set to the value it had, its default, leaves it out again (E6), where a Reset would
// write the value without the layer (API.md W11, E22; DECISIONS 462).
func (x *opCtx) layerAbsent() (int, bool) {
	if x.a.env.EditLayer == "" || !x.inAmendment() {
		return 0, false
	}
	for k := 1; k < len(x.j.cur); k++ {
		if prev := x.j.cur[k-1]; x.j.cur[k].state == stAbsent && prev.state == stTree && prev.layer == x.a.env.EditLayer {
			return k, true
		}
	}
	return 0, false
}

// undoAt is the inverse Set of the value at cursor k as it was (E23).
func (x *opCtx) undoAt(k int) error {
	return x.setBack(x.pathAt(k), x.valueAt(k), k, stated{})
}

// setBack records the inverse Set of path to v, the value at cursor k, its tokens at written as they
// were (E23); none in a Draft, which builds no Undo (V13; DECISIONS 474).
func (x *opCtx) setBack(path string, v value.Value, k int, at stated) error {
	if x.a.draft {
		return nil
	}
	lit, err := x.a.sourceLit(v, x.declaredAt(k), x.frameAt(k), x.scopeAt(k, true), at)
	if err != nil {
		return err
	}
	x.inverse(Operation{Kind: OpSet, Path: path, Value: lit})
	return nil
}

// statedAt is the .canon literal stating the value at cursor k, zero when none does: only tokens
// written there are carried as written (DECISIONS 337).
func (x *opCtx) statedAt(k int) stated {
	if k >= len(x.j.cur) {
		return stated{}
	}
	return statedBy(x.j.cur[k])
}

// lockHeld reports v, at step k of the path, a root stable table or one of its entries, whose
// write back keeps the edit's lock facts (API.md E23).
func (x *opCtx) lockHeld(v value.Value, k int) bool {
	switch v.(type) {
	case *value.Table:
		return k == 0 && stableTable(v.Type())
	case *value.Record:
		return k == 1 && x.stableTable()
	}
	return false
}

// inverse records an operation that undoes part of this one (E22).
func (x *opCtx) inverse(op Operation) {
	x.w.undo = append(x.w.undo, op)
}

// addInverse is the inverse of adding item seg to the target collection (E23): Remove of the
// item, or Reset of the collection when its default supplied it, which the operation wrote
// (W8), so Undo leaves it absent again (E22; log-2026-09-29 M4 B7-r4).
func (x *opCtx) addInverse(seg Seg) {
	if _, f, ok := x.field(); ok && hasDefault(f) && x.j.last().state == stAbsent {
		x.inverse(Operation{Kind: OpReset, Path: x.res.Canonical})
		return
	}
	x.inverse(Operation{Kind: OpRemove, Path: childPath(x.res.Canonical, seg)})
}

// wholeInverse is the inverse of adding an item to a collection its JSON source writes whole,
// which keeps no position: Set of the collection as it was (E23; WIRE.md 5.3).
func (x *opCtx) wholeInverse() error {
	if x.a.draft {
		return nil // no Undo (V13; DECISIONS 474)
	}
	k := len(x.res.Steps)
	lit, err := x.a.sourceLit(x.res.Target, x.declaredAt(k), x.frameAt(k), x.scopeAt(k, true), x.statedAt(k))
	if err != nil {
		return err
	}
	x.w.undo = []Operation{{Kind: OpSet, Path: x.res.Canonical, Value: lit}}
	return nil
}

// keyLit is a key value as an operation's key: an integer as IntKey, any other as the path key
// of its canonical text (API.md E25, P1, P2).
func keyLit(k value.Value) Lit {
	switch x := k.(type) {
	case *value.Int:
		return IntKey(x.V)
	case *value.Ref:
		if x.Key.IsInt {
			return IntKey(x.Key.I)
		}
		return PathKey(x.Key.S)
	case *value.Str:
		return PathKey(x.V)
	}
	return PathKey(k.CanonText())
}

// keyBack is k, a map key of type kt an inverse gives back, as keyLit; beside a literal of its text a word (API.md E25), which
// a name in scope would refuse, so the Undo is replayed.
func (a *applier) keyBack(k value.Value, kt types.Type) Lit {
	if !literalKey(k, kt) {
		return keyLit(k)
	}
	a.beside = true
	if text, ok := syntax.ValueText(k.CanonText()); ok {
		return Source(text)
	}
	return keyLit(k)
}

// entryKeyLit is a table entry's key as an operation's key.
func entryKeyLit(k value.Key) Lit {
	if k.IsInt {
		return IntKey(k.I)
	}
	return PathKey(k.S)
}

// childPath is the canonical path of the child seg of the value at path.
func childPath(path string, seg Seg) string {
	p := Path{Segs: []Seg{seg}}
	return path + p.String()
}

// indexSeg is `[n]`.
func indexSeg(n int) Seg {
	return intSeg(int64(n))
}
