package tsc

import "time"

const (
	// compileTimeout bounds one run of a compiler.
	compileTimeout = 5 * time.Minute
	// sharedOut is the pattern of the directory a shared compile writes into.
	sharedOut = "tsc-shared-*"

	// blankText, lineComment and blockComment are what TypeScript skips between two words, trivia any one of them.
	blankText    = `[\s\v\x{85}\x{A0}\x{1680}\x{2000}-\x{200B}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}]`
	lineComment  = `//[^\n\r\x{2028}\x{2029}]*(?:[\n\r\x{2028}\x{2029}]|\z)`
	blockComment = `/\*[^*]*\*+(?:[^/*][^*]*\*+)*/`
	trivia       = `(?:` + blankText + `|` + lineComment + `|` + blockComment + `)`
	quotes       = "[\"'`]"

	// modulePattern is a text whose first statement is a static import or an export: import("x") and import a = N.b make no module.
	modulePattern = `\A` + trivia + `*(?:export(?:` + trivia + `|[{*])|import(?:` + trivia + `*["'{*]|` + trivia + `+(?:type` + trivia + `*[{*]|` +
		`(?:type` + trivia + `+)?[\p{L}\p{N}_$]+(?:` + trivia + `*,|` + trivia + `+from` + trivia + `*["']))))`
	// globalPattern is a text that may reach past its own module, in its code, a comment or a string: when in doubt, alone.
	globalPattern = `///.*<|\\u(?:00|\{0*)(?:6[1-9a-fA-F]|7[0-9aA])|\bglobal` + trivia + `*\{|\bas` + trivia + `+namespace\b|\bdeclare` + trivia + `+(?:global|module|namespace)\b|\bmodule` + trivia + `*(?:"[^"\n]*"|'[^'\n]*')`
	// importPattern is a word that names a file, the quote after it, the name and what ends it.
	importPattern = `\b(?:from|import|require)` + trivia + `*\(?` + trivia + `*(` + quotes + `)([^"'` + "`" + `\\\n]*)((?s:.)|\z)`

	noStartFmt = "start %s: %w"

	slash = "/"
	dot   = "."
	// nodePrefix begins the name of a module node itself holds.
	nodePrefix = "node:"
	indents    = " \t"
	flagSep    = " "

	// packageFile may send an import of its directory to another file; maxTreeEntries bounds the search for one.
	packageFile    = "package.json"
	maxTreeEntries = 4096
	// maxParentDirs bounds the walk up to tools/tsc, from a package directory or a worktree.
	maxParentDirs = 8

	toolsDir     = "tools/tsc"
	modulesDir   = "node_modules"
	typingsDir   = "@types"
	compilerPath = "bin/tsc"
	nodeName     = "node"
	noNodeMsg    = "node not found on PATH"
	oneTscMsg    = "CANON_REQUIRE_TS needs both TypeScript compilers of tools/tsc (typescript5 and typescript-latest)"
	noTscMsg     = "no TypeScript compiler under tools/tsc/node_modules (run npm ci in tools/tsc)"

	flagNoEmit      = "--noEmit"
	flagListFiles   = "--listFiles"
	flagOutDir      = "--outDir"
	flagRootDir     = "--rootDir"
	flagStrict      = "--strict"
	flagNoUnused    = "--noUnusedLocals"
	flagTarget      = "--target"
	flagModule      = "--module"
	flagResolution  = "--moduleResolution"
	flagTypes       = "--types"
	flagTypeRoots   = "--typeRoots"
	valueTarget     = "ES2020"
	valueModule     = "ES2020"
	valueResolution = "Bundler"
	valueNodeTypes  = "node"
)

// placeFields are the fields of a package.json that say which file an import of its directory or its name means.
var placeFields = []string{"types", "typings", "typesVersions", "main", "module", "exports", "imports"}

// compilers are the TypeScript compilers of tools/tsc: the 5.0 floor and the current release, by their npm alias.
var compilers = []string{"typescript5", "typescript-latest"}
