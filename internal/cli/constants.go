package cli

import (
	"time"

	canon "github.com/fantasim/canonlang/api"
)

// Exit codes (CLI.md §2.5).
const (
	exitOK          = 0
	exitErrors      = 1
	exitUsage       = 2
	exitInternal    = 3
	exitWarnings    = 4
	exitInterrupted = 130
)

// Command names (CLI.md §1).
const (
	cmdCheck   = "check"
	cmdDecode  = "decode"
	cmdBuild   = "build"
	cmdInit    = "init"
	cmdNew     = "new"
	cmdVersion = "version"
	cmdTest    = "test"
	cmdExplain = "explain"
	cmdFmt     = "fmt"
	cmdRefs    = "refs"
	cmdGraph   = "graph"
	cmdLint    = "lint"
	cmdEdit    = "edit"
	cmdRename  = "rename"
	cmdLSP     = "lsp"
	cmdGuide   = "guide"
	cmdLock    = "lock"
	cmdHelp    = "help"
)

// guidePointer ends the help output (DECISIONS 322).
const guidePointer = "more: canon guide"

// Flags (CLI.md §2.3, §3.1, §3.4).
const (
	flagProject     = "project"
	flagRoot        = "root"
	flagFormat      = "format"
	flagQuiet       = "quiet"
	flagQuietShort  = "q"
	flagMaxWarnings = "max-warnings"
	flagName        = "name"
	flagTarget      = "target"
	flagCheck       = "check"
	flagAdopt       = "adopt"
	flagOnlyRoot    = "only-root"
	flagLayer       = "layer"
	flagColor       = "color"
	flagLang        = "lang"
	flagRun         = "run"
	flagVerbose     = "v"
	flagDepth       = "depth"
	flagDiff        = "diff"
	flagJSONSources = "json-sources"
	flagWatch       = "watch"
	flagEditLayer   = "edit-layer"
	flagDryRun      = "dry-run"
	flagFix         = "fix"
	formatText      = "text"
	formatJSON      = "json"
	rootAssign      = "="
	endOfFlags      = "--"
	unlimited       = -1
)

const (
	usageProject     = "project root (default: search upward from the current directory)"
	usageRoot        = "use `name=dir` for a declared root; repeatable"
	usageFormat      = "output `format`: text or json"
	usageQuiet       = "print errors only"
	usageMaxWarnings = "exit with code 4 when there are more than `n` warnings"
	usageName        = "project `name` (default: the directory's name)"
	usageTarget      = "emit only this `target` (go, cpp, ts, json, bin, bash, env, view, text); repeatable"
	usageCheck       = "write nothing; exit 1 if any output or lock would change"
	usageAdopt       = "take over the hand-written file at `path` (repeatable)"
	usageOnlyRoot    = "write only the outputs under the consumer root `name`, nothing of the project"
	usageLayer       = "apply the layer `name`; repeatable, applied in order"
	usageColor       = "colour text output: `when` is auto, always or never (auto: a terminal, unless NO_COLOR is set)"
	usageLang        = "`code` of the language of translated check messages (default: the source language)"
	usageRun         = "run only the tests whose name matches the RE2 `regex`"
	usageVerbose     = "also print each passing test"
	usageDepth       = "print parts `n` levels deep (default: every part)"
	usageFmtCheck    = "write nothing; list the files that are not formatted and exit 1"
	usageDiff        = "print the changes instead of writing"
	usageEditLayer   = "send edits to the layer `name` (Options.EditLayer)"
	usageDryRun      = "write nothing; print what would change"
	usageFix         = "also print, first, the canon edit request of each finding one request fixes"
	usageWatch       = "run again after every change, printing what changed"
	usageJSONSources = "also normalize the JSON files read by load to the canonical JSON layout"
)

// usageText lists the commands; the flags follow it (CLI.md §1).
const usageText = `usage: canon <command> [arguments] [flags]

commands:
  build [packages...]   check, then write the outputs of packages
  check [packages...]   parse and check packages, print findings
  decode <file> [pkgs]  print the value a binary data file holds, as JSON
  edit [request.json]   apply an edit request (JSON) from the file or stdin
  explain <path>        print a value, its type and where each part was set
  fmt [paths...]        rewrite sources in the canonical layout
  graph                 list the reference graph: every node and edge, grouped
  guide [topic]         print the agent guide: the index, or one topic
  help                  print this usage
  init                  create project.canon in the current directory
  lint [packages...]    list the advisory lints of packages as JSON lines
  lock check [pkgs...]  verify canon.lock against the sources, no build
  lsp                   run the language server on stdin and stdout
  new <package>         create a package directory with a first file
  refs <path>           list every place that references an entry or member
  rename <name> <new>   rename a Canon name and everything that names it
  test [packages...]    run the test blocks of packages
  version               print the compiler, language and format versions

flags:
`

