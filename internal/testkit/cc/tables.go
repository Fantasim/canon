package cc

// Standards are the C standards CT-07 compiles at; cxxStandards the C++ ones a header is compiled as.
var (
	Standards    = []string{std99, std11, std17, std23}
	cxxStandards = []string{stdCXX17, stdCXX20}
)

// rowSpec is one reference row before its compiler is looked up: the compiler's name and the flags that make the row.
type rowSpec struct {
	name, compiler string
	target         []string
	hosted         bool
	optional       bool
}

// referenceSpecs are CODEGEN.md §8a.8 CS-34's rows and the AArch64 rows its popcount rule asks for (CS-32), with and without NEON.
var referenceSpecs = []rowSpec{
	{"hosted gcc x86-64", gccName, nil, true, false},
	{"hosted clang x86-64", clangName, nil, true, false},
	{"freestanding clang x86-64", clangName, []string{targetX86_64, freestanding, noStdlibInc}, false, false},
	{"freestanding clang i386", clangName, []string{targetI386, freestanding, noStdlibInc, noPIC}, false, false},
	{"freestanding clang powerpc", clangName, []string{targetPowerpc, freestanding, noStdlibInc, noPIC}, false, false},
	{"freestanding clang cortex-m4", clangName, []string{targetM4, cortexM4, freestanding, noStdlibInc}, false, false},
	{"freestanding gcc x86-64", gccName, []string{freestanding}, false, false},
	{"freestanding clang aarch64", clangName, []string{targetAArch64, freestanding, noStdlibInc}, false, false},
	{"freestanding clang aarch64 without NEON", clangName, []string{targetAArch64, freestanding, noStdlibInc, generalRegs}, false, false},
	{"hosted clang aarch64", clangName, []string{targetAArch64Hosted}, true, true},
}

// dataNames are the sections that hold mutable or initialised bytes (DECISIONS 728); relocatedNames add the read-only data a relocation would patch.
var (
	dataNames      = []string{".data", ".bss", ".tdata", ".tbss", ".init_array", ".fini_array", ".preinit_array"}
	relocatedNames = append([]string{".rodata"}, dataNames...)
)
