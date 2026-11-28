package edit

import (
	"errors"
	"path"
	"strings"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// unplacedErr is `order` for a load.dir element N4 could not place, with W5's way out (DECISIONS 562).
func unplacedErr() *NotEditableError { return &NotEditableError{Reason: ReasonOrder, Detail: wayFiles} }

// unmatched is `order` for a key the glob's last segment cannot match: W5's way out for a keyed list's
// field key; none for a table's, its file's stem, which no template places where the load reads it.
func unmatched(keyed bool) *NotEditableError {
	if keyed {
		return unplacedErr()
	}
	return &NotEditableError{Reason: ReasonOrder}
}

// globDir is a load.dir glob's directory and last segment; false when N4 places no new element by
// them: a pattern no literal states, a wildcard in a directory, braces in the last segment.
func globDir(load *syntax.LoadExpr) (string, string, bool) {
	pattern, ok := loadPattern(load)
	if !ok {
		return "", "", false
	}
	dir, last := path.Split(pattern)
	return dir, last, !strings.ContainsAny(dir, globMagic) && !strings.ContainsAny(last, globBraces)
}

// filesLess is the load.dir of r's let when it has no @files, its glob alone placing (N4); else false.
func filesLess(r rootRef) (*syntax.LoadExpr, bool) {
	let, isLet := r.obj.Decl().(*syntax.LetDecl)
	load, isDir := dirLoad(r)
	if !isLet || !isDir {
		return nil, false
	}
	_, files := filesTemplate(let)
	return load, !files
}

// placing is placeWay's verdict: an Add, AddEntry or Remove refused `order`, and its way out, "" for none.
type placing struct {
	refused bool
	way     string
}

// baseWay is the way out of refusal r without an edit layer: placeWay's, for `order`.
func (j *judge) baseWay(r Reason) string {
	if r == ReasonOrder {
		return j.placeWay().way
	}
	return ""
}

// placeWay is the verdict, without an edit layer, on an Add or AddEntry N1 or N4 give no file, or on
// a Remove whose Undo would re-add one (API.md N4, W5, E23; DECISIONS 466, 562, 583).
func (j *judge) placeWay() placing {
	if int(j.op) >= len(placeWays) || placeWays[j.op] == nil || j.layer != "" || len(j.cur) != len(j.res.Steps)+1 || !j.s.fits(j.op, j.res) {
		return placing{}
	}
	return placeWays[j.op](j)
}

// removeWay is placeWay of a Remove of an element a load reads, E4 judged first: of a let with
// @files whose single file reads no file N1 creates, oneFileErr's; below the root, or of a list no
// key names a file of (N1), the load's own way; else keyBack's.
func (j *judge) removeWay() placing {
	n := len(j.res.Steps)
	switch {
	case j.draft: // each refusal below is its Undo's, which a Draft never builds (V13; DECISIONS 474, 583, 591)
		return placing{}
	case n == 0 || j.s.lockedIn(j.res, "", j.held): // E4 first, ids the request locked too
		return placing{}
	case n == 1 && j.s.singleFiles(j.res.root):
		return placing{true, wayOneFile}
	case !dirCursor(j.cur[n-1]):
		return placing{}
	}
	rec, isRec := j.res.Target.(*value.Record)
	if n > 1 || !isRec || !keyedFiles(j.res.Steps[0].Container) {
		return placing{true, wayLoad}
	}
	return j.keyBack(rec, removed{j.s.fileOf(rec), j.s.filesOf(j.res.parent(0))})
}

// keyBack is the verdict on the Remove of rec, from the root's load.dir, where the key alone places
// its Undo's element (N4, or a template reading only `{id}`): placedBack's refusal and Detail (E22,
// E23; DECISIONS 583, 591); none where its fields place it, Apply's alone (N2; DECISIONS 570).
func (j *judge) keyBack(rec *value.Record, at removed) placing {
	r := j.res.root
	let, isLet := r.obj.Decl().(*syntax.LetDecl)
	e, isDir := dirLoad(r)
	if !isLet || !isDir {
		return placing{}
	}
	tpl, templated := filesTemplate(let)
	if templated && !keyOnly(tpl) {
		return placing{}
	}
	t := j.res.Steps[0].Container
	key := placeKey(t, rec)
	x := &opCtx{a: &applier{ctx: j.ctx, snap: j.s}, res: j.res} // the key alone places: no method runs
	display, err := x.entryPath(let, e, rec, key)
	if err != nil {
		err = backErr(err, templated, keyedList(t))
	} else {
		err = backAt(r, e, display, key, at)
	}
	var ne *NotEditableError
	if !errors.As(err, &ne) {
		return placing{}
	}
	return placing{true, ne.Detail}
}

// keyOnly reports an @files template whose only segment is `{id}`: the key alone places an element.
func keyOnly(tpl string) bool {
	for {
		open := strings.IndexByte(tpl, tplOpen)
		if open < 0 {
			return true
		}
		end := strings.IndexByte(tpl[open:], tplClose)
		if end < 0 || tpl[open+1:open+end] != pseudoID {
			return false
		}
		tpl = tpl[open+end+1:]
	}
}

// filesOf are the files of the elements of c, in its order: a load.dir's walk, path order.
func (s *Snapshot) filesOf(c value.Value) []string {
	var out []string
	for _, v := range childValues(c) {
		out = append(out, s.fileOf(v))
	}
	return out
}

// fileOf is the file whose source v is the whole of, "" for none known.
func (s *Snapshot) fileOf(v value.Value) string {
	if p := provOf(v); p != nil {
		return s.display(p.Span.File)
	}
	return ""
}

// singleFiles reports r's let a table or keyed list a single-file JSON load reads, with @files: a new
// element's file, which N1 creates, is one the load never reads (API.md N1; DECISIONS 591).
func (s *Snapshot) singleFiles(r rootRef) bool {
	let, isLet := r.obj.Decl().(*syntax.LetDecl)
	if !isLet || !keyedFiles(present(r.obj.Type())) {
		return false
	}
	_, files := filesTemplate(let)
	_, single := s.fileLoad(r)
	return files && single
}

// fileCall reports e a single-file load, `load(…)`: the one load form with no method (GRAMMAR.md).
func fileCall(e *syntax.LoadExpr) bool { return e.Method == nil }

// dirCall reports e a load.dir, whose method is `dir` (WIRE.md 6.5).
func dirCall(e *syntax.LoadExpr) bool {
	return e != nil && e.Method != nil && e.Method.Name == dirMethod
}

// addWay is placeWay of an Add or AddEntry into a load's collection: of a let with @files whose
// single file reads no file N1 creates, oneFileErr's; below the root or into an unkeyed list (N1), the
// load's own way; else, without @files, a glob naming no directory (N4).
func (j *judge) addWay() placing {
	n := len(j.res.Steps)
	switch {
	case n == 0 && j.s.singleFiles(j.res.root):
		return placing{true, wayOneFile}
	case !dirCursor(j.cur[n]):
		return placing{}
	case n > 0 || !keyedFiles(present(j.res.root.obj.Type())):
		return placing{true, wayLoad}
	}
	if e, ok := filesLess(j.res.root); ok {
		if _, last, placed := globDir(e); !placed && !foreignExt(last) {
			return placing{true, wayFiles}
		}
	}
	return placing{}
}

// dirCursor reports c a collection a load.dir reads, one element per file (WIRE.md 6.5).
func dirCursor(c cursor) bool { return c.files && c.mode == ModeJSON && c.state == stTree }

// wholeFiles reports c a collection a load.dir reads, each element the whole of its JSON file: not a
// single file's, which @files marks as filed too (API.md N1, N6, E11; WIRE.md 6.5).
func wholeFiles(c cursor) bool {
	return c.files && c.mode == ModeJSON && dirCall(c.load)
}

// keyedFiles reports t a collection N1 gives its elements files of their own: a table, a keyed list.
func keyedFiles(t types.Type) bool {
	_, isTable := baseOf(t).(*types.TableType)
	return isTable || keyedList(t)
}

// keyedList reports t a list keyed by a field, whose value names its element's file (N1, N4).
func keyedList(t types.Type) bool {
	lt, isList := baseOf(t).(*types.ListType)
	return isList && lt.KeyedBy != nil
}

// placeKey is the key the file of rec, an element of a collection of type t, is named by (N2, N4): a
// keyed list element's key field, else its key.
func placeKey(t types.Type, rec *value.Record) value.Value {
	if keyedList(t) {
		return keyField(rec, baseOf(t).(*types.ListType).KeyedBy)
	}
	return keyValue(entryKey(rec))
}