// buildTargets are the target words --target accepts, in the report's group order (CLI.md §3.4): go, cpp, ts, json, bin, bash, env, view, text.
var buildTargets = [...]canon.Target{canon.TargetGo, canon.TargetCpp, canon.TargetTS, canon.TargetJSON, canon.TargetBin, canon.TargetBash, canon.TargetEnv, canon.TargetView, canon.TargetText}

// Output of version (CLI.md §3.14, IMPLEMENTATION-PLAN.md §8.5).
const (
	versionFormat = "canon %s (%s)\nlanguage %s\nformats %s, %s, %s, %s\n"
	unknownCommit = "unknown"
	listSep       = ", "
)

// Files init and new write (CLI.md §3.1, §3.2).
const (
	gitignoreFile = ".gitignore"
	cacheIgnore   = ".canon/"
	initFormat    = "project %s {\n  canon: \"%s\"\n  roots {}\n  languages: [en]\n}\n"
	newFormat     = "/// Describe package %s here.\npackage %s\n"
	filePerm      = 0o666 // a plain create's mode before the umask: the kernel applies it (handoff 2026-10-07 A2)
	dirPerm       = 0o777 // idem, for a directory
	lineBreak     = "\n"
	pathSep       = "/"
	dotSep        = "."
	parentDir     = ".."
)

// The note of a writer waiting for another's lock, on standard error (DECISIONS 352).
const (
	fmtWaiting        = "waiting for the writer lock of package %s, held by %s"
	fmtWaitingUnknown = "waiting for the writer lock of package %s"
)

// canon build's own text report (IMPLEMENTATION-PLAN.md §8.5).
const (
	fmtAdopting        = "adopting %s"
	targetHeaderSuffix = ":"
	outputIndent       = "  "
	lockHeader         = "lock:"
	stalePathPrefix    = "stale "
)

// canon test's text report (CLI.md §3.5, API.md F15).
const (
	fmtTestHead    = "%s  %s:%d  %s"
	fmtAt          = "%s:%d  %s"
	fmtFindingText = "%s[%s]  %s"
	fmtTestSummary = "%d passed, %d failed (%s)"
	fmtMillis      = "%d ms"
	fmtSeconds     = "%.1f s"
	tenthSecond    = 100 * time.Millisecond
	testFail       = "FAIL"
	testOK         = "ok"
	labelExpected  = "expected:"
	labelGot       = "got:"
	gotNoFinding   = "no finding"
	fmtPoisoned    = "reads poisoned %s"
	opEqual        = "=="
	wordSep        = " "
	statusPass     = "pass"
	statusFail     = "fail"
)

// canon explain's text (CLI.md §3.7): the head line, the origin columns and their details.
const (
	fmtExplainHead = "%s = %s"
	fmtFileLine    = "%s:%d"
	fmtFrame       = "  in %s (%s:%d)"
	fmtMoreFrames  = "  (%d more frames)"
	fmtInputFrom   = "input from env %s"
	labelSetBy     = "set by"
	labelLoaded    = "loaded"
	layerWord      = "layer "
	pointerMark    = "#"
	rowWord        = "row "

	vmRecord   = "record" // the view model's kinds of a type expression (VIEWMODEL.md §12.3)
	vmVariant  = "variant"
	vmOptional = "optional"

	pkgMark       = ':'
	fieldMark     = '.'
	lineBreakRune = '\n'
	escapeByte    = '\\'
	newlineLetter = 'n' // a line break written `\n` in a one-line detail
)

// canon refs' text (CLI.md §3.8): the count line and one line per reference.
const (
	fmtRefsHead  = "%s is referenced %d %s"
	fmtRefLine   = "%s:%d  %s  %s"
	fmtQualified = "%s:%s"
	wordTime     = "time"
	wordTimes    = "times"
)

