package cc

import (
	"regexp"

	"github.com/fantasim/canonlang/internal/testkit/cxx/cxxcache"
)

const (
	gccName     = "gcc"
	clangName   = "clang"
	gxxName     = "g++"
	sizeName    = "size"
	nmName      = "nm"
	readelfName = "readelf"

	// TrapSymbol is the one undefined symbol a hosted object may have (CODEGEN.md §8a.8 CS-34).
	TrapSymbol = "abort"

	std99        = "-std=c99"
	std11        = "-std=c11"
	std17        = "-std=c17"
	std23        = "-std=c23"
	stdCXX17     = "-std=c++17"
	stdCXX20     = "-std=c++20"
	noCommon     = "-fno-common"
	keySep       = "\x00"
	noProtector  = "-fno-stack-protector"
	freestanding = "-ffreestanding"
	noStdlibInc  = "-nostdlibinc"
	noPIC        = "-fno-pic"
	generalRegs  = "-mgeneral-regs-only"
	cortexM4     = "-mcpu=cortex-m4"
	syntaxOnly   = cxxcache.SyntaxOnly
	compileOnly  = cxxcache.CompileOnly
	outFlag      = cxxcache.OutFlag
	sizeAll      = "-A"
	nmUndefined  = "-u"
	readelfWide  = "-SW"
	wrapFlag     = "-Wl,--wrap=malloc,--wrap=calloc,--wrap=realloc,--wrap=free"
	targetFlag   = "--target="

	targetX86_64        = targetFlag + "x86_64-linux-gnu"
	targetI386          = targetFlag + "i386-linux-gnu"
	targetPowerpc       = targetFlag + "powerpc-linux-gnu"
	targetM4            = targetFlag + "thumbv7em-none-eabi"
	targetAArch64       = targetFlag + "aarch64-none-elf"
	targetAArch64Hosted = targetFlag + "aarch64-linux-gnu"

	probeSource    = "canon_probe.c"
	probeSourceCXX = "canon_probe.cpp"
	cxxSuffix      = "++"
	probeText      = "#include <stdint.h>\nint canon_probe(void);\nint canon_probe(void) { return (int)UINT8_MAX; }\n"
	wrapSource     = "canon_wrap.c"
	driverName     = "canon_driver"
	objectSuffix   = cxxcache.ObjectExt
	filePerm       = 0o644

	lineSep      = "\n"
	totalName    = "Total"
	hexBase      = 16
	decBase      = 10
	sizeBits     = 64
	sectionField = 2
	sizeField    = 1
	relPrefix    = ".rel"
	relaPrefix   = ".rela"
	nameSep      = "."

	droppedFmt    = "%s: %s cannot build a trivial C translation unit with its flags; row dropped (%v):\n%s"
	optionalFmt   = "%s: optional row dropped, no target or headers for it (%v):\n%s"
	writeFmt      = "probe source: %w"
	sizeGroup     = 2
	buildFmt      = "%w: %v\n%s"
	runFmt        = "%w\n%s"
	linuxOS       = "linux"
	notLinuxFmt   = "host is %s, not linux: the C harness serves Linux hosts only"
	notReadFmt    = "the host's C objects are not ELF files readelf reads (%v):\n%s"
	elfDirPattern = "canon-cc-elf-*"
	probeObject   = "canon_probe.o"
	readelfHeader = "-h"
	failedFmt     = "%s %s: %v\n%s"

	cortexM4Row      = "freestanding clang cortex-m4"
	freestandingName = "freestanding clang "
	noRowMsg         = "no row "
	targetArmv7m     = targetFlag + "armv7m-none-eabi"
	targetRiscv32    = targetFlag + "riscv32-unknown-elf"
	// nmDefinedFields are a defined symbol's line of nm: address, type and name.
	nmDefinedFields = 3
	nmExternal      = "-g"

	// sharedRead is the body of canon_c_bin.h's 32-bit read, which every wider read of a file goes through.
	sharedRead = "    return (uint32_t)p[0] | (uint32_t)p[1] << 8 | (uint32_t)p[2] << 16 | (uint32_t)p[3] << 24;\n"

	// byteType is a C type of one byte; castStars the stars and qualifiers that close a pointer cast, one level or more.
	byteType  = `(?:char|u?int8_t)`
	castQuals = `(?:(?:const|volatile|signed|unsigned|struct|union|enum)\s+)*`
	castStar  = `\*\s*(?:(?:const|volatile|restrict)\s*)*`
	// byteCast is a cast to a pointer to bytes, one level deep.
	byteCast = `\(\s*` + castQuals + byteType + `(?:\s+(?:const|volatile))*\s*` + castStar + `\)`

	// rawCast is a cast to a pointer to the bytes of a file, not to text.
	rawCast = `\(\s*(?:(?:const|volatile)\s+)*(?:unsigned\s+char|u?int8_t)(?:\s+(?:const|volatile))*\s*` + castStar + `\)`

	// binHeaderName matches the runtime's header (ADR-0031 §5.4).
	binHeaderName = `^canon_c_bin\.h$`

	// What ByteReads splits a generated file by and names a finding with.
	openBrace, closeBrace = "{", "}"
	statementSep          = ";"
	listSep               = ","
	castName              = "read of a cast to bytes: "
	readName              = " is read: "

	// A name declared there, alone or as a member; unary is a `*` no type and no other `*` stands before.
	localName  = `\b%s\b`
	memberName = `(?:\.|->)\s*%s\b`
	// declStars and declName are a declarator's groups in reDeclarator.
	declStars = 1
	declName  = 2
	// copyName and copyFrom are reCharCopy's groups.
	copyName = 1
	copyFrom = 2
	unary    = `(?:^|[^\w\s*]|\breturn)\s*`
	// The reads through a pointer to bytes, and through a pointer to such a pointer: a member's object stands before it.
	object     = `(?:[A-Za-z_]\w*(?:\[[^\]]*\])?)?`
	deref      = `(?m)` + unary + `\*\s*(?:(?:\+\+|--)\s*)?(?:\(\s*)*` + object
	derefTwice = `(?m)` + unary + `\*\s*(?:\(\s*)?\*\s*(?:\(\s*)*` + object
	parenDeref = `\(\s*\*\s*` + object
	indexed    = `\s*(?:\+\+|--)?\s*\[`
	// sumIndexed closes an index of a sum in parentheses, no call's argument; offsetBy opens an index by the pointer.
	sumOpen      = `(?m)(?:^|[^\w\s]|\breturn)\s*\(\s*` + object
	sumIndexed   = `\s*[+-][^()]*\)\s*\[`
	offsetBy     = `\b\d\w*\s*\[\s*` + object
	indexedClose = `\s*\)\s*\[`
	twoIndexes   = `\s*\[[^\]]*\]\s*\[`
	// voidKept is a void pointer given one: it converts on to any other pointer without a cast.
	voidKept     = `\bvoid(?:\s+const)?\s*\*\s*(?:const\s+)?\w+\s*=\s*` + object
	statementEnd = `\s*[;+)]`
)

// reFloatByValue is a header's function that gives a double or a float.
var reFloatByValue = regexp.MustCompile(`(?m)^(static inline )?(double|float) \w+\(`)

// reSection is a line of readelf -SW: the section's name, then its size in hex.
var reSection = regexp.MustCompile(`\]\s+(\S+)\s+\S+\s+[0-9a-f]+\s+[0-9a-f]+\s+([0-9a-f]+)`)

// Warnings is the warning promise of CODEGEN.md §9 valid for C and C++ alike, ending in -Werror; cWarnings are the two C alone takes.
var (
	Warnings = []string{
		"-Wall", "-Wextra", "-Wpedantic", "-Wconversion", "-Wsign-conversion", "-Wshadow",
		"-Wcast-qual", "-Wundef", "-Wdouble-promotion", "-Wvla", "-Werror",
	}
	cWarnings = []string{"-Wstrict-prototypes", "-Wmissing-prototypes"}
)

// dataNames are the sections a mutable, initialised or dynamically relocated value would occupy (DECISIONS 728, 740): .data.rel.ro is a .data form.
var dataNames = []string{".data", ".bss", ".tdata", ".tbss", ".init_array", ".fini_array"}
