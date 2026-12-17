package edit

import (
	"errors"
	"path"
	"slices"

	"github.com/fantasim/canonlang/internal/jsonsrc"
	"github.com/fantasim/canonlang/internal/load"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/views/shape"
)

// fileOps apply, from its file, the operations on a table with no value that a single-file JSON
// load reads, by kind and path depth: each entry is a member of the object at the load's `at:`
// path (API.md E19; DECISIONS 562).
var fileOps = map[sourceShape]func(*dirTable, Path) error{
	{OpRemove, 1}: removeMember, {OpSet, 1}: setEntryDir, {OpSet, stableDepth}: setFieldDir,
	{OpReset, stableDepth}: resetDir, {OpAddEntry, 0}: addMember, {OpMove, 1}: moveMember,
	{OpRetire, 1}: retireDir, {OpRename, 1}: renameMemberSource,
}

// fileSource plans x's operation on its root, a table of type tt with no value a single-file JSON
// load reads; false for any other initializer. An operation fileOps lacks, entries declared beside
// (W2), or a file that does not parse or states no object keeps the root's refusal (DECISIONS 485).
func fileSource(x *opCtx, tt *types.TableType, p Path, cause error) (bool, error) {
	e, isFile := x.a.snap.fileLoad(x.res.root)
	if !isFile {
		return false, nil
	}
	h, known := fileOps[sourceShape{x.op.Kind, len(p.Segs)}]
	if !known || len(x.a.snap.entryDecls(x.res.root)) > 0 {
		return true, cause
	}
	display, steps, err := loadedFile(x, e, cause)
	if err != nil {
		return true, err
	}
	t := &dirTable{x: x, files: []load.File{{Display: display}}, steps: steps, member: true, tt: tt, cause: cause, pos: -1}
	keys, isObject := objectKeys(t.holder())
	if !isObject {
		return true, cause
	}
	t.keys = keys
	return true, h(t, p)
}

// fileLoad is the single-file JSON load r's let is initialized with, false for any other
// initializer.
func (s *Snapshot) fileLoad(r rootRef) (*syntax.LoadExpr, bool) {
	e, isLoad := syntax.Unparen(initializer(r.obj.Decl())).(*syntax.LoadExpr)
	return e, isLoad && e.Method == nil && shape.SourceForm(s.info, e) == shape.FormJSON
}

// singleFile is the file the single-file load e of r reads on fsys, by the loader's own resolution
// (API.md S3); false for none, or a link leaving the project's roots (WIRE.md 6.5). A file system
// that resolves no links states each file at its own real path.
func singleFile(fsys project.FS, s *Snapshot, r rootRef, e *syntax.LoadExpr) (load.File, bool) {
	named, ok := load.Names(fsys, s.a.Layout(), path.Dir(r.obj.File().Src.Path), e)
	if !ok || len(named.Files) != 1 {
		return load.File{}, false
	}
	f := named.Files[0]
	if _, inside := load.Inside(fsys, s.a.Layout(), f.Abs); inside {
		return f, true
	}
	_, err := project.EvalSymlinks(fsys, f.Abs) // load.Inside takes ErrNoLinks for a dead link: the load bug
	return f, errors.Is(err, project.ErrNoLinks)
}

// loadedFile is the JSON file x's root's single-file load e reads, and its `at:` steps; cause for a
// `*` or a file the loader does not read.
func loadedFile(x *opCtx, e *syntax.LoadExpr, cause error) (string, []atStep, error) {
	steps, plain := plainAt(e)
	f, ok := singleFile(x.a.overlay(), x.a.snap, x.res.root, e)
	if !plain || !ok {
		return "", nil, cause
	}
	return f.Display, steps, nil
}

// unwrittenFile is NotEditable `format` for a JSON source no edit writes, as the valued path refuses
// it: on a hidden path, naming it, or not named `.json` (API.md 7.2, W4); nil for any other.
func unwrittenFile(display string) error {
	switch {
	case !visible(display):
		return &NotEditableError{Reason: ReasonFormat, File: display}
	case !jsonFileName(display):
		return &NotEditableError{Reason: ReasonFormat}
	}
	return nil
}

// parsedText is the JSON source at display as edited so far, as jsonRoot parses it, a carriage
// return before a newline folded (source.FileSet), so the spans of its nodes index it.
func (a *applier) parsedText(display string) ([]byte, error) {
	s, err := a.state(display)
	if err != nil {
		return nil, err
	}
	var fs source.FileSet
	f, err := fs.Add(display, display, s.cur)
	if err != nil {
		return nil, err
	}
	return f.Content, nil
}

// besideData is NotEditable `format` naming, as `<display>#<pointer>`, the first datum the named
// entry's file holds beside the path to its `at:` node, present or not, which deleting the file
// would lose, as the valued path refuses it (API.md 7.2; DECISIONS 562); nil for none.
func (t *dirTable) besideData() error {
	root := t.document()
	if root == nil || len(t.steps) == 0 {
		return nil
	}
	if o := strayAt(root, t.steps); o != nil {
		return &NotEditableError{Reason: ReasonFormat, File: t.display() + pointerFragment + o.Pointer()}
	}
	return nil
}

