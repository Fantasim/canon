package edit

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
)

// The API wraps each exported sentinel as its own (API.md §15).
var (
	ErrBadPath       = errors.New("invalid path")
	ErrNoPath        = errors.New("no value at path")
	ErrAmbiguousPath = errors.New("ambiguous path")
	ErrNoValue       = errors.New("value not computed")
	ErrNotAnalyzed   = errors.New("package not analyzed") // a root of a package the analysis did not select
	ErrForeign       = errors.New("path resolved in another snapshot")

	errUnexpected = errors.New("unexpected character")
	errName       = errors.New("expected a name")
	errUnclosed   = errors.New("expected ]")
	errDigits     = errors.New("invalid digits")
	errRange      = errors.New("integer too large")
)

// SyntaxError is a refused path: Reason at byte Offset. It wraps ErrBadPath and its Reason,
// so the API fills PathError.Detail without reading the text.
type SyntaxError struct {
	Offset int
	Reason error
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf(fmtSyntaxError, ErrBadPath, e.Reason, e.Offset)
}

// Unwrap is ErrBadPath and the reason, for errors.Is and errors.As.
func (e *SyntaxError) Unwrap() []error {
	return []error{ErrBadPath, e.Reason}
}

// PathError is a path Resolve refuses: Err at segment Seg, -1 for the root; Candidates are the
// roots an ambiguous path matches, sorted; Root is the poisoned root of ErrNoValue, and At the
// analysis it was read in, whose findings explain it (API.md R6; log-2026-09-29 M4 U5b-r).
type PathError struct {
	Seg        int
	Candidates []string
	Root       eval.Root
	At         *build.Analysis
	Err        error
	Other      bool // Root is not the op path's resolved root but one its refs reach (R7)
}

func (e *PathError) Error() string {
	return fmt.Sprintf(fmtPathError, e.Err, e.Seg)
}

func (e *PathError) Unwrap() error { return e.Err }

// Refusals of operations and their values; the API wraps each as its own (API.md §15).
var (
	ErrBadValue = errors.New("value does not fit the type")
	ErrBadOp    = errors.New("operation not valid here")
	ErrNoHost   = errors.New("typer without a host")
)

// ValueError is an operation value that does not fit the type expected where it goes
// (API.md V1); it wraps ErrBadValue, and the API adds the op and the path.
type ValueError struct {
	Expected string // canonical type text
	Got      string // what was given
	Detail   string
}

func (e *ValueError) Error() string {
	text := fmt.Sprintf(fmtValueError, ErrBadValue, e.Expected, e.Got)
	if e.Detail != "" {
		text += detailSep + e.Detail
	}
	return text
}

func (e *ValueError) Unwrap() error { return ErrBadValue }

// UnparsedError is a file the edit would write that does not parse (API.md M9, E21): it cannot be
// judged for canonical layout nor re-printed. Err is the parser's failure, Findings its own,
// located by Files.
type UnparsedError struct {
	File     string
	Err      error
	Findings []diag.Finding
	Files    diag.Files
}

// inPackage is e with its findings in pkg, the package owning the file ("" for a data file).
func (e *UnparsedError) inPackage(pkg string) {
	for i := range e.Findings {
		e.Findings[i].Package = pkg
	}
}

func (e *UnparsedError) Error() string { return fmt.Errorf(fmtFile, ErrUnparsed, e.File).Error() }

func (e *UnparsedError) Unwrap() []error { return []error{ErrUnparsed, e.Err} }

// Refusals of an edit's operations (API.md §8.3-§10); the API wraps each as its own (§15).
var (
	ErrNotEditable   = errors.New("value not editable")
	ErrKeyExists     = errors.New("key already exists")
	ErrStableKey     = errors.New("key of a stable table")
	ErrPathCollision = errors.New("file already exists")
	ErrNoProject     = errors.New("edit environment without a project")
	ErrInternal      = errors.New("edit failed inside the compiler")
	ErrUnparsed      = errors.New("file does not parse")

	errUnprinted = errors.New("value has no literal form")
	errNoTree    = errors.New("file not in the snapshot")
	errTemplate  = errors.New("template value not usable in a path")
	errNoWire    = errors.New("value has no source wire here")
	errNoMember  = errors.New("no such member in the JSON source")

	errUndoUnverified = errors.New("no Undo found that restores every value")
	errNoMethodHost   = errors.New("edit host runs no @files method")
	errUnplaced       = errors.New("renamed item is no @files entry")
)

