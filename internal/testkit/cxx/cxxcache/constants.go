package cxxcache

import "regexp"

const (
	// format names the layout and the key's recipe; a change to either changes it.
	format = "v5"

	listsDir   = "lists"
	resultsDir = "results"
	stageDir   = "stage"
	workDir    = "canon-cxxcache-*"
	outName    = "out"
	metaName   = "meta.json"
	fanOut     = 2
	dirPerm    = 0o755
	filePerm   = 0o644
	execBits   = 0o111

	// sunEnv makes gcc name every header it reads, as make rules; the two below make clang do it, one a line.
	sunEnv           = "SUNPRO_DEPENDENCIES"
	printHeadersEnv  = "CC_PRINT_HEADERS"
	printHeadersFile = "CC_PRINT_HEADERS_FILE"
	depsOutputEnv    = "DEPENDENCIES_OUTPUT"
	tmpEnv           = "TMPDIR"
	envSet           = "1"
	envSep           = "="

	sunName    = "gcc.d"
	headerName = "clang.txt"
	linkName   = "link.d"
	linkerFlag = "-Wl,"
	linkDeps   = linkerFlag + "--dependency-file="
	// asFound makes gcc name a system header by the path it was found by, not by a shorter one a link leads to.
	asFound = "-fno-canonical-system-headers"
	cwdEnv  = "PWD"
	pathEnv = "PATH"

	// CompileOnly, SyntaxOnly, OutFlag and ObjectExt are the arguments and the suffix the C harness shares.
	flagMark    = "-"
	OutFlag     = "-o"
	includeFlag = "-I"
	systemFlag  = "-isystem"
	langFlag    = "-x"
	CompileOnly = "-c"
	assembly    = "-S"
	SyntaxOnly  = "-fsyntax-only"
	ObjectExt   = ".o"
	objectToken = "$OBJECT"
	rootToken   = "$ROOT"
	moduleToken = "$MODULE"
	workToken   = "$WORK"
	drawnName   = `[^\s"]*`
	quote       = "\""
	moduleMark  = "/go.mod"

	up          = ".."
	here        = "."
	slash       = "/"
	lineSep     = "\n"
	ruleSep     = ": "
	listSep     = ":"
	searchOpen  = "search starts here:"
	searchEnd   = "End of search list."
	asksMark    = "__has_include"
	asksNext    = asksMark + "_next"
	rawString   = "R\""
	answered    = "1 " // stands for a test or a call already read; the blank keeps it off the next word
	trigraph    = "??/"
	splice      = '\\'
	blanks      = " \t\v\f\r"
	carriage    = "\r"
	archive     = "!<arch>"
	thinArchive = "!<thin>"
	precompiled = ".gch"
	preprocess  = "-E"
	showSearch  = "-v"
	dryRun      = "-###"
	printProg   = "-print-prog-name="
	statFmt     = "%q %q %d %d %d %d"
	fileKind    = "file"
	dirKind     = "directory"
	otherKind   = "other"

	// driverMark and programsMark name, in a gcc's text, the driver that really runs and where collect2 looks for a linker.
	driverMark   = "COLLECT_GCC="
	programsMark = "COMPILER_PATH="
	collector    = "collect2"
	linkerName   = "ld"

	libraryFlag   = "-L"
	emulationFlag = "-m"
	sysrootFlag   = "--sysroot="
	fuseFlag      = "-fuse-ld="
	bfdName       = "bfd"
	bfdLinker     = "ld.bfd"
	optionsMark   = "@"
	rootMark      = "="
	printSysroot  = "--print-sysroot"
	printScript   = "--verbose"
	// lldMark is in lld's version: it has no directory of its own, where GNU ld prints its script's.
	lldMark     = "LLD"
	staticExt   = ".a"
	sharedExt   = ".so"
	pluginsDir  = "/bfd-plugins"
	siblingLibs = "/../lib"

	runPathEnv    = "LD_RUN_PATH"
	libraryEnv    = "LD_LIBRARY_PATH"
	preloadEnv    = "LD_PRELOAD"
	auditEnv      = "LD_AUDIT"
	preloadFile   = "/etc/ld.so.preload"
	loaderCache   = "/etc/ld.so.cache"
	includeWord   = "include"
	commentMark   = "#"
	hardwareDir   = "/glibc-hwcaps"
	loaderVar     = "$"
	zeroByte      = "\x00"
	originVar     = "$ORIGIN"
	originBraced  = "${ORIGIN}"
	preloadSplits = ": \t\n"
	loaderSep     = ";"
)

