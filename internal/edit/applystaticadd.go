package edit

import (
	"slices"

	"github.com/fantasim/canonlang/internal/format"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// addSource adds an entry, as addTableEntry does: its own file placed by the op's literal when
// the table's entries get files (N1, N2), else at the end of its literal. Its inverse is a
// Remove, or in a stable table a Retire of its new id (API.md E3, E23).
func addSource(t *srcTable, _ Path) error {
	stated := func(key string) bool {
		return slices.ContainsFunc(t.entries, func(it item) bool { return statedKey(it.node) == key })
	}
	put := t.x.newEntryFile
	if !t.filed {
		put = t.appendEntry
	}
	return addStated(t.x, t.tt, stated, put, false)
}

// appendEntry writes rec, a new entry keyed kv, at the end of the table's literal (N1).
func (t *srcTable) appendEntry(rec *value.Record, kv value.Value) error {
	text, err := t.x.a.entryText(kv.CanonText(), rec, false)
	if err != nil {
		return err
	}
	t.x.w.addCanon(t.x.res.root.obj.File().Src.Path, t.x.res.root.pkg.Path,
		[]format.Change{{Kind: format.Insert, List: t.lit.First(), At: len(t.lit.Items), Text: text}})
	return nil
}

// addStated adds an entry to tt, the table x's root states, whose stated keys stated reports,
// and has put write it, keyed by its key value (N1, N2), its value typed for a JSON source for
// jsonDest. Its inverse is a Remove, or in a stable table a Retire of its new id (API.md E3, E23).
func addStated(x *opCtx, tt *types.TableType, stated func(string) bool, put func(*value.Record, value.Value) error, jsonDest bool) error {
	kv, err := x.key(types.StringType)
	if err != nil {
		return err
	}
	key := kv.CanonText()
	if err := x.tableKey(key, true); err != nil {
		return err
	}
	if stated(key) {
		return ErrKeyExists
	}
	v, err := entryValue(x, tt.Elem, jsonDest)
	if err != nil {
		return err
	}
	rec, isRec := v.(*value.Record)
	if !isRec {
		return ErrBadOp
	}
	rec.Ident = &value.Identity{Key: value.Key{S: key}}
	path := childPath(x.res.root.qualified(), entrySeg(rec.Ident.Key))
	if tt.Stable {
		x.inverse(Operation{Kind: OpRetire, Path: path}) // its locked id is never removed (API.md E4, E23)
		x.w.locked = append(x.w.locked, Locked{Name: x.res.root.lockName(), Key: key})
		x.a.held[path] = true
	} else {
		x.inverse(Operation{Kind: OpRemove, Path: path})
	}
	return put(rec, kv)
}

// entryValue is the op's value typed as an entry of type ty (V1), printed as a Canon literal too
// unless it is bound for a JSON source (M7).
func entryValue(x *opCtx, ty types.Type, jsonDest bool) (value.Value, error) {
	if jsonDest {
		return typedValue(x, x.op.Value, ty, nil)
	}
	v, _, err := typedText(x, x.op.Value, ty, nil)
	return v, err
}

// retireSource retires an entry of a stable table: `retired ` before its key (API.md N7). It has
// no inverse (E4); an entry already retired stays as it is.
func retireSource(t *srcTable, p Path) error {
	if err := t.entry(p); err != nil {
		return err
	}
	switch {
	case !t.tt.Stable:
		return ErrBadOp
	case retiredItem(t.node().node):
		return nil
	}
	t.x.w.locked = append(t.x.w.locked, Locked{Name: t.x.res.root.lockName(), Key: t.key})
	t.write(format.Change{Kind: format.Retire, Node: t.node().node})
	return nil
}

// setRootSource writes the whole of a root with no value that is no table: its initializer
// replaced by the op's value; its inverse sets the old text back (rootBack).
func setRootSource(x *opCtx, cause error) error {
	let := x.res.root.obj.Decl().(*syntax.LetDecl)
	f, ty := x.res.root.obj.File(), x.res.root.obj.Type()
	if err := rootBack(x, item{let.Value, f}, ty, cause); err != nil {
		return err
	}
	_, text, err := typedText(x, x.op.Value, ty, nil)
	if err != nil {
		return err
	}
	x.w.addCanon(f.Src.Path, x.res.root.pkg.Path, []format.Change{{Kind: format.Replace, Node: let.Value, Text: text}})
	return nil
}

// rootBack records the inverse of rewriting it, a root's initializer of type ty: a Set of its old text,
// which must be a literal, else cause (API.md E19, E23); none in a Draft, which has no Undo (V13; DECISIONS 474).
func rootBack(x *opCtx, it item, ty types.Type, cause error) error {
	if x.a.draft {
		return nil
	}
	old, ok := literalText(x, it, ty, nil)
	if !ok {
		return cause
	}
	x.inverse(Operation{Kind: OpSet, Path: x.res.Canonical, Value: old})
	return nil
}
