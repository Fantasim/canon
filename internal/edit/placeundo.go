package edit

import (
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/load"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// oneFileErr is `order` for an element N1 would file where a single-file load never reads (API.md N1;
// DECISIONS 591).
func oneFileErr() *NotEditableError {
	return &NotEditableError{Reason: ReasonOrder, Detail: wayOneFile}
}

// readBack refuses a new file at display for the element keyed key of r's root, read by load e (API.md
// N1, N4; DECISIONS 583, 591): `format` for a file no edit writes (7.2), `order` for one the load would
// not read as it: beside a single file, outside the glob (wayGlob for a keyed list), tableRead's.
func readBack(r rootRef, e *syntax.LoadExpr, display string, key value.Value) error {
	if err := unwrittenFile(display); err != nil {
		return err
	}
	pattern, literal := loadPattern(e)
	if _, glob := dirLoad(r); !glob || !literal {
		return unread(e)
	}
	if !strings.HasPrefix(pattern, string(rootMark)) {
		pattern = path.Join(path.Dir(r.obj.File().Src.Path), pattern)
	}
	switch {
	case !keyedList(present(r.obj.Type())):
		return tableRead(pattern, display, key)
	case !load.MatchesPlanned(pattern, display):
		return &NotEditableError{Reason: ReasonOrder, Detail: wayGlob}
	}
	return nil
}

// tableRead refuses the file at display of the table entry keyed key, which a load.dir of pattern reads
// by its stem (WIRE.md 6.5; DECISIONS 591): `order`, with no way out where the glob's last segment does
// not match <key>.json (N4), else the way out that alone makes the path one the glob reads as the key.
func tableRead(pattern, display string, key value.Value) error {
	text, err := templateText(key)
	name := text + ir.JSONExt
	if match, matchErr := path.Match(path.Base(pattern), name); err != nil || matchErr != nil || !match {
		return &NotEditableError{Reason: ReasonOrder}
	}
	stemmed := stemOf(display) == text
	switch {
	case stemmed && load.MatchesPlanned(pattern, display):
		return nil
	case stemmed:
		return &NotEditableError{Reason: ReasonOrder, Detail: wayGlob}
	case load.MatchesPlanned(pattern, path.Join(path.Dir(display), name)):
		return &NotEditableError{Reason: ReasonOrder, Detail: wayStem}
	}
	return &NotEditableError{Reason: ReasonOrder}
}

// unread is `order` for a new file a load that is no literal load.dir never reads: oneFileErr for a
// single-file load's, `load(…)` (no method), none for any other's.
func unread(e *syntax.LoadExpr) *NotEditableError {
	if fileCall(e) {
		return oneFileErr()
	}
	return &NotEditableError{Reason: ReasonOrder}
}

// removed is where a Remove's element lay: its file, one of files, its siblings' in path order.
type removed struct {
	file  string
	files []string
}

// placedBack refuses, before any write, a Remove made without an EditLayer whose Undo could not add rec,
// keyed key, back where it lay (API.md E22, E23, N1-N4; DECISIONS 466, 474, 570, 583, 591): of a load
// that is no load.dir with @files, unread's; backErr's for a path the template or N4 cannot give; backAt's.
func (x *opCtx) placedBack(rec *value.Record, key value.Value, at removed) error {
	r := x.res.root
	let, isLet := r.obj.Decl().(*syntax.LetDecl)
	e, isLoad := syntax.Unparen(initializer(r.obj.Decl())).(*syntax.LoadExpr)
	if !isLet || !isLoad {
		return nil
	}
	_, templated := filesTemplate(let)
	_, isDir := dirLoad(r)
	switch {
	case !isDir && templated:
		return unread(e)
	case !isDir:
		return nil
	}
	display, err := x.entryPath(let, e, rec, key)
	if err != nil {
		return backErr(err, templated, keyedList(present(r.obj.Type())))
	}
	return backAt(r, e, display, key, at)
}

// backAt refuses the Remove of the element keyed key from at whose Undo re-adds it at display: readBack's,
// and `order` with wayPathOrder where display does not keep its place (keepsPlace; E22; DECISIONS 591).
func backAt(r rootRef, e *syntax.LoadExpr, display string, key value.Value, at removed) error {
	if err := readBack(r, e, display, key); err != nil {
		return err
	}
	if !keepsPlace(at.files, at.file, display) {
		return &NotEditableError{Reason: ReasonOrder, Detail: wayPathOrder}
	}
	return nil
}

// keepsPlace reports display, where an Undo re-adds the element removed from file, one of files in
// path order, its place again: file itself, or a path no other element's file holds that the walk
// orders where file was (WIRE.md 6.5), the recreated element's path not counting (API.md E22).
func keepsPlace(files []string, file, display string) bool {
	if display == file {
		return true
	}
	return !slices.Contains(files, display) && slices.Index(files, file) == placeAmong(files, file, display)
}

// placeAmong is the place among files, in path order, of display once file has gone (WIRE.md 6.5).
func placeAmong(files []string, file, display string) int {
	n := 0
	for _, f := range files {
		if f != file && f < display {
			n++
		}
	}
	return n
}

// backErr is the refusal of a Remove whose Undo's path the template or N4 cannot give (err): a value
// the template cannot write is `order` with 570's way out, one N4 cannot is N4's `order` (W5's way
// out for a keyed list's field key, none for a table's), any other refusal as it is.
func backErr(err error, templated, keyed bool) error {
	var ve *ValueError
	switch {
	case !errors.As(err, &ve):
		return err
	case templated:
		return &NotEditableError{Reason: ReasonOrder, Detail: wayFix}
	}
	return unmatched(keyed)
}

// placedBackAt is placedBack of the Remove, made without an EditLayer, of the element at pos of parent,
// the root's table or keyed list (API.md E23); nil for any other item, whose inverse a file does not
// place, and under an EditLayer, whose inverse puts a layer line back (N2, N4; DECISIONS 273, 570).
func (x *opCtx) placedBackAt(parent value.Value, pos int) error {
	rec, isRec := x.res.Target.(*value.Record)
	if !isRec || len(x.res.Steps) != 1 || x.a.env.EditLayer != "" {
		return nil
	}
	var key value.Value
	switch p := parent.(type) {
	case *value.Table:
		key = keyValue(entryKey(p.Entries[pos]))
	case *value.List:
		lt, keyed := p.T.Base().(*types.ListType)
		if !keyed || lt.KeyedBy == nil {
			return nil
		}
		key = keyField(rec, lt.KeyedBy)
	default:
		return nil
	}
	return x.placedBack(rec, key, removed{x.jsonFileOf(), x.a.snap.filesOf(parent)})
}