// compilers are the commands whose arguments the package reads, by file name; the value is a word -x takes for an empty file.
var compilers = map[string]string{
	"g++": "c++", "clang++": "c++", "clang++-libcxx": "c++",
	"gcc": "c", "clang": "c",
}

// languages are the values of -x a cached compile may give.
var languages = map[string]bool{"c": true, "c++": true}

// sourceExts are the files a compile reads as source.
var sourceExts = map[string]bool{".c": true, ".cc": true, ".cpp": true}

// plainFlags are the exact arguments known to change nothing but the bytes a compile writes. -g is not one: its
// output names the compile's directory, a test's own, so no result of it would be kept.
var plainFlags = map[string]bool{
	CompileOnly: true, assembly: true, SyntaxOnly: true, "-nostdlibinc": true, "-pthread": true,
	"-O0": true, "-O1": true, "-O2": true, "-O3": true, "-Os": true, "-Ofast": true,
	"-ffreestanding": true, "-fPIC": true, "-fno-pic": true, "-fdata-sections": true, "-ffunction-sections": true,
	"-fno-common": true, "-fshort-enums": true, "-fno-stack-protector": true, "-fno-exceptions": true, "-fno-omit-frame-pointer": true,
	"-ffast-math": true, "-ffinite-math-only": true, "-funsafe-math-optimizations": true, "-freciprocal-math": true,
	"-fassociative-math": true, "-fno-signed-zeros": true, "-fno-trapping-math": true, "-fno-math-errno": true, "-frounding-math": true,
	"-march=x86-64-v3": true, "-mgeneral-regs-only": true, "-msoft-float": true, "-mcpu=cortex-m4": true, "-mfpmath=387": true, "-mfpmath=sse": true,
	"-Wl,--wrap=malloc,--wrap=calloc,--wrap=realloc,--wrap=free": true,
}

// prefixFlags are the argument families known by their first letters; none may hold a comma (-Wl, -Wp, -Wa) but -fsanitize.
var prefixFlags = []*regexp.Regexp{
	regexp.MustCompile(`^-std=(c|c\+\+|gnu|gnu\+\+)[0-9a-z]+$`),
	regexp.MustCompile(`^-W[a-z][a-z0-9+=-]*$`),
	regexp.MustCompile(`^-[DU]\w+(=[-\w."]*)?$`),
	regexp.MustCompile(`^-ffp-contract=(off|on|fast)$`),
	regexp.MustCompile(`^-f(no-)?sanitize(-recover)?=[a-z,-]+$`),
	regexp.MustCompile(`^--target=[\w-]+$`),
}

// envExact and envPrefixes are the variables a compiler, an assembler or a linker reads. PATH is not one: it only picks the
// programs, which the identity describes, and a session's own directory in it would keep two sessions from sharing.
var (
	envExact = map[string]bool{
		"CPATH": true, "C_INCLUDE_PATH": true, "CPLUS_INCLUDE_PATH": true, "LIBRARY_PATH": true, "COMPILER_PATH": true,
		"SOURCE_DATE_EPOCH": true, "LANG": true, "LANGUAGE": true, "SDKROOT": true, "MACOSX_DEPLOYMENT_TARGET": true,
		"LDEMULATION": true, "TERM": true, "NO_COLOR": true, "QA_OVERRIDE_GCC3_OPTIONS": true,
	}
	envPrefixes = []string{"GCC_", "CLANG_", "CCC_", "CC_", "LC_", "LD_", "COLLECT_"}
)

// dirLists are the variables that name directories, which the questions, put from another directory, read as they are.
var dirLists = []string{"CPATH", "C_INCLUDE_PATH", "CPLUS_INCLUDE_PATH", "LIBRARY_PATH", "COMPILER_PATH"}

