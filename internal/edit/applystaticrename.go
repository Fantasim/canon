package edit

import (
	"path"
	"slices"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// statedRename is a Rename planned from the sources of a root table with no value (API.md E19;
// DECISIONS 697): the entry's old key, every key the sources state, the root's .canon items (nil
// for a JSON source) and its refusal, kept by what the sources cannot decide.
type statedRename struct {
	x     *opCtx
	tt    *types.TableType
	from  string
	keys  []string
	items []item
	cause error
}

// renameSource renames the named entry of a .canon literal table with no value: the key of its
// item or `entry` line and every reference R7 lists, the root's own read from its items; its file
// keeps its name (API.md E11, E19, L7; DECISIONS 697).
func renameSource(t *srcTable, p Path) error {
	if err := t.entry(p); err != nil {
		return err
	}
	keys := make([]string, len(t.entries))
	for i, it := range t.entries {
		keys[i] = statedKey(it.node)
	}
	n := t.node()
	sr := statedRename{x: t.x, tt: t.tt, from: t.key, keys: keys, items: t.entries, cause: t.cause}
	return sr.rename(func(r *renaming) error {
		switch e := n.node.(type) {
		case *syntax.EntryItem:
			return r.replace(n.file, e.Key, r.to.CanonText(), true)
		case *syntax.EntryDecl:
			text, err := entryKeyText(r.to)
			if err != nil {
				return err
			}
			if err := r.replace(n.file, e.Key, text, false); err != nil {
				return err
			}
			return t.placedByKey(r, n.file.Src.Path)
		}
		return t.cause
	})
}

// placedByKey moves the named entry's own file, at file, with its key when its let's @files template
// reads only `{id}` and the old key places it there, as on the valued path; under any other template
// the file keeps its name (API.md E11, E19, L7; DECISIONS 649, 697).
func (t *srcTable) placedByKey(r *renaming, file string) error {
	x := t.x
	let, isLet := x.res.root.obj.Decl().(*syntax.LetDecl)
	if !isLet {
		return nil
	}
	tpl, has := x.a.snap.fileTemplate(let)
	if _, method := tpl.methods[pseudoID]; !has || method || !keyOnly(tpl.text) {
		return nil
	}
	dir := packageDir(x.res.root.pkg)
	oldRel, err := x.expand(tpl, nil, r.from)
	switch {
	case unplaced(err):
		return nil
	case err != nil:
		return err
	case path.Join(dir, oldRel) != file:
		return nil
	}
	newRel, err := x.expand(tpl, nil, r.to)
	if err != nil {
		return err
	}
	return r.move(file, path.Join(dir, newRel), dir)
}

// renameMemberSource renames the named member of a single-file JSON table with no value, as
// renameSource does: the member's name, at its place (API.md E11, E19; FORMATTER.md 14.2).
func renameMemberSource(t *dirTable, p Path) error {
	if err := t.entry(p); err != nil {
		return err
	}
	sr := statedRename{x: t.x, tt: t.tt, from: t.key, keys: t.keys, cause: t.cause}
	return sr.rename(func(r *renaming) error {
		n := t.node()
		if n == nil {
			return t.cause
		}
		return r.renameMember(t.display(), n)
	})
}

// rename plans the rename to the operation's key, judged as on the valued path (E4, E13, then the
// key), then lists the refs (statedRefs), writes the key by key and each ref's token, and moves
// the keyed-list elements a ref keys; its inverse renames the entry back (API.md E11-E13, E23).
func (sr statedRename) rename(key func(*renaming) error) error {
	x := sr.x
	if x.tableKey(sr.from, sr.items != nil) != nil {
		return sr.cause // a key the load refuses is in no table, and no op writes it back (E22; DECISIONS 591)
	}
	if heldID(x, sr.tt, sr.from) {
		return ErrStableKey
	}
	k, err := x.key(types.StringType)
	if err != nil {
		return err
	}
	to := k.CanonText()
	if err := x.tableKey(to, sr.items != nil); err != nil {
		return err
	}
	switch {
	case to == sr.from:
		return nil
	case slices.Contains(sr.keys, to):
		return ErrKeyExists
	}
	refs, moved, err := x.statedRefs(sr.from, sr.tt, sr.items, sr.cause)
	if err != nil {
		return err
	}
	old := &value.Str{V: sr.from, T: types.StringType}
	renamed := childPath(x.res.root.qualified(), entrySeg(value.Key{S: to}))
	if err := x.renameBack(nil, old, renamed, false); err != nil {
		return err
	}
	x.w.rekey = append(x.w.rekey, pathMove{from: x.res.Canonical, to: renamed})
	r := newRenaming(x, renamed, old, k)
	if err := key(r); err != nil {
		return err
	}
	for _, ref := range refs {
		if err := r.rewrite(ref); err != nil {
			return err
		}
	}
	if err := r.cascade(moved); err != nil {
		return err
	}
	r.noteStrings()
	r.flush()
	return nil
}
