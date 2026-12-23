package build

import (
	"regexp"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	bingen "github.com/fantasim/canonlang/internal/gen/bin"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	gogen "github.com/fantasim/canonlang/internal/gen/go"
	jsongen "github.com/fantasim/canonlang/internal/gen/json"
	shgen "github.com/fantasim/canonlang/internal/gen/sh"
	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
)

// The revision of a snapshot: "r1:" and the SHA-256 of its read-set listing (API.md S3).
const (
	revisionPrefix = "r1:"
	listingSep     = "\x00"
	listingEnd     = "\n"
	unreadMark     = "unreadable" // for a file that cannot be read, in place of its SHA-256
	listingMark    = "."          // the project directory: its listing, and path.Dir's top
)

// The cache: the layers of a check key are joined by layerSep; a file set past compactFloor
// bytes holding compactRatio times what the latest snapshot used starts anew.
const (
	layerSep     = listingSep
	compactFloor = 64 << 20
	compactRatio = 4
)

// lineageCap is the Recheck lineages a cache generation keeps, one per set of packages checked.
const lineageCap = 3

// ModulePath is canon's module path, tagPrefix starts a release tag's module version.
const (
	ModulePath = "github.com/fantasim/canonlang"
	tagPrefix  = "v"
)

// CompilerVersion is set by `make dist` at link time (-ldflags -X, decision 276); "" when unstamped.
var CompilerVersion string

// The build manifest's first line, line keywords, field separator, commands and hash mark (WIRE.md §10).
const (
	manifestHeader = "canon-manifest v1"
	lineSep        = " "
	kwCompiler     = "compiler"
	kwLanguage     = "language"
	kwLayer        = "layer"
	kwLang         = "lang"
	kwCommand      = "command"
	kwTarget       = "target"
	kwPackage      = "package"
	kwRoot         = "root"
	kwAbsent       = "absent" // ends an absent optional root's line (DECISIONS 332)
	kwFile         = "file"
	kwGlob         = "glob"
	kwList         = "list"
	commandCheck   = "check"
	commandBuild   = "build"
	commandTest    = "test"
	hashPrefix     = "sha256:"
)

// Paths: a root's mark, separators, the lock's name (LOCK.md §2.1), text line ends.
const (
	rootMark       = "@"
	pathSep        = "/"
	pathRune       = '/'
	parentSeg      = ".." // the path segment above a directory
	qnameSep       = "."
	lockName       = "canon.lock"
	lineEnd        = listingEnd
	carriageReturn = "\r"
)

// Generated-file markers, the adoptable header, a text emit's ownership files (CODEGEN.md §2.4, §2.9).
const (
	objectOpen    = '{'
	headerExt     = ".h"
	legacyListing = ".canon-text" // the manifest of a text emit's directory before DECISIONS 326
	outputsName   = "canon.outputs"
	listPathGroup = 2
	listSumSep    = "  " // sha256sum layout (DECISIONS 336)
)

// The bytes read to find a canon marker (DECISIONS 336).
const (
	sniffBytes = 4096
)

// Written files: a staged name around its target's and a run's token, and created modes (DECISIONS 351).
const (
	tempPrefix    = "."
	tempSep       = "."
	tempSuffix    = ".canon-tmp"
	tokenBytes    = 8  // also the OS WriteFile's random part
	tokenLen      = 13 // tokenBytes in base32
	tokenAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	maxLinks      = 40 // the symbolic links the OS WriteFile follows to the file it writes
	linkOp        = "readlink"
	opMkdir       = "mkdir" // the op of a refused directory creation (DECISIONS 332)
	fileMode      = 0o666   // a plain create's mode before the umask: the kernel applies it (handoff 2026-10-07 A2)
	dirMode       = 0o777   // idem, for the directories a write creates
)

// The statuses of an output: Written is new or changed content, which the build writes.
const (
	StatusWritten Status = iota
	StatusUnchanged
	StatusAdopted
	StatusStale // Check mode: the build would write it
)

// Error formats: a wrapped error that already names its file, and the context the others add.
const (
	fmtWrap         = "%w"
	fmtLoad         = "%s: %s:%d:%d"
	fmtLoadCause    = "%s (%s): %s:%d:%d"
	fmtPackage      = "package %s: %w"
	fmtEmit         = "package %s, emit %q: %w"
	fmtNoValue      = "package %s: %s has no value"
	fmtUnplaced     = "package %s, emit %q: its out does not resolve"
	fmtUnchecked    = "package %s: emitted but not checked"
	fmtBinLimit     = "unknown binary limit %d"
	fmtDecodeFile   = "%w: %s: %w"
	fmtDecodeValue  = "package %s, value %s: %w"
	fmtHeldTarget   = "a ref names %s.%s, which no analysed package declares"
	fmtUnknownLimit = "a vector cut short by an unknown limit %d"
	// fmtDisplayCause and fmtDisplayOpCause name a write's display path in place of the absolute one a *fs.PathError carries, the op kept when there is one (DECISIONS 201).
	fmtDisplayCause   = "%s: %w"
	fmtAsideLeft      = "the build wrote its outputs, but the file it set aside, %s, could not be deleted: %w"
	fmtDisplayOpCause = "%s: %s: %v"
)