// strayAt is the first datum n holds off the path steps lead along: a member or element the path
// does not take, or a scalar other than null where the path must go on; nil when n holds nothing
// else, the node at the path's end whatever it is (DECISIONS 562).
func strayAt(n *jsonsrc.Node, steps []atStep) *jsonsrc.Node {
	for _, st := range steps {
		next := atChild(n, st)
		if i := slices.IndexFunc(itemNodes(n), func(c *jsonsrc.Node) bool { return c != next }); i >= 0 {
			return itemNodes(n)[i]
		}
		switch {
		case next != nil:
			n = next
		case n.Kind == jsonsrc.Null || n.Kind == jsonsrc.Object || n.Kind == jsonsrc.Array:
			return nil
		default:
			return n
		}
	}
	return nil
}

// statedKeys are the keys the base's JSON files state for root's table: its load.dir's stems, or
// the members of its single file's object at the `at:` path; false for any other initializer
// or a file that states none.
func (a *applier) statedKeys(root rootRef) ([]string, bool) {
	fsys := a.env.Project.FS()
	if e, isDir := dirLoad(root); isDir {
		return stems(dirFiles(fsys, a.base, root, e)), true
	}
	e, isFile := a.base.fileLoad(root)
	if !isFile {
		return nil, false
	}
	steps, plain := plainAt(e)
	f, ok := singleFile(fsys, a.base, root, e)
	if !plain || !ok {
		return nil, false
	}
	raw, err := fsys.ReadFile(f.Abs)
	if err != nil {
		return nil, false
	}
	_, doc, err := parseJSONText(raw)
	if err != nil {
		return nil, false
	}
	return objectKeys(descend(doc, steps))
}

// objectKeys are the keys of n's members, false when n is no object.
func objectKeys(n *jsonsrc.Node) ([]string, bool) {
	if n == nil || n.Kind != jsonsrc.Object {
		return nil, false
	}
	keys := make([]string, len(n.Members))
	for i, m := range n.Members {
		keys[i] = m.Key
	}
	return keys, true
}

// stems are the keys files give their load.dir table's entries (WIRE.md 6.5).
func stems(files []load.File) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = stemOf(f.Display)
	}
	return out
}

// stated reports key the key of an entry the table's files state.
func (t *dirTable) stated(key string) bool { return slices.Contains(t.keys, key) }

// addBack records the inverse of removing the named entry (API.md E23): an AddEntry of its old value,
// a Move back when its member moves, a Retire when it was retired; none for one held in error (E22;
// DECISIONS 508, 591), nor in a Draft (V13; 474). One it could not add back refuses the Remove (placedBack).
func (t *dirTable) addBack(move bool) error {
	switch {
	case t.x.a.draft:
		return nil
	case !value.IsWord(t.key):
		return nil // E7114 refuses its key: in no table, its old value is held in error (DECISIONS 508, 591)
	}
	old, retired, err := t.oldEntry()
	if err != nil {
		return err
	}
	add := Operation{Kind: OpAddEntry, Path: t.x.res.root.qualified(), Key: Key(t.key)}
	v, err := t.x.carryBack(add, old, t.tt.Elem, nil)
	if err != nil || v == nil {
		return err
	}
	if err := t.placedBack(v); err != nil {
		return err
	}
	if move {
		t.x.inverse(Operation{Kind: OpMove, Path: t.x.res.Canonical, Index: t.pos})
	}
	if retired {
		t.x.inverse(Operation{Kind: OpRetire, Path: t.x.res.Canonical})
	}
	return nil
}

// placedBack is placedBack of the named entry, v, its old value as carryBack carried it: in its file,
// one of the walk's in path order, or a member of the single file.
func (t *dirTable) placedBack(v value.Value) error {
	rec, isRec := v.(*value.Record)
	if !isRec {
		return nil
	}
	var files []string
	for _, f := range t.files {
		files = append(files, f.Display)
	}
	return t.x.placedBack(rec, &value.Str{V: t.key}, removed{t.display(), files})
}

// removeMember deletes the entry's member, whatever it holds, E4 judged first (API.md E4, M4).
// Its inverse adds the entry back, moves it to its place unless it was last, and retires it again
// when it was (E23), as on the valued path.
func removeMember(t *dirTable, p Path) error {
	if err := t.entry(p); err != nil {
		return err
	}
	if heldID(t.x, t.tt, t.key) {
		return ErrStableKey
	}
	if err := t.addBack(t.pos < len(t.keys)-1); err != nil {
		return err
	}
	raw, err := t.raw()
	if err != nil {
		return err
	}
	n := t.node()
	d := &jsonDiff{a: t.x.a}
	d.remove(n, int(n.Span.Start))
	t.write(d, raw)
	return nil
}

