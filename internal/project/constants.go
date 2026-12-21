package project

import (
	"regexp"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// DefaultLanguage is `languages` when project.canon does not declare it (GRAMMAR.md §7.1).
const DefaultLanguage = "en"

// FileName is the name of the project file at the project root (SPEC §3.1).
const FileName = "project.canon"

// LocalFileName is the file beside FileName that places declared roots on one machine (GRAMMAR.md §7.2).
const LocalFileName = syntax.LocalProjectFile

// SourceExt is the extension of every Canon file (SPEC §3.3).
const SourceExt = ".canon"

// dot separates version numbers and package names, and is the current-directory segment.
const dot = "."

const versionSep = dot

// DevVersion is an unreleased compiler's version (DECISIONS 354), RootOrphan the root's orphan bag (DECISIONS 353).
const (
	DevVersion = "dev"
	RootOrphan = dot
)

// supported are the language versions this compiler reads (NFR-03).
var supported = [...]Version{{Major: 0, Minor: 2}}

// retired are the language versions whose meaning changed: E1001 `retired` names the guide, not `newer` (DECISIONS 568, D-LANG02).
var retired = [...]Version{{Major: 0, Minor: 1}}

// The keys of project.canon (GRAMMAR.md §7.1).
const (
	keyCanon     = "canon"
	keyCompiler  = "compiler"
	keyRoots     = "roots"
	keyLanguages = "languages"
	keyStudio    = "studio"
	keyBudget    = "budget"
	keyGoModule  = "go_module"
	keyOptional  = "optional_roots"
	keyConsumer  = "consumer_roots" // DECISIONS 343
	keyTiers     = "tiers"          // DECISIONS 380
	keyTemplates = syntax.OutTemplatesKey
)

// keyRules reads each key; go_module, optional_roots and consumer_roots wait for the roots, keys coming in any order (GRAMMAR.md §7.1).
var keyRules = map[string]func(*schema, *syntax.ProjectEntry){
	keyCanon:     (*schema).canon,
	keyCompiler:  (*schema).compiler,
	keyRoots:     (*schema).roots,
	keyLanguages: (*schema).languages,
	keyStudio:    (*schema).studio,
	keyBudget:    (*schema).budget,
	keyGoModule:  (*schema).deferGoModule,
	keyOptional:  (*schema).deferOptional,
	keyConsumer:  (*schema).deferConsumer,
	keyTiers:     (*schema).tiers,
	keyTemplates: (*schema).deferTemplates,
}

// The origins of a root's directory (origin).
const (
	fromDeclared origin = iota
	fromLocal
	fromOption
)

// absentRoot is E1013's variant by where the absent root's directory was placed (SPEC §3.1).
var absentRoot = [...]func(source.Span, string, string) *diag.Builder{
	fromDeclared: diag.E1013.AtDeclared,
	fromLocal:    diag.E1013.AtLocal,
	fromOption:   diag.E1013.AtOption,
}

var (
	versionPattern  = regexp.MustCompile(`^(0\.[1-9][0-9]*|[1-9][0-9]*\.(0|[1-9][0-9]*))$`)
	compilerPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`)
	languagePattern = regexp.MustCompile(`^[a-z]{2,3}(_[A-Z][a-z]{3})?(_[A-Z]{2})?$`)
	drivePattern    = regexp.MustCompile(`^[A-Za-z]:`)
)

// Paths (WIRE.md §2) and the file set scan (API.md O2).
const (
	sep          = "/"
	backslash    = `\`
	parentSeg    = ".."
	currentSeg   = dot
	rootMark     = "@"
	hiddenPrefix = dot
	nameSep      = dot
	allBelow     = "..."
	relPrefix    = "./"
)

// uncPrefix starts a UNC share; driveLen is a drive letter volume's length, both volumeOf parses as text, never through the OS.
const (
	uncPrefix = "//"
	driveLen  = 2
	queryHost = "?" // `//?/` and `//./` start a device path, which is no volume
)

// devicePrefixes start a device path, a link target with no path the bounds can judge (DECISIONS 419).
var devicePrefixes = [...]string{uncPrefix + queryHost + sep, uncPrefix + dot + sep}

// Texts of Go errors.
const (
	fmtWrap    = "%w"
	unknownSep = ": "
)

// MaxSymlinkHops bounds evalSymlinksOS's own walk, an acyclic but excessively long chain reported as a loop too, as the OS itself does.
const MaxSymlinkHops = 40

// identPattern is the shape of an IDENT, reserved words aside (GRAMMAR.md §2.3).
var identPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// segmentPattern is the lowerCamel convention of a package segment (GRAMMAR.md §9.2).
var segmentPattern = regexp.MustCompile(`^[a-z][A-Za-z0-9]*$`)

// The kinds of a template's parts: literal text, and the placeholders {dir} and {dotted} (GRAMMAR.md §7.1).
const (
	partText partKind = iota
	partDir
	partDotted
)

var placeholders = map[string]partKind{"{dir}": partDir, "{dotted}": partDotted}

// emitTargets are the targets an out_templates entry may name (SHELL.md SH-02 for bash and env).
var emitTargets = map[string]bool{"go": true, "cpp": true, "c": true, tsTarget: true, bashTarget: true, envTarget: true, "json": true, "bin": true, "view": true, "text": true}

// The targets whose template must end as their files do.
const (
	tsTarget   = "ts"
	bashTarget = "bash"
	envTarget  = "env"
)

// The endings of those targets' files; a placeholder is marked, in the text an ending is judged on, by a
// character no ending holds (SHELL.md SH-02).
const (
	shEnding           = dot + "sh"
	envEnding          = dot + envTarget
	envWordMark        = envEnding + dot
	placeholderMark    = "{"
	envWordPunct       = "_-"
	placeholderStandIn = "x"
	portablePunct      = "._-/"
)