// How a refused @files method segment is named (API.md N2; DECISIONS 570): `<m>()` its Got,
// `<m>() = "<value>"` for a value no segment holds; the Detail of a broken method, never run, and of
// a run that reached its count.
const (
	methodCall   = "()"
	methodValue  = " = "
	detailBroken = "broken"
	detailBudget = "budget"
)

// NotEditableError is an operation on a value it cannot edit (API.md W5, E5, E12, E32): the reason,
// the computed value's structural origin, the layer that sets it, what refuses a rename (its
// references not editable, or its base's broken places), the hidden path no edit writes, the way out.
type NotEditableError struct {
	Reason Reason
	Origin string
	Layer  string
	Refs   []string
	File   string
	Detail string
}

func (e *NotEditableError) Error() string {
	return fmt.Sprintf(fmtNotEditable, ErrNotEditable, reasonNames[e.Reason])
}

func (e *NotEditableError) Unwrap() error { return ErrNotEditable }

// ErrNameClash is an operation that would change what another name refers to (API.md E3, E11, E35).
var ErrNameClash = errors.New("would change what another name refers to")

// detailUnreachable is a table key no source can hold: why, and what to write instead.
const detailUnreachable = "%s cannot name a table key, it would be unreachable in value position; " +
	"name the entry otherwise, and keep the word in a String field"

// The ways out of a NotEditableError (API.md W5; DECISIONS 305): wayFiles that of a Remove whose Undo, or
// an Add or AddEntry, N4 could not place (562), wayFix one whose Undo the @files template could not (570);
// the last five those of DECISIONS 591, wayPathOrder saying why the API has none.
const (
	wayData      = "edit the data file directly"
	wayLoad      = "edit the data file directly, or replace the load(…) with a literal"
	wayLiteral   = "replace the expression with a literal"
	wayNoLayer   = "make the edit without an edit layer"
	wayFiles     = "give the let a @files template, so a re-added entry has a path"
	wayFix       = "fix the fields its @files template reads, its methods or the template, so a re-added entry has a path"
	wayOneFile   = "remove @files from the let: a single-file load holds every element in its one file"
	wayGlob      = "make the template's paths match the glob"
	wayStem      = "name the file {id}.json in the template"
	wayRenameKey = "choose a key whose file the glob reads, or widen the glob"
	wayPathOrder = "none through the API: a load.dir orders its elements by their files' paths, and the Undo would re-add this one at another place"
)

// fmtRefsGap is a rename's refusal whose refs could not all be listed: the root with no value (API.md E12, R7).
const fmtRefsGap = "refs not listed: %s could not be computed"

// fmtUnderLayer names, after a rename's refs, the inactive layer whose world refuses them (API.md E12; DECISIONS 652).
const fmtUnderLayer = "under layer %s, which is not active"

// Texts of a RenameName's refusals (API.md E28-E31, E35).
const (
	detailNotRenamable = "not a declaration a rename changes"
	detailLocked       = "canon.lock names it"
	detailStableData   = "a stable id names data, which canon.lock keeps"
	detailData         = "it names data: a key changes with Rename"
	detailFixedData    = "it names data: an enum member or a variant case cannot be renamed"
	detailAlone        = "a RenameName is alone in its request, without AllowErrors"
	expectedName       = "a name"
	fmtAmbiguous       = "%s:%d:%d may name a field of several cases"
)

// The Details of a key's Rename that would turn the ref at a place into a literal of its union (API.md E11; DECISIONS 790), and
// of an operation that brings a key the word at a place would name (API.md E3, E11).
const (
	fmtPlace         = "%s:%d:%d"
	fmtWouldBe       = "%s would be the literal %s"
	fmtWouldName     = "%s would name the entry %s"
	fmtUndoWouldName = "%s would name the entry %s its Undo brings back"
)

