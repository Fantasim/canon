package edit

import (
	"path"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/jsonsrc"
	"github.com/fantasim/canonlang/internal/load"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// dirTable is a root table with no value (R6) read from its JSON files alone (API.md E19; DECISIONS
// 508, 562): a load.dir's walk, one entry per file (WIRE.md 6.5), or one file, an entry per member
// (member), each at the `at:` path (6.3); pos is the entry an operation names, -1 for none.
type dirTable struct {
	x      *opCtx
	files  []load.File
	keys   []string // each entry's key, in order: its file's stem, or its member's key
	steps  []atStep
	member bool
	tt     *types.TableType
	cause  error // the root's refusal, kept by what the files cannot decide
	pos    int
	key    string
}

// dirOps apply, from its files, the operations on a load.dir table with no value that only remove
// or rewrite source, by kind and path depth (API.md E19; DECISIONS 309).
var dirOps = map[sourceShape]func(*dirTable, Path) error{
	{OpRemove, 1}: removeDir, {OpSet, 1}: setEntryDir, {OpSet, stableDepth}: setFieldDir,
	{OpReset, stableDepth}: resetDir, {OpAddEntry, 0}: addDir, {OpMove, 1}: moveDir,
	{OpRetire, 1}: retireDir,
}

// dirSource plans x's operation on its root, a table of type tt with no value a load.dir reads;
// false for any other initializer. An operation dirOps lacks, entries declared beside (W2), a walk
// the loader refuses, or an `at:` path with a `*` keeps the root's refusal, cause.
func dirSource(x *opCtx, tt *types.TableType, p Path, cause error) (bool, error) {
	e, isDir := dirLoad(x.res.root)
	if !isDir {
		return false, nil
	}
	h, known := dirOps[sourceShape{x.op.Kind, len(p.Segs)}]
	files := dirFiles(x.a.overlay(), x.a.snap, x.res.root, e)
	steps, plain := plainAt(e)
	if !known || files == nil || !plain || len(x.a.snap.entryDecls(x.res.root)) > 0 {
		return true, cause
	}
	return true, h(&dirTable{x: x, files: files, keys: stems(files), steps: steps, tt: tt, cause: cause, pos: -1}, p)
}

// dirLoad is the load.dir of a literal glob r's let is initialized with, false for any other
// initializer.
func dirLoad(r rootRef) (*syntax.LoadExpr, bool) {
	e, isLoad := syntax.Unparen(initializer(r.obj.Decl())).(*syntax.LoadExpr)
	if !isLoad {
		return nil, false
	}
	_, _, isDir := load.DirGlob(e)
	return e, isDir
}

// dirFiles are the JSON files the load.dir e of root r matches on fsys, in path order, by the
// loader's own walk (WIRE.md 6.5); nil when the loader refuses their formats.
func dirFiles(fsys project.FS, s *Snapshot, r rootRef, e *syntax.LoadExpr) []load.File {
	return load.JSONFiles(fsys, s.a.Layout(), path.Dir(r.obj.File().Src.Path), e, diag.NewBag(nil, ""))
}

// statedDirType is the record type of the entry at path when the base's JSON files state it, a
// load.dir's walk or a single file, read from the files alone for a root with no value: an entry
// the before state of a repair holds (API.md E19, E23).
func (a *applier) statedDirType(at string) (types.Type, bool) {
	p, err := Parse(at)
	if err != nil || len(p.Segs) != 1 {
		return nil, false
	}
	root, err := a.base.lookup(p)
	key, isKey := entrySegKey(p.Segs[0])
	if err != nil || !isKey || root.enum != nil {
		return nil, false
	}
	tt, isTable := root.obj.Type().Base().(*types.TableType)
	keys, isLoad := a.statedKeys(root)
	if !isTable || !isLoad {
		return nil, false
	}
	return tt.Elem, slices.Contains(keys, key)
}

// entry names the entry p's first segment keys, the path then the entry's: the file of that stem
// (WIRE.md 6.5) or member of that key; ErrNoPath for none, the root's refusal when two files state
// it (E3102), NotEditable `format` for a file no edit writes (API.md 7.2), as the valued path.
func (t *dirTable) entry(p Path) error {
	key, isKey := entrySegKey(p.Segs[0])
	if !isKey {
		return t.cause
	}
	var at []int
	for i, k := range t.keys {
		if k == key {
			at = append(at, i)
		}
	}
	switch {
	case len(at) == 0:
		return &PathError{Seg: 0, Err: ErrNoPath}
	case len(at) > 1:
		return t.cause
	}
	t.pos, t.key = at[0], key
	t.x.res.Canonical = childPath(t.x.res.root.qualified(), entrySeg(value.Key{S: key}))
	return unwrittenFile(t.display())
}

// field is the field p's second segment names, as entry has named the entry: the root's refusal
// when its wire form is no plain member of the entry's object (WIRE.md 5.5, 5.6, 5.14) or its
// type or value needs the evaluated record (an input, a computed type, a driver, E15).
func (t *dirTable) field(p Path) (*types.Field, error) {
	if err := t.entry(p); err != nil {
		return nil, err
	}
	fields := fieldsOf(t.tt.Elem)
	i := fieldIndex(fields, p.Segs[1].Name)
	if p.Segs[1].Kind != SegField || i < 0 {
		return nil, &PathError{Seg: 1, Err: ErrNoPath}
	}
	f := fields[i]
	if f.Input != nil || f.Inline || f.Pairs != nil || len(f.WirePath) != 1 || computed(f.Type) || drives(fields, i) {
		return nil, t.cause
	}
	return f, nil
}

// display is the named entry's file, a single file's whatever the entry.
func (t *dirTable) display() string {
	if t.member {
		return t.files[0].Display
	}
	return t.files[t.pos].Display
}

// raw is the named entry's file as edited so far, as its nodes' spans read it (parsedText).
func (t *dirTable) raw() ([]byte, error) {
	return t.x.a.parsedText(t.display())
}

// doc is the named entry's object and the bytes it is read from: the root's refusal when its
// file does not parse, its value then not being computed (DECISIONS 485), or states no object
// for it at its `at:` path (562).
func (t *dirTable) doc() (*jsonsrc.Node, []byte, error) {
	raw, err := t.raw()
	if err != nil {
		return nil, nil, err
	}
	n := t.node()
	if n == nil || n.Kind != jsonsrc.Object {
		return nil, nil, t.cause
	}
	return n, raw, nil
}

// write adds the edits d made to the named entry's file, read from raw, with the numbers the
// file states (M9).
func (t *dirTable) write(d *jsonDiff, raw []byte) {
	t.noteNumbers(raw)
	t.x.w.addJSON(t.display(), t.x.res.root.pkg.Path, d.out)
}

// removeDir deletes the entry's file, whatever it holds, E4 judged first (API.md N6; DECISIONS 309);
// data beside its `at:` object is `format` (7.2). Its inverse adds the entry back, retired again
// when it was (E23); one N4 could not place refuses it, unless held in error (DECISIONS 562).
func removeDir(t *dirTable, p Path) error {
	if err := t.entry(p); err != nil {
		return err
	}
	if err := t.besideData(); err != nil {
		return err
	}
	if heldID(t.x, t.tt, t.key) {
		return ErrStableKey
	}
	carried, err := t.addBack(false)
	if err == nil && carried {
		err = unplaced(t.x.res.root, t.key)
	}
	if err != nil {
		return err
	}
	return t.x.removeFile(t.display(), packageDir(t.x.res.root.pkg))
}

// setEntryDir writes the whole entry, a file that parses and is not retired; its inverse sets
// the old bytes back (API.md E5, E23).
func setEntryDir(t *dirTable, p Path) error {
	if err := t.entry(p); err != nil {
		return err
	}
	doc, raw, err := t.doc()
	if err != nil {
		return err
	}
	switch i, mark, err := retiredAt(doc); {
	case err != nil:
		return err
	case i >= 0 && !unretired(doc.Members[i].Value, mark.Value):
		return t.cause // a retired entry, which a Set does not bring back (E4)
	}
	v, err := typedValue(t.x, t.x.op.Value, t.tt.Elem, nil)
	if err != nil {
		return err
	}
	rec, isRec := v.(*value.Record)
	if !isRec {
		return ErrBadOp
	}
	node, err := t.x.a.wireNode(rec, nil)
	if err != nil {
		return err
	}
	if _, err := t.x.carryBack(Operation{Kind: OpSet, Path: t.x.res.Canonical}, t.old(raw, doc), t.tt.Elem, nil); err != nil {
		return err
	}
	d := &jsonDiff{a: t.x.a}
	d.setNode(doc, node) // a `"$retired": false` goes with the old object (DECISIONS 562)
	t.write(d, raw)
	lockPending(t.x, t.tt, t.key)
	return nil
}

// setFieldDir writes a field of the entry's object, replaced or inserted in declaration order
// (FORMATTER.md 14.2), a default explicitly (E19). Its inverse sets the old member back, resets
// it, or for a required field the entry lacked sets the whole old entry (API.md E23; DECISIONS 257).
func setFieldDir(t *dirTable, p Path) error {
	f, err := t.field(p)
	if err != nil {
		return err
	}
	doc, raw, err := t.doc()
	if err != nil {
		return err
	}
	v, err := typedValue(t.x, t.x.op.Value, f.Type, f)
	if err != nil {
		return err
	}
	node, err := t.x.a.wireNode(v, f)
	if err != nil {
		return err
	}
	fp, d := childPath(t.x.res.Canonical, Seg{Kind: SegField, Name: f.Name}), &jsonDiff{a: t.x.a}
	switch i := objMember(doc, f.Wire); {
	case i >= 0:
		m := doc.Members[i]
		_, err = t.x.carryBack(Operation{Kind: OpSet, Path: fp}, t.old(raw, m.Value), f.Type, f)
		d.setNode(m.Value, node)
	case hasDefault(f):
		t.x.inverse(Operation{Kind: OpReset, Path: fp})
		d.insert(doc, jsonsrc.Place(doc, memberKeys(t.tt.Elem), f.Wire), f.Wire, node)
	default:
		var old oldValue
		if old, _, err = t.oldEntry(); err == nil {
			_, err = t.x.carryBack(Operation{Kind: OpSet, Path: t.x.res.Canonical}, old, t.tt.Elem, nil)
		}
		d.insert(doc, jsonsrc.Place(doc, memberKeys(t.tt.Elem), f.Wire), f.Wire, node)
	}
	if err != nil {
		return err
	}
	t.write(d, raw)
	lockPending(t.x, t.tt, t.key)
	return nil
}

// resetDir removes a field that has a default from the entry's object (API.md E2, E8); its
// inverse sets its old member back.
func resetDir(t *dirTable, p Path) error {
	f, err := t.field(p)
	switch {
	case err != nil:
		return err
	case !hasDefault(f):
		return ErrBadOp
	}
	doc, raw, err := t.doc()
	if err != nil {
		return err
	}
	i := objMember(doc, f.Wire)
	if i < 0 {
		return nil
	}
	m := doc.Members[i]
	if _, err := t.x.carryBack(Operation{Kind: OpSet, Path: childPath(t.x.res.Canonical, Seg{Kind: SegField, Name: f.Name})}, t.old(raw, m.Value), f.Type, f); err != nil {
		return err
	}
	d := &jsonDiff{a: t.x.a}
	d.remove(m.Value, int(m.KeySpan.Start))
	t.write(d, raw)
	lockPending(t.x, t.tt, t.key)
	return nil
}

// moveDir moves no entry: file paths order a load.dir's entries (API.md E9, N1), as moveOp judges
// them, its position checked first.
func moveDir(t *dirTable, p Path) error {
	moves, err := t.moving(p)
	if err != nil || !moves {
		return err
	}
	return &NotEditableError{Reason: ReasonOrder}
}

// moving names the entry p's first segment keys and judges the Move's position among the
// entries, as moveOp does: false when the entry stays where it is.
func (t *dirTable) moving(p Path) (bool, error) {
	if err := t.entry(p); err != nil {
		return false, err
	}
	switch to := t.x.op.Index; {
	case to < 0:
		return false, &PathError{Seg: 1, Err: ErrBadPath}
	case to >= len(t.keys):
		return false, &PathError{Seg: 1, Err: ErrNoPath}
	}
	return t.x.op.Index != t.pos, nil
}

// retireDir retires an entry of a stable table: `"$retired": true` as its object's first key,
// which replaces a `"$retired": false` (API.md E10; DECISIONS 562); an entry already retired stays
// as it is, and the inverse is none (E4).
func retireDir(t *dirTable, p Path) error {
	if err := t.entry(p); err != nil {
		return err
	}
	if !t.tt.Stable {
		return ErrBadOp
	}
	doc, raw, err := t.doc()
	if err != nil {
		return err
	}
	i, mark, err := retiredAt(doc)
	switch {
	case err != nil:
		return err
	case i < 0 || unretired(doc.Members[i].Value, mark.Value):
	case sameNode(doc.Members[i].Value, mark.Value):
		return nil
	default:
		return t.cause // a `$retired` neither true nor false, which no Retire rewrites
	}
	t.x.w.locked = append(t.x.w.locked, Locked{Name: t.x.res.root.lockName(), Key: t.key})
	t.write(retiring(t.x.a, doc, i, mark), raw)
	return nil
}

// addDir adds an entry in a file of its own, as a load.dir element always is (API.md N1, N4).
func addDir(t *dirTable, _ Path) error {
	return addStated(t.x, t.tt, t.stated, t.x.newEntryFile, true)
}

// stemOf is the key a load.dir file gives its table entry: its name without its last extension
// (WIRE.md 6.5).
func stemOf(display string) string {
	base := path.Base(display)
	return strings.TrimSuffix(base, path.Ext(base))
}

// memberKeys are the wire keys of the fields of record type rt that write one member each, in
// declaration order.
func memberKeys(rt types.Type) []string {
	var out []string
	for _, f := range fieldsOf(rt) {
		if f.Input == nil && !f.Inline && f.Pairs == nil && len(f.WirePath) == 1 {
			out = append(out, f.Wire)
		}
	}
	return out
}
