package progen_test

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

// The binary data suites' sizes, ADR-0028 §9.10's: short runs of 3 and 4 cases, 8 programs a batch, 256 mutants.
const (
	testBinData       = "TestBinData"
	testBinReaders    = "TestBinReaders"
	suiteBinData      = "bindata"
	suiteBinReaders   = "binreaders"
	shortBinData      = 3
	shortBinReaders   = 4
	binBatch          = 8
	binMutants        = 64
	binPkgPrefix      = "b"
	binFns            = ".fns"
	binTemplates      = "testdata/bin/"
	binProjectTpl     = binTemplates + "project.txt"
	binHeadTpl        = binTemplates + "head.txt"
	binTailTpl        = binTemplates + "tail.txt"
	binIDsTpl         = binTemplates + "ids.txt"
	binFnsTpl         = binTemplates + "fns.txt"
	binGoModTpl       = binTemplates + "gomod.txt"
	binWebEmit        = "emit ts { out: \"@web/%[1]s.ts\", mode: data, values: [%[2]s] }\n"
	binTempPattern    = "progen-bin-*"
	binRequestFmt     = "%05d.cbin"
	binDriverPrefix   = "drv_"
	binExeDir         = "exe"
	binLibcxx         = "libcxx"
	binGenHeader      = ".gen.h"
	binCppExts        = ".h .cpp .hpp"
	binCppSource      = ".cpp"
	binGoExt          = ".go"
	binTSExt          = ".ts"
	binJSExt          = ".js"
	binModuleJSON     = "{\"type\":\"module\"}\n"
	binNeverBit       = "BIN-NEVERBIT (DECISIONS 690, in review): a set Never? presence bit is ErrNoForm on main"
	binDirPerm        = 0o755
	binFilePerm       = 0o644
	binDriverTimeout  = 10 * time.Minute
	binMaxFields      = 7
	binMaxRows        = 4
	binMaxList        = 4
	binMaxStr         = 12
	binLongStr        = 200
	binBoundOneIn     = 3
	binOptOneIn       = 3
	binProdOneIn      = 2
	binDepth          = 2
	binMaxDurMs       = 1_000_000_000
	binSafeInt        = 1<<53 - 1
	binDrawShift      = 62
	binDrawMid        = 31
	binFloatBits      = 64
	binFloat32Bits    = 32
	binMapKeys        = 3
	binFnsMax         = 3
	binFnsMul         = 10
	binHexClip        = 2000
	binCodeSpan       = 1000
	binJSONExt        = ".json"
	binBinDir         = "/bin/"
	binJSONDir        = "/json/"
	binVariantCases   = 3
	binCppRuntime     = "/canon_runtime_bin.h"
	binCppSite        = "if (b > 1) return Fail(*r_, Offset(), text::kBoolByte, std::to_string(b));\n        ++p_;\n        v = b == 1;"
	binCppWith        = "++p_;\n        v = b != 0;" // accepts any nonzero byte as true: a defined value, where the checked one refuses
	binTSSite         = "if (b === 0) canonBinFail(c.file, c.at,"
	binTSWith         = "if (false) canonBinFail(c.file, c.at,"
	binHangWith       = "for {\n}\n"
	binHangLimit      = 3 * time.Second
	binNoEnd          = "had no end after"
	binDriverLimit    = 5 * time.Minute
	binNeverPresent   = "neverPresent"
	binDisagrees      = "disagrees with binwire.Verdict"
	binResealed       = " (resealed)"
	halvesOf          = 2 // a Go fuzz corpus file's lines: its head and one argument
	goCorpusHead      = "go test fuzz v1"
	goCorpusBytesOpen = "[]byte("
	binGoRuntime      = "/rt/bin.go"
	binPlantSite      = "if crc32.Checksum(f.b[s:e], binCRC) != u32At(f.b, f.dir+c*binDirEntry+binU32) {"
	binPlantWith      = "if false {"
	binWorkDir        = "work"
	binFilesDir       = "files"
	binGoMain         = "main.go"
	binExeSuffix      = "-bin"
	binHalf           = 2
	// The C drivers (ADR-0031 §5.2): gcc -O2 always; clang or the sanitizers on two batches in binCShares.
	binCEmit         = "emit c { out: \"@out/c/%[1]s/\", mode: data }\n"
	binCRuntime      = "canon_c_bin.c"
	binCPlainTag     = "-O2"
	binCO2           = "-O2"
	binCSanitizedTag = "-sanitized"
	binCSanitize     = "-fsanitize=address,undefined"
	binCNoRecover    = "-fno-sanitize-recover=all"
	compileOnlyFlag  = "-c"
	binCObjSuffix    = ".o"
	binCShares       = 3
	binCSecondEmit   = "emit c { out: \"@second/%[1]s/\", mode: data, prefix: \"%[1]sz\", values: [%[2]s] }\n"
	binCSecondEvery  = 3
	binAstralOneIn   = 30
	binCLeftOut      = "host %s is not linux, which the C harness serves alone (DECISIONS 741): no C driver is built or judged"
	binMakeReaders   = 60 // the Makefile's BIN_READERS_N and FUZZ_BINARY_N
	binMakeFuzz      = 80
	binCBinRuntime   = "/canon_c_bin.c"
	binCChunkSite    = "if (canon_bin_crc32c(b + s, size) != canon_bin_le32(entry + 4)) {"
	binCChunkWith    = "if (0) {"
	binCHangWith     = "for (;;) {\n}\n"
	binCLongConst    = "\nconst longText = \"%s\"\n"
	binCLongBytes    = 4096
	// TestAtLowIsABound draws atLowDraws values of each range; the least is drawn at least atLowOften of them where it is a bound, at most atLowRarely where it is not.
	atLowDraws        = 600
	atLowOften        = 240
	atLowRarely       = 150
	binLetters        = "abcdefghijklmnopqrstuvwxyz0123456789 "
	binRefExclusive   = 1 // brangeFormats' indexes: `(lo..hi)`, `(lo..)`, `(..=hi)`
	binRefOpenHi      = 2
	binRefOpenLo      = 3
	binRefLen         = 6 // a refined String's bounds, in bytes
	binRefCount       = 3 // a refined list's bounds, in elements
	binRefDigit       = 9 // a refined list's elements are Int(0..=binRefDigit)
	binTwoByte        = "é"
	binTwoByteOneIn   = 4
	variantValue      = "value" // the E8154 variants of a refinement (BINARY.md §6.3)
	variantByteLength = "byteLength"
	variantCount      = "elementCount"
	binRefReads       = 30 // judgeBinVariants' least refined values read: 0.784^30, about 7e-4, misses elementCount
)

