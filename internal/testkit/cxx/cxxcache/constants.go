package cxxcache

import "regexp"

const (
	// format names the layout and the key's recipe; a change to either changes it.
	format = "v3"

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
	cwdEnv     = "PWD"
	pathEnv    = "PATH"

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
	precompiled = ".gch"
	preprocess  = "-E"
	showSearch  = "-v"
	dryRun      = "-###"
	printProg   = "-print-prog-name="
	statFmt     = "%s %d %d"

	// driverMark and programsMark name, in a gcc's text, the driver that really runs and where collect2 looks for a linker.
	driverMark   = "COLLECT_GCC="
	programsMark = "COMPILER_PATH="
	collector    = "collect2"
	linkerName   = "ld"

	libraryFlag   = "-L"
	emulationFlag = "-m"
	sysrootFlag   = "--sysroot="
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

// plainFlags are the exact arguments known to change nothing but the bytes a compile writes.
var plainFlags = map[string]bool{
	CompileOnly: true, assembly: true, SyntaxOnly: true, "-nostdlibinc": true, "-pthread": true,
	"-O0": true, "-O1": true, "-O2": true, "-O3": true, "-Os": true, "-Ofast": true,
	"-ffreestanding": true, "-fPIC": true, "-fno-pic": true, "-fdata-sections": true, "-ffunction-sections": true,
	"-fno-common": true, "-fno-stack-protector": true, "-fno-exceptions": true, "-fno-omit-frame-pointer": true,
	"-ffast-math": true, "-ffinite-math-only": true, "-funsafe-math-optimizations": true, "-freciprocal-math": true,
	"-fassociative-math": true, "-fno-signed-zeros": true, "-fno-trapping-math": true, "-fno-math-errno": true, "-frounding-math": true,
	"-march=x86-64-v3": true, "-mgeneral-regs-only": true, "-mcpu=cortex-m4": true, "-mfpmath=387": true, "-mfpmath=sse": true,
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

// toolNames are the programs a driver runs to compile, located with -print-prog-name, and linkNames those that link; clang
// runs itself, and names itself when asked what it would run. linkerNames are what collect2 looks for.
var (
	toolNames   = []string{"cc1", "cc1plus", "as"}
	linkNames   = []string{collector, linkerName}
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
var unstableMarks = []string{"__DATE__", "__TIME", asksMark, "__has_embed", ".incbin", "mbed"}

var (
	// tempRoot is a directory of one run: the first element, and each below it ending in a number (t.TempDir, os.MkdirTemp).
	tempRoot = regexp.MustCompile(`^[^/]+(?:/[^/]*[0-9]{3,})*(?:/|$)`)
	// unstable matches text whose compile depends on more than the bytes read: the clock, a file no channel names, a __has_include of a macro.
	unstable = regexp.MustCompile(`__DATE__|__TIME__|__TIMESTAMP__|\.incbin|#\s*embed|__has_embed|__has_include(_next)?\s*\(\s*[^<"\s]`)
	// hidden matches a __has_include whose header hasInclude cannot see: one split from it, or one another name stands for.
	hidden = regexp.MustCompile(`__has_include(_next)?\s*(\\|/\*.*\()|#\s*define\s([^\n\\]|\\\s*\n|\\.)*__has_include(_next)?\s*([^\s(\w]|\n|$)`)
	// hasInclude captures the header a __has_include asks for: one that appears later changes the compile.
	hasInclude = regexp.MustCompile(`__has_include(?:_next)?\s*\(\s*[<"]([^>"]+)[>"]`)
	// words are the arguments of a command line a driver prints, quoted or not; escaped is a character a quoted one escapes.
	words   = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|\S+`)
	escaped = regexp.MustCompile(`\\(.)`)
	// scriptDir captures a directory of a linker's own script.
	scriptDir = regexp.MustCompile(`SEARCH_DIR\("([^"]*)"\)`)
)
