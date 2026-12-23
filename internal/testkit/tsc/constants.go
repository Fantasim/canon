package tsc

import "time"

const (
	// compileTimeout bounds one run of a compiler.
	compileTimeout = 5 * time.Minute
	// sharedOut is the pattern of the directory a shared compile writes into.
	sharedOut = "tsc-shared-*"
	// modulePattern is a line only a module holds, globalPattern a text that reaches past its own module.
	modulePattern = `(?m)^(import|export)\b`
	globalPattern = `\bdeclare\s+(global|module|namespace)\b|(?m)^\s*///\s*<`

	noStartFmt = "start %s: %w"

	slash   = "/"
	indents = " \t"
	flagSep = " "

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

// compilers are the TypeScript compilers of tools/tsc: the 5.0 floor and the current release, by their npm alias.
var compilers = []string{"typescript5", "typescript-latest"}