// NameError is a RenameName refused at its name or its request (API.md E27-E29, E31, E35): Err
// its sentinel, Detail a sentence for people, Candidates what an ambiguous name matches.
type NameError struct {
	Err        error
	Detail     string
	Candidates []string
	key        string // of a new key a word would name (keysFree): its entry, which finds the operation taking it away (inverseOp)
}

func (e *NameError) Error() string {
	if e.Detail == "" {
		return e.Err.Error()
	}
	return e.Err.Error() + detailSep + e.Detail
}

func (e *NameError) Unwrap() error { return e.Err }

// CollisionError is a new or renamed file whose path is taken (API.md N3), by display path.
type CollisionError struct {
	Paths []string
}

func (e *CollisionError) Error() string {
	return fmt.Sprintf(fmtCollision, ErrPathCollision, strings.Join(e.Paths, listSep))
}

func (e *CollisionError) Unwrap() error { return ErrPathCollision }

// ioError is a failure of the file system, which is no compiler bug: Apply returns it as it
// is (log-2026-09-29 M4 U4b-r3).
type ioError struct {
	err error
}

func (e *ioError) Error() string { return e.err.Error() }

func (e *ioError) Unwrap() error { return e.err }

// trialError is a failure W5's trial met, its inner Apply's or Env.Recheck's, no refusal: Apply returns err
// as it is (opRefusal; API.md W5, DECISIONS 591).
type trialError struct {
	err error
}

func (e *trialError) Error() string { return e.err.Error() }

func (e *trialError) Unwrap() error { return e.err }

// asIO is err as an *ioError when the file system reported it (an *fs.PathError or an fs
// sentinel), else err, which Apply reports as an internal failure.
func asIO(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) || slices.ContainsFunc(fsErrors[:], func(s error) bool { return errors.Is(err, s) }) {
		return &ioError{err: err}
	}
	return err
}

// OpError is the refusal of operation Index of an edit, whose path was Path as given; Err is
// what refused it (a *PathError, *ValueError, *NotEditableError or a sentinel of this package).
type OpError struct {
	Index   int
	Path    string
	Err     error
	Inverse string // the Undo check's refused inverse, whose segments a *PathError's Seg counts (E22)
}

func (e *OpError) Error() string {
	return fmt.Sprintf(fmtOpError, e.Index, e.Path, e.Err)
}

func (e *OpError) Unwrap() error { return e.Err }

// The JSON form of an operation (API.md §8.8).
var (
	ErrOpJSON = errors.New("invalid operation JSON")
	ErrNoText = errors.New("value has no source text")

	errUnknownOp  = errors.New("unknown operation")
	errNotString  = errors.New("not a JSON string")
	errNotInteger = errors.New("not an integer")
	errEmptyCase  = errors.New("empty case name")
)

// The commit of an edit's files and its recovery (API.md §10.3, O5).
var (
	ErrStale    = errors.New("sources changed since the base revision")
	ErrRevision = errors.New("invalid revision")
	ErrJournal  = errors.New("unfinished edit journal")
	ErrChanges  = errors.New("invalid file changes")
	errNoHeld   = errors.New("locker holding no package")
	// ErrUnwritable is a change through a symbolic link or a hidden path (log-2026-09-29 M4 U5b-r).
	ErrUnwritable = errors.New("file cannot be written by an edit")
)

// StaleError is a commit refused because files changed on disk since the snapshot the edit was
// planned on: their display paths, in byte order (API.md N9).
type StaleError struct {
	Files []string
}

func (e *StaleError) Error() string {
	return ErrStale.Error() + detailSep + strings.Join(e.Files, listSep)
}

// Unwrap is ErrStale.
func (e *StaleError) Unwrap() error { return ErrStale }

// undoLineError is the Undo check refusing the inverse at path line with err, any refusal an
// operation gives (API.md E22); Apply names it by the operation editing that path (undoRefusal).
type undoLineError struct {
	line string
	err  error
}

func (e *undoLineError) Error() string { return e.err.Error() }