// --watch (CLI.md §3.3, §3.4, IMPLEMENTATION-PLAN.md §8.1): the cycle header, the fixed line, the JSON `change` member, the events kept waiting.
const (
	fmtWatchHead   = "-- %d files changed, %d packages re-checked"
	fmtWatchFixed  = "fixed: %s[%s]"
	fmtWatchAt     = "%s:%d:%d"
	fmtWatchChange = ",\"change\":%q}"
	watchAdded     = "added"
	watchRemoved   = "removed"
	watchBlank     = ""
	watchUnsettled = "-- outputs did not settle; waiting for a change"
	watchQueue     = 16
)

// originLabels are the origins CLI.md §3.7 names otherwise than API.md's OriginKind.
var originLabels = map[canon.OriginKind]string{
	canon.OriginLayer: labelSetBy, canon.OriginJSON: labelLoaded, canon.OriginCSV: labelLoaded,
	canon.OriginDefines: labelLoaded, canon.OriginText: labelLoaded,
}

// originDetails writes each origin's detail column (CLI.md §3.7).
var originDetails = map[canon.OriginKind]func(*explainer, canon.Origin) string{
	canon.OriginLayer: layerDetail, canon.OriginLiteral: noDetail, canon.OriginJSON: pointerDetail,
	canon.OriginCSV: rowDetail, canon.OriginDefines: noDetail, canon.OriginText: noDetail,
	canon.OriginDefault: textDetail, canon.OriginSpread: sourceDetail, canon.OriginComputed: sourceDetail,
}

// Messages of the CLI itself: usage errors and failures that are not findings.
const (
	progName       = "canon"
	msgPrefix      = progName + ": "
	fmtArgs        = "%s: %w"
	fmtQuoted      = "%q: %w"
	fmtSelector    = "%w: %s"
	fmtSelectorWhy = "%w: %s: %w"
	fmtWrap        = "%w"
	msgInterrupted = "interrupted"
	msgReportBug   = "this is a bug in canon; please report it at https://github.com/fantasim/canonlang/issues"
)

// canon guide (CLI.md §3.17): the embedded directory, a topic's file extension, the topic printed without one.
const (
	guideDir        = "guide"
	guideExt        = ".md"
	guideIndex      = "index"
	fmtUnknownTopic = "%s: %q: %w: %s"
)

// canon edit's request key read by the command itself (CLI.md §3.15).
const keyEditLayer = "editLayer"

// renameArgs is the arguments canon rename takes: the name and the new name (CLI.md §3.16).
const renameArgs = 2

// editRefusals are the errors of API.md §15 that Edit returns with CLI exit 1: understood, then refused.
var editRefusals = [...]error{
	canon.ErrKeyExists, canon.ErrStableKey, canon.ErrNotEditable, canon.ErrStale, canon.ErrRejected,
	canon.ErrNotCanonical, canon.ErrPathCollision, canon.ErrOverlay, canon.ErrNameClash, canon.ErrSyntax,
}

// Unified diff hunk header fixing (CLI.md §3.6): go-udiff v0.4.1 drops the joined context lines from the new-side start.
const (
	hunkHeaderPattern = `^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@(.*)$`
	hunkMarker        = "@@"
	hunkHeaderGroups  = 6
	grpOldStart       = 1
	grpOldCount       = 2
	grpNewStart       = 3
	grpNewCount       = 4
	grpTail           = 5
	hunkDefaultCount  = 1
	decimalBase       = 10
)

// --color values (CLI.md §2.3) and the ANSI sequences of a finding's severity word and code.
const (
	colorAuto    = "auto"
	colorAlways  = "always"
	colorNever   = "never"
	ansiReset    = "\x1b[0m"
	ansiRed      = "\x1b[31m"
	ansiYellow   = "\x1b[33m"
	findingHead  = `(?m)^(error|warning)\[[A-Z][0-9]+\]`
	severityWarn = "warning"
)

// canon lock check (CLI.md §3.12): its one subcommand.
const subLockCheck = "check"

// colorModes are the words --color accepts (CLI.md §2.3).
var colorModes = [...]string{colorAuto, colorAlways, colorNever}

// canon graph's text (CLI.md §3.18): the head, a line per group and the example pairs.
const (
	fmtGraphHead       = "%d node%s, %d edge%s in %d group%s"
	fmtGraphGroup      = "%d  %s  %s -> %s"
	fmtGraphPair       = "%s -> %s"
	graphExampleIndent = "      "
	graphExamples      = 3
	pluralSuffix       = "s"
)

// canon decode (CLI.md §3.20).
const (
	// rootMarkArg is the mark of a display path under a declared root (CLI.md §2.1).
	rootMarkArg = "@"
)