// addMember appends an entry's member to the table's object, as the valued path does (API.md
// E3, N1).
func addMember(t *dirTable, _ Path) error {
	if err := unwrittenFile(t.display()); err != nil {
		return err
	}
	if t.x.a.snap.singleFiles(t.x.res.root) {
		return oneFileErr() // N1 would file it where the load never reads (placeWay)
	}
	return addStated(t.x, t.tt, t.stated, t.putMember, true)
}

// putMember writes rec, a new entry, as the last member of the table's object.
func (t *dirTable) putMember(rec *value.Record, _ value.Value) error {
	raw, err := t.raw()
	if err != nil {
		return err
	}
	node, err := t.x.a.entryNode(rec)
	if err != nil {
		return err
	}
	holder := t.holder()
	d := &jsonDiff{a: t.x.a}
	d.insert(holder, len(holder.Members), rec.Ident.Key.S, node)
	t.write(d, raw)
	return nil
}

// moveMember moves the entry's member among the table object's members, removed first and
// inserted at its new place counted after the removal (API.md E9, FMT-02); its inverse moves
// it back.
func moveMember(t *dirTable, p Path) error {
	moves, err := t.moving(p)
	if err != nil || !moves {
		return err
	}
	raw, err := t.raw()
	if err != nil {
		return err
	}
	t.x.inverse(Operation{Kind: OpMove, Path: t.x.res.Canonical, Index: t.pos})
	n := t.node()
	d := &jsonDiff{a: t.x.a, out: []jsonEdit{
		{e: jsonsrc.Edit{Kind: jsonsrc.Remove, Pointer: n.Pointer()}, anchor: 1},
		{e: jsonsrc.Edit{Kind: jsonsrc.Insert, Pointer: t.holder().Pointer(), Key: t.key, At: t.x.op.Index, Value: detached(n)}, insert: true},
	}}
	t.write(d, raw)
	return nil
}

// retiredAt is where doc, an entry's object, states `$retired` (-1 for nowhere), and the member a
// Retire writes there (WIRE.md 5.7).
func retiredAt(doc *jsonsrc.Node) (int, jsonsrc.Member, error) {
	mark, err := retiredMember()
	if err != nil {
		return 0, mark, err
	}
	return objMember(doc, mark.Key), mark, nil
}

// sameNode reports n written as m: of its kind, with its text.
func sameNode(n, m *jsonsrc.Node) bool { return n.Kind == m.Kind && n.Text == m.Text }

// unretired reports n `false` where m, a Retire's member value, is `true`: the `$retired` a
// Retire replaces and a whole Set drops (DECISIONS 562).
func unretired(n, m *jsonsrc.Node) bool { return n.Kind == m.Kind && n.Text != m.Text }

// retiring is the edit that makes mark, `"$retired": true`, doc's first member, doc stating
// `$retired` at i (-1 for nowhere): written over a first `"$retired": false`, else inserted
// first, a later one removed (API.md E10; DECISIONS 562).
func retiring(a *applier, doc *jsonsrc.Node, i int, mark jsonsrc.Member) *jsonDiff {
	d := &jsonDiff{a: a}
	if i == 0 {
		d.setNode(doc.Members[0].Value, mark.Value)
		return d
	}
	if i > 0 {
		d.remove(doc.Members[i].Value, int(doc.Members[i].KeySpan.Start))
	}
	d.insert(doc, 0, mark.Key, mark.Value)
	return d
}

// setRootJSON writes a whole root with no value, no table, that a single-file JSON load reads: the
// node at its `at:` path, in canonical source layout, its numbers judged by the root's type (API.md
// E19, M9; DECISIONS 508, 562); its inverse carries the old node back, none when held in error.
func setRootJSON(x *opCtx, e *syntax.LoadExpr, cause error) error {
	display, steps, err := loadedFile(x, e, cause)
	if err != nil {
		return err
	}
	if err := unwrittenFile(display); err != nil {
		return err
	}
	raw, err := x.a.parsedText(display)
	if err != nil {
		return err
	}
	root, err := x.a.jsonRoot(display)
	if err != nil {
		return cause
	}
	n := descend(root, steps)
	if n == nil {
		return cause
	}
	ty := x.res.root.obj.Type()
	v, err := typedValue(x, x.op.Value, ty, nil)
	if err != nil {
		return err
	}
	node, err := x.a.wireNode(v, nil)
	if err != nil {
		return err
	}
	old := oldValue{text: raw[n.Span.Start:n.Span.End], display: display, at: source.Span{Start: n.Span.Start, End: n.Span.End}, cause: cause}
	if _, err := x.carryBack(Operation{Kind: OpSet, Path: x.res.Canonical}, old, ty, nil); err != nil {
		return err
	}
	texts := map[source.Span]string{}
	typedTexts(x, texts, raw, typedNode{n: n, ty: ty})
	x.a.noteTexts(display, raw, texts)
	d := &jsonDiff{a: x.a}
	d.setNode(n, node)
	x.w.addJSON(display, x.res.root.pkg.Path, d.out)
	return nil
}