func (e *undoLineError) Unwrap() error { return e.err }

// cascadeError is a cascade's refusal of a field of the record at path record, driven by the fields
// at drivers, whose own inverse no operation applies (API.md V1; DECISIONS 474): Apply names it by
// the operation that changed a driver, else that record (cascadeRefusal).
type cascadeError struct {
	record  string
	drivers []string
	err     error
}

func (e *cascadeError) Error() string { return e.err.Error() }

func (e *cascadeError) Unwrap() error { return e.err }

// detailCaseLacks is the Detail of a template segment naming a field the value's current case lacks (API.md N2).
const detailCaseLacks = "the value's current case has no such field"

// The details of a ValueError (API.md V1).
const (
	fmtValueError     = "%v: expected %s, got %s"
	detailAt          = "at "
	detailSep         = ": "
	detailFraction    = "holds a fraction of a millisecond"
	detailUnit        = "its JSON source counts it in whole "
	detailNotFinite   = "not a finite number"
	detailDependent   = "a type computed from a value takes a name, or a literal one of its branches takes"
	detailOtherBranch = "Canon text reads this literal as another branch than the one its record computes"
	detailNotNamed    = "names nothing in the type its record computes here"
	detailUnnamed     = "the file it is written in imports no name for its type"
	detailField       = "no such field: "
	detailTwice       = "field given twice: "
	detailNotLiteral  = "not a Canon literal"
	detailOtherType   = "its qualifier names another type than the one expected"
	detailRange       = "integer out of range"
	detailNameKey     = "a bare name keys only an enum or a ref"
	detailNotKey      = "a key given as Canon text is a word, a string or an integer"
	detailUndecoded   = "not decodable"
	detailInput       = "an input field has no value to give: "
	detailDeep        = "nested too deep"
	detailSlots       = "its JSON source has parallel key slots for at most "
	detailSlotField   = "a slot of its JSON source writes both fields; no value for "
	detailBitsTwice   = "its JSON source writes it as a bitmask, which holds a member once: "
	detailNoneMarker  = "its JSON source writes none as its value: "
	detailBeside      = "a string would be the literal of that text here, and no bare word names the key"
	detailBesideJSON  = "its JSON source would hold it as a string, which is the literal of that text here"
	detailNoBranch    = "a reserved word its type alone qualifies, which its record cannot compute here"
)

// Texts of an edit's errors.
const (
	fmtNotEditable = "%v: reason %s"
	fmtCollision   = "%v: %s"
	fmtOpError     = "operation %d (%s): %v"
	fmtFile        = "%w: %s"
	fmtFileErr     = "%s: %w"
	fmtWrapped     = "%w: %w"
	fmtUnprinted   = "%w: %T"
	pathSegment    = "a value a path segment can hold"
	detailNotWord  = "a table key is a name: choose one"
	detailNotUTF8  = "text that is not UTF-8"
	detailNoEntry  = "names no entry of its collection"
)

// Why a journal, or the commit that would write it, is refused (log-2026-09-29 M4 U4c-r, U4c-r3).
const (
	reasonVersion = "unknown version"
	reasonPlace   = "path outside the project and its roots"
	reasonMode    = "mode beyond read and write bits"
	reasonDigest  = "invalid digest"
	reasonAbsent  = "old content for an absent file"
	reasonChanged = "changed since the edit"
	reasonKind    = "not a file the edit API writes"
	reasonLink    = "reached through a symbolic link"
	reasonForeign = "written on another machine"
	reasonStray   = "not the edit's"
	reasonHidden  = "hidden path"
	reasonTwice   = "path named twice"
	reasonOrphan  = "created directory above no new file"
	reasonLocks   = "invalid lock list"
)

// fmtPathError is a PathError's text: the sentinel, the segment.
const fmtPathError = "%v at segment %d"

// A SyntaxError's text: the sentinel, the reason, the offset; the texts of an operation's JSON form.
const (
	fmtSyntaxError = "%v: %v at byte %d"
	fmtOpJSON      = "%w: %s"
	fmtOpJSONErr   = "%w: %s: %w"
	fmtBadMember   = "%w: %w"
)