var (
	codeMarker = regexp.MustCompile(`^// (Code generated|GENERATED) by canon\b.* DO NOT EDIT\.$`)
	viewMarker = regexp.MustCompile(`^canon-vm/[1-9][0-9]*$`)
	listLine   = regexp.MustCompile(`^([0-9a-f]{64})  (.+)$`)
	textMarker = regexp.MustCompile(`^# GENERATED by canon\b.* DO NOT EDIT\.$`)
	// runtimeFiles are the runtime helper files, by their path in an emit's directory.
	runtimeFiles = [...]string{"rt/rt.go", "rt/bin.go", "canon_runtime.h", "canon_runtime_json.h", "canon_runtime_bin.h", "canon_c.h", "canon_c_bin.h", "canon_c_bin.c"}
	// generators are the code generators by target; a missing one is not written yet (view: viewmodel.go; text: textemit.go, which reads the checked program).
	generators = [...]ir.Generator{ir.TargetGo: gogen.Generate, ir.TargetCpp: cppgen.Generate, ir.TargetTS: tsgen.Generate, ir.TargetJSON: jsongen.Generate, ir.TargetView: nil, ir.TargetText: nil, ir.TargetBin: bingen.Generate, ir.TargetBash: shgen.Generate, ir.TargetEnv: shgen.Generate, ir.TargetC: cgen.Generate}
	// pathNamers name an emit's files without encoding them, by target; the others run their generator (DECISIONS 355).
	pathNamers = [...]func(*ir.Package, *ir.Emit) ([]string, error){ir.TargetGo: nil, ir.TargetCpp: nil, ir.TargetTS: nil, ir.TargetJSON: jsongen.Paths, ir.TargetView: nil, ir.TargetText: nil, ir.TargetBin: bingen.Paths, ir.TargetBash: shgen.Paths, ir.TargetEnv: shgen.Paths, ir.TargetC: nil}
	// limits maps the evaluator's limits onto conform's (ADR-0003).
	limits = [...]conform.Limit{eval.NoLimit: conform.NoLimit, eval.StepLimit: conform.StepLimit, eval.DepthLimit: conform.DepthLimit}
	// targetWords are the emit target words (CODEGEN.md §2.1).
	targetWords = [...]string{
		ir.TargetGo: check.TargetGo, ir.TargetCpp: check.TargetCpp, ir.TargetTS: check.TargetTS,
		ir.TargetJSON: check.TargetJSON, ir.TargetView: check.TargetView, ir.TargetText: check.TargetText,
		ir.TargetBin: check.TargetBin, ir.TargetBash: check.TargetBash, ir.TargetEnv: check.TargetEnv, ir.TargetC: check.TargetC,
	}
)

// readConflict marks a number token loads read as two types or texts: kept as written (M9).
const readConflict = ""

// The naming conventions of GRAMMAR.md §9.2, by convention: the pattern a declared name matches.
const (
	patternUpperCamel = `^[A-Z][A-Za-z0-9]*$`
	patternLowerCamel = `^[a-z][A-Za-z0-9]*$`
	patternUpperSnake = `^[A-Z][A-Z0-9]*(_[A-Z0-9]+)*$`
	patternLowerSnake = `^[a-z][a-z0-9]*(_[a-z0-9]+)*$`
)

// conventionOf is the convention of each kind of declared name (GRAMMAR.md §9.2).
var conventionOf = map[diag.Kind]diag.Kind{
	diag.KindRecord: diag.KindUpperCamel, diag.KindEnum: diag.KindUpperCamel,
	diag.KindVariant: diag.KindUpperCamel, diag.KindTypeAlias: diag.KindUpperCamel,
	diag.KindField: diag.KindLowerCamel, diag.KindFunction: diag.KindLowerCamel,
	diag.KindMethod: diag.KindLowerCamel, diag.KindLet: diag.KindLowerCamel,
	diag.KindParameter: diag.KindLowerCamel, diag.KindTypeParameter: diag.KindLowerCamel,
	diag.KindLocal: diag.KindLowerCamel, diag.KindVariable: diag.KindLowerCamel,
	diag.KindImportAlias: diag.KindLowerCamel, diag.KindPackageSegment: diag.KindLowerCamel,
	diag.KindConst:  diag.KindUpperSnake,
	diag.KindWidget: diag.KindLowerSnake,
}

// conventionPatterns are the patterns of the four conventions.
var conventionPatterns = map[diag.Kind]string{
	diag.KindUpperCamel: patternUpperCamel, diag.KindLowerCamel: patternLowerCamel,
	diag.KindUpperSnake: patternUpperSnake, diag.KindLowerSnake: patternLowerSnake,
}

// A stale build's message; what a marker names (DECISIONS 352, 356).
const (
	fmtStale      = "%v: %s"
	listJoin      = ", "
	schemaTypeSep = "@"
)

var (
	markerDir     = regexp.MustCompile(`^// (?:Code generated|GENERATED) by canon from (.+)/\. DO NOT EDIT\.$`)
	markerRuntime = regexp.MustCompile(`^// (?:Code generated|GENERATED) by canon: (.+)\. DO NOT EDIT\.$`)
	markerShell   = regexp.MustCompile(markerShellPattern())
)

// fmtDirVerb is the verb of shgen.MarkerFormat standing for the package directory.
const fmtDirVerb = "%s"

// Consumer roots: a refused --only-root's root; the project directory where roots sit as declared.
const (
	fmtOnlyRoot    = "%w: %q"
	declaredAnchor = listingMark
)

// The E8154 variants canon decode reports itself: the rest are binwire's (BINARY.md §6.1, CLI.md §3.20).
const (
	variantLength  = "length"
	variantNoValue = "noValue"
)