// The coverage rows of the binary suites (ADR-0028 §9.6's tests table), each a construct emit bin must write.
const (
	covScalarBounds  = "scalars at their bounds"
	covF32Subnormal  = "Float32 subnormal"
	covNegZero       = "-0.0"
	covDuration      = "Duration"
	covStrEmpty      = "empty string"
	covStrNonASCII   = "non-ASCII string"
	covStrNUL        = "NUL string"
	covEnumCodes     = "enum with @codes"
	covEnumRetired   = "enum with a retired member"
	covBits          = "@json(bits)"
	covOptional      = "optional field"
	covBoolField     = "Bool field"
	covBoolList      = "[Bool]"
	covBoolOptList   = "[Bool?]"
	covMapString     = "map keyed by String"
	covMapNegInt     = "map keyed by a negative Int"
	covMapEnum       = "map keyed by an enum"
	covMapRef        = "map keyed by a ref"
	covFieldless     = "field-less variant case"
	covNestedRetired = "nested table with a retired entry"
	covNestedKeyed   = "nested keyed list"
	covLitString     = "literal union over String"
	covLitEnum       = "literal union over an enum"
	covLitRef        = "literal union over a ref"
	covDepInRecord   = "dependent field, in-record discriminant"
	covDepRef        = "dependent field through a ref"
	covLookupEnum    = "lookup over an enum"
	covLookupBool    = "lookup over Bool"
	covLookupInt     = "lookup over Int"
	covLookupRef     = "lookup over a ref"
	covFnsBlock      = "package $fns"
	covCodedSigned   = "signed coded table"
	covCodedUnsigned = "unsigned coded table"
	covCodedRef      = "coded ref"
	covLocalCoded    = "local coded table and refs into it"
	covSeveral       = "several emits per target"
	covRefInt        = "refined Int"
	covRefString     = "refined String"
	covRefList       = "refined list"
	covRowsFmt       = "%d rows"
)

