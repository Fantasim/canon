package cmem

// The C memory bench (IMPLEMENTATION-PLAN.md §7.6 CM-01 to CM-06; DECISIONS 729).
const (
	datagenPath        = "github.com/fantasim/canonlang/internal/testkit/cmd/datagen"
	cmemVariant        = "types"
	cmemProject        = "cmem"
	cmemSource         = "items/items.canon"
	cmemTable          = "items"
	cmemKeyFmt         = "%s%0*d"
	cmemEmit           = "emit c { out: \"@data/c/items\", values: [items] }\n"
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

const (
	cmemCheckFmt     = "%s: %.4f (bound %g)"
	cmemReportFmt    = "%s: %.4f (reported, not gated)"
	cmemGeneratedFmt = "%dx: generated C %d bytes"
	cmemBoundFmt     = "%dx: LB %d bytes"
	cmemBytesFmt     = "CM-01 %dx %s: bytes %d, LB %d"
	cmemCPUFmt       = "CPU %dx: %d rows, Read pass %.0f ns (%.1f ns/row), getter %.2f ns, three-field scan %.2f ns/row"
	cmemCodeFmt      = "CM-05 %s %s: %d getters, %d bytes, mean %.1f; Read %d bytes"
)
