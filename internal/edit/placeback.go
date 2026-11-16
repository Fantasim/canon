package edit

import (
	"path"
	"strings"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// unplacedErr is `order` for a load.dir element N4 could not place, with W5's way out (DECISIONS 562).
func unplacedErr() error { return &NotEditableError{Reason: ReasonOrder, Detail: wayFiles} }

// unmatched is `order` for a key the glob's last segment cannot match: W5's way out for a keyed list's
// field key; none for a table's, its file's stem, which no template places where the load reads it.
func unmatched(keyed bool) error {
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

// unplaced is globPlace's refusal of an element keyed key of r's let, a load.dir without @files: its
// Remove would leave an Undo that cannot re-add it, so it is refused first (E23; DECISIONS 466, 562).
func unplaced(r rootRef, key string) error {
	load, ok := filesLess(r)
	if !ok {
		return nil
	}
	_, err := globPlace(r.obj.File(), load, key, keyedList(present(r.obj.Type())))
	return err
}

// baseWay is the way out of refusal r without an edit layer: placeWay's, for `order`.
func (j *judge) baseWay(r Reason) string {
	if r == ReasonOrder {
		return j.placeWay()
	}
	return ""
}

// placeWay is the way out, without an edit layer, of an Add or AddEntry N1 or N4 give no file, or of a
// Remove whose Undo would re-add one (API.md N4, W5, E23; DECISIONS 466, 562); "" for none.
func (j *judge) placeWay() string {
	if int(j.op) >= len(placeWays) || placeWays[j.op] == nil || j.layer != "" || len(j.cur) != len(j.res.Steps)+1 || !j.s.fits(j.op, j.res) {
		return ""
	}
	return placeWays[j.op](j)
}

// removeWay is placeWay of a Remove of an element a load.dir reads, E4 judged first: below the
// root, or of a list no key names a file of (N1), the load's own way; else one N4 could not place.
func (j *judge) removeWay() string {
	n := len(j.res.Steps)
	if n == 0 || !dirCursor(j.cur[n-1]) || j.s.lockedIn(j.res, "", j.held) { // E4 first, ids the request locked too
		return ""
	}
	rec, isRec := j.res.Target.(*value.Record)
	if n > 1 || !isRec || !keyedFiles(j.res.Steps[0].Container) {
		return wayLoad
	}
	if text, ok := fileText(j.res.Steps[0].Container, rec); ok && unplaced(j.res.root, text) != nil {
		return wayFiles
	}
	return ""
}

// addWay is placeWay of an Add or AddEntry into a load.dir's collection: below the root or into an
// unkeyed list (N1), the load's own way; else, without @files, a glob naming no directory (N4).
func (j *judge) addWay() string {
	n := len(j.res.Steps)
	if !dirCursor(j.cur[n]) {
		return ""
	}
	if n > 0 || !keyedFiles(present(j.res.root.obj.Type())) {
		return wayLoad
	}
	if load, ok := filesLess(j.res.root); ok {
		if _, _, placed := globDir(load); !placed {
			return wayFiles
		}
	}
	return ""
}

// dirCursor reports c a collection a load.dir reads, one element per file (WIRE.md 6.5).
func dirCursor(c cursor) bool { return c.files && c.mode == ModeJSON && c.state == stTree }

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

// fileText is the key the file of rec, an element of a collection of type t, is named by, as a
// path writes it (N2, N4): a keyed list element's key field, else its key; false for one no path holds.
func fileText(t types.Type, rec *value.Record) (string, bool) {
	key := keyValue(entryKey(rec))
	if keyedList(t) {
		key = keyField(rec, baseOf(t).(*types.ListType).KeyedBy)
	}
	text, err := templateText(key)
	return text, err == nil
}