// toolNames are the programs a driver runs to compile, located with -print-prog-name; clang runs itself, and names itself
// when asked what it would run. linkerNames are what collect2 looks for.
var (
	toolNames   = []string{"cc1", "cc1plus", "as"}
	linkerNames = []string{"real-ld", "collect-ld", linkerName}
)

// loaderDirs are the directories a loader searches whatever its configuration, and loaderConfigs the files naming those a
// linker searches for what a library needs.
var (
	loaderDirs    = []string{"/lib", "/usr/lib", "/lib64", "/usr/lib64"}
	loaderConfigs = []string{"/usr/etc/ld.so.conf", "/etc/ld.so.conf"}
)

// pathOpeners are what stands before a directory's name in an #include.
var pathOpeners = []string{slash, "\"", "<"}

// unstableMarks are words every match of unstable holds one of.
var unstableMarks = []string{"__DATE__", "__TIME", "__has_embed", ".inc", "mbed", trigraph}

// asksPieces are what one of the two halves of the word, cut anywhere for a paste, holds. A paste of three parts is not seen.
var asksPieces = []string{"__has", "_include"}

var (
	// tempRoot is a directory of one run: the first element, and each below it ending in a number (t.TempDir, os.MkdirTemp).
	tempRoot = regexp.MustCompile(`^[^/]+(?:/[^/]*[0-9]{3,})*(?:/|$)`)
	// unstable matches text whose compile depends on more than the bytes read: the clock, a file no channel names, a splice only some languages read.
	unstable = regexp.MustCompile(`__DATE__|__TIME__|__TIMESTAMP__|\.incbin|\.include\b|(?:#|%:|\?\?=)(?:\s|/\*(?:[^*]|\*+[^*/])*\*+/)*embed|__has_embed|\?\?/`)
	// remarks matches an #error and a comment that starts its line or follows an #endif: they ask for nothing. /*/ may end one opened above.
	remarks = regexp.MustCompile(`(?m)^[ \t]*(?:#[ \t]*(?:else|endif)[ \t]*)?(?:/\*(?:\*+/|(?:[^*/]|\*+[^*/])(?:[^*]|\*+[^*/])*\*+/)|//(?:[^*\n]|\*+[^*/\n])*\**$)|^[ \t]*#[ \t]*error\b(?:[^*\n]|\*+[^*/\n])*\**$`)
	// condition matches the start of an #if or an #elif, constant a macro without parameters that is one call for a plain name.
	condition = regexp.MustCompile(`^[ \t]*#[ \t]*(?:el)?if\b`)
	constant  = regexp.MustCompile(`^[ \t]*#[ \t]*define[ \t]+\w+[ \t]+__has_include(?:_next)?[ \t]*\([ \t]*(?:<(?:/?[\w.+-])+>|"[^"]*")[ \t]*\)[ \t]*$`)
	// call captures the header a __has_include asks for, by its own name; an absolute one is not looked up in a directory.
	call = regexp.MustCompile(`\b__has_include(?:_next)?[ \t]*\([ \t]*(?:<([^/>][^>]*)>|"([^/"][^"]*)")[ \t]*\)`)
	// defined matches a condition's test whether a name exists, not stuck to a word; tested a line that is one, and libstdc++'s has_ templates, no call.
	defined = regexp.MustCompile(`\bdefined[ \t]*(?:\([ \t]*\w+[ \t]*\)\B|[ \t]\w+)`)
	tested  = regexp.MustCompile(`^[ \t]*#[ \t]*ifn?def[ \t]+\w+|\bstruct[ \t]+__has_##\w+[ \t]*[:<]`)
	// applied matches a macro with arguments, whatever its name ends in: a letter, a dollar, the brace of an escaped one.
	applied = regexp.MustCompile(`[\w$}[:^ascii:]](?:\s|/\*(?:[^*]|\*+[^*/])*\*+/)*\(`)
	// words are the arguments of a command line a driver prints, quoted or not; escaped is a character a quoted one escapes.
	words   = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|\S+`)
	escaped = regexp.MustCompile(`\\(.)`)
	// scriptDir captures a directory of a linker's own script.
	scriptDir = regexp.MustCompile(`SEARCH_DIR\("([^"]*)"\)`)
)