// bmapRows is the coverage row of a map by its key's kind; an Int key counts only when negative.
var bmapRows = map[bkind]string{bkString: covMapString, bkK: covMapEnum, bkE: covMapEnum, bkRef: covMapRef, bkHeld: covMapRef}

// binRowCounts are the row counts the coverage table asks of tables and keyed lists (comprehensions past 1).
var binRowCounts = []int{0, 1, 255, 256, 257, 513}

// binReaderOnly are the rows no data-mode reader takes (E8013): TestBinReaders does not ask for them.
var binReaderOnly = []string{covFnsBlock, covLookupInt, covLookupRef}

// binRows are every coverage row, the row counts last.
func binRows() []string {
	rows := []string{covScalarBounds, covF32Subnormal, covNegZero, covDuration, covStrEmpty, covStrNonASCII, covStrNUL,
		covEnumCodes, covEnumRetired, covBits, covOptional, covBoolField, covBoolList, covBoolOptList, covMapString,
		covMapNegInt, covMapEnum, covMapRef, covFieldless, covNestedRetired, covNestedKeyed, covLitString, covLitEnum,
		covLitRef, covDepInRecord, covDepRef, covLookupEnum, covLookupBool, covLookupInt, covLookupRef, covFnsBlock,
		covCodedSigned, covCodedUnsigned, covCodedRef, covLocalCoded, covSeveral, covRefInt, covRefString, covRefList}
	for _, n := range binRowCounts {
		rows = append(rows, fmt.Sprintf(covRowsFmt, n))
	}
	return rows
}

// binRunSizes are the sizes the Makefile runs TestBinReaders at.
var binRunSizes = []int{binMakeReaders, binMakeFuzz}

// binHostTargets are how many reader targets a host judges.
var binHostTargets = map[string]int{"linux": 4, "darwin": 3, "windows": 3}

// binPublicLet matches a public value's name in a generated source.
var binPublicLet = regexp.MustCompile(`(?m)^let (\w+):`)

// binAstral are Strings holding a character of four UTF-8 bytes.
var binAstral = []string{"😀", "a𝄞", "𐍈b", "\U0010FFFF"}

// The binary suites' failures of their own.
var (
	errBinFindings  = errors.New("the program does not build")
	errBinNoTwin    = errors.New("emit json wrote no file beside it")
	errBinUndecoded = errors.New("canon decode refuses it")
	errBinDocument  = errors.New("canon decode's document is not emit json's file")
	errBinNoModule  = errors.New("no go_module holds the Go emit")
	errBinCorpus    = errors.New("not a Go fuzz corpus file of one []byte")
	errBinNoProgram = errors.New("no program of the batch holds the package")
	errBinNoFile    = errors.New("emit bin wrote no file of a value a data emit selects")
	errBinNoCEmit   = errors.New("a C data emit imports a package with no emit c")
	errBinCompile   = errors.New("the C compiler failed or warned")
)

// binNightlySeeds are the Makefile's PROGEN_SEEDS, which progen-nightly and fuzz-binary run.
var binNightlySeeds = []uint64{1, 1000001, 2000001}

// binAcceptance are the packages TestBinCorpora builds: the acceptance package first, and the coded package it imports.
var binAcceptance = []string{"features.binary", "features.binary.ids"}

// binCorpusEmits are the emits c TestBinCorpora adds to its copy of the examples, which have none, by source file: data
// for the package the drivers read, baked for the ids it imports.
var binCorpusEmits = map[string]string{
	"features/binary/binary.canon":  "\nemit c { out: \"out/c/binary/\", mode: data }\n",
	"features/binary/ids/ids.canon": "\nemit c { out: \"../out/c/ids/\" }\n",
}
