package cmem

// The C memory bench (IMPLEMENTATION-PLAN.md §7.6 CM-01 to CM-07; DECISIONS 729, 776).
const (
	datagenPath        = "github.com/fantasim/canonlang/internal/testkit/cmd/datagen"
	cmemVariant        = "types"
	cmemProject        = "cmem"
	cmemSource         = "items/items.canon"
	cmemTable          = "items"
	cmemKeyFmt         = "%s%0*d"
	cmemEmit           = "emit c { out: \"@data/c/items\", values: [items] }\n"
	cmemDataEmit       = "emit bin { out: \"@data/bin/items\", values: [items] }\nemit c { out: \"@data/c/items\", mode: data, values: [items] }\n"
	cm07Runtime        = "runtime"
	cm07Reader         = "reader"
	cm07Bound          = 1.25
	cm07Rows           = 2
	textSection        = ".text"
	emitLinePattern    = `(?m)^emit .*\n`
	cmemDriver         = "cmem_driver.c"
	cmemDataSource     = "items.gen.c"
	cmemObjectSuffix   = ".data.o"
	cmemFilePerm       = 0o600
	rodataSection      = ".rodata"
	sectionSep         = "."
	rodataRelocPattern = `section '\.rela?\.rodata`
	relaDynPattern     = `section '\.rela\.dyn' at offset \S+ contains (\d+) entr`
	symbolPattern      = `^[0-9a-f]+ ([0-9a-f]+) [tT] (\S+)$`
	readPattern        = `^items_(d_)?Items_Read(_L[0-9a-f]+)?$`
	getterPattern      = `^items_(d_)?Items_(ExtraAttributeBlock_)?(Get|As)[A-Za-z0-9]*(_L[0-9a-f]+)?$`
	cmemTopScale       = 10
	cmemRatioBound     = 1.15
	cmemScaleBound     = 12
	cpuPasses          = 200
	cpuRuns            = 5
	hexBase            = 16
	wordBits           = 64
	bitsPerByte        = 8
	symbolSize         = 1
	symbolName         = 2
)

// The flags of the tools the bench runs.
const (
	readelfRelocs = "-rW"
	nmSizes       = "-S"
	nmDefined     = "--defined-only"
	optSize       = "-Os"
	driverOpt     = "-O2"
	pieFlag       = "-fPIE"
	linkPie       = "-pie"
	outFmt        = "-o%s"

	picFlag          = "-fPIC"
	dataSectionsFlag = "-fdata-sections"
)

// The names of CM-01's targets, the compile rows of cc they are, and on each CM-05's optimisation level and its bounds:
// a getter's mean bytes and Read's, the first run's plus 10% (DECISIONS 766 (2)).
var (
	cmemTargetNames = []string{"x86-64 gcc", "cortex-m4 clang"}
	cmemRowNames    = []string{"hosted gcc x86-64", "freestanding clang cortex-m4"}
	codeFlags       = []string{driverOpt, optSize}
	getterBounds    = []float64{201, 229}
	readBounds      = []float64{19293, 19077}
)

// cm07Objects are the two objects CM-07 measures on each target.
var cm07Objects = []string{cm07Runtime, cm07Reader}

// cm07Sections are the section kinds CM-07 bounds apart, so that the reader's constants do not hide its code.
var cm07Sections = []string{textSection, rodataSection}

// cm07Unwind are the unwind tables CM-07 prints and does not bound: a compiler's option drops them.
var cm07Unwind = []string{".eh_frame", ".ARM.exidx"}

// cm07Recorded are the bytes of each of cm07Sections of each of CM-07's objects on each target, as the first run measured
// them on 2026-12-25 with gcc 15.2.0 and clang 21.1.8, by make bench-c-mem's recipe at -cmem.scales 1. The bound is
// cm07Bound times each, and no run raises one.
var cm07Recorded = map[string]uint64{
	"runtime x86-64 gcc .text":        7300,
	"runtime x86-64 gcc .rodata":      13432,
	"reader x86-64 gcc .text":         20585,
	"reader x86-64 gcc .rodata":       236813,
	"runtime cortex-m4 clang .text":   6408,
	"runtime cortex-m4 clang .rodata": 13388,
	"reader cortex-m4 clang .text":    23652,
	"reader cortex-m4 clang .rodata":  235720,
}

const (
	cm07Fmt          = "CM-07 %s: %d bytes, bound %.0f (first run %d), ratio %.4f (bound %g)"
	cm07UnwindFmt    = "CM-07 %s: unwind tables %d bytes (not bounded)"
	cmemCheckFmt     = "%s: %.4f (bound %g)"
	cmemReportFmt    = "%s: %.4f (reported, not gated)"
	cmemGeneratedFmt = "%dx: generated C %d bytes"
	cmemBoundFmt     = "%dx: LB %d bytes"
	cmemBytesFmt     = "CM-01 %dx %s: bytes %d, LB %d"
	cmemCPUFmt       = "CPU %dx: %d rows, Read pass %.0f ns (%.1f ns/row), getter %.2f ns, three-field scan %.2f ns/row"
	cmemCodeFmt      = "CM-05 %s %s: %d getters, %d bytes, mean %.1f; Read %d bytes"
)
