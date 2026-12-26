package cxx

import "time"

const (
	// maxParentDirs bounds the walk up to Source/External, from a checkout or a .claude/worktrees/ tree.
	maxParentDirs = 8
	// Timeout bounds one compile or one run in a caller's own loop: g++ alone takes a minute over a 60 000-member enum, a loaded 4-CPU host five times that.
	Timeout = 15 * time.Minute

	// cpusPerSlot CPUs share a slot, up to maxSlots: one nlohmann/json compile takes hundreds of MB.
	cpusPerSlot = 4
	maxSlots    = 4

	// coreSkip is the core limit, in bytes, under which Linux runs no crash handler.
	coreSkip = 1

	noCompilerMsg = "no C++ compiler (g++, clang++) on PATH"
	noNlohmannMsg = "nlohmann/json.hpp not found"
	noLibcxxMsg   = "clang++ found but no libc++ install was found for -stdlib=libc++"

	clangxx = "clang++"

	osWindows = "windows"
	osDarwin  = "darwin"
	osLinux   = "linux"

	libcxxFlag        = "-stdlib=libc++"
	wrapperDirName    = "canon-cxx-libcxx"
	wrapperName       = "clang++-libcxx"
	wrapperTmpPattern = ".*.tmp"
	wrapperPerm       = 0o755
	wrapperShebang    = "#!/bin/sh\n"

	clExe = "cl.exe"

	sanitizeFlag    = "-fsanitize=address,undefined"
	noRecoverFlag   = "-fno-sanitize-recover=all"
	probeKeySep     = "\x00"
	lineSep         = "\n"
	kindClang       = "clang"
	kindSanitize    = "sanitize"
	kindRow         = "row"
	probeDirPattern = "canon-cxx-probe-*"
	probeSrcName    = "probe.cpp"
	probeBinName    = "probe.bin"
	probePerm       = 0o600
	clangDefine     = "#define __clang__ "
	probeSource     = "#include <cstdint>\n#include <string>\n#include <vector>\nint main() {\n\tstd::vector<std::string> v{\"x\"};\n\tstd::int32_t n = static_cast<std::int32_t>(v.size());\n\treturn n - 1;\n}\n"

	msvcIncludeFlag = "/I"
	msvcCompileFlag = "/c"
	msvcObjFlag     = "/Fo"
	msvcExeFlag     = "/Fe"
)

// clangPreprocessArgs make a compiler print its predefined macros for an empty C++ file.
var clangPreprocessArgs = []string{"-dM", "-E", "-x", "c++"}

// compilerNames are the C++ compilers Toolchain looks for, in order.
var compilerNames = []string{"g++", clangxx}

// systemIncludeDirs are findNlohmann's system install locations, after Source/External.
var systemIncludeDirs = []string{"/usr/include", "/opt/homebrew/include", "/usr/local/include"}

// libcxxHeaderGlobs are libcxxUsable's libc++-dev include/c++/v1 locations, checked on Linux.
var libcxxHeaderGlobs = []string{
	"/usr/lib/llvm-*/include/c++/v1",
	"/usr/include/c++/v1",
	"/opt/homebrew/opt/llvm/include/c++/v1",
	"/usr/local/opt/llvm/include/c++/v1",
}

const (
	archAmd64       = "amd64"
	optO2           = "-O2"
	marchV3         = "-march=x86-64-v3"
	contractFast    = "-ffp-contract=fast"
	cpuinfoFlagsKey = "flags"
)

// CPUInfoPath is the Linux file describing the host CPU: FMAHost's flags, benchkit's model name.
const CPUInfoPath = "/proc/cpuinfo"

// fmaFlags and v3Flags are FMAHost's and GOAMD64=v3's cpuinfo names (abm is lzcnt).
var (
	fmaFlags = []string{"avx2", "fma"}
	v3Flags  = []string{"avx", "avx2", "bmi1", "bmi2", "f16c", "fma", "abm", "movbe"}
)

// Flags are the flags every compile uses (CODEGEN.md §9), with the compiler's default contraction.
var Flags = []string{"-std=c++17", "-Wall", "-Wextra", "-Wpedantic", "-Werror", "-O1"}

// Modes are the extra flags a compile-and-run loop uses, once per entry: plain, then no exceptions.
var Modes = [][]string{nil, {"-fno-exceptions"}}

// MSVCFlags are cl.exe's flags for every compile: the MSVC analog of Flags (CODEGEN.md §9).
var MSVCFlags = []string{"/nologo", "/std:c++17", "/W4", "/WX", "/fp:precise"}

// MSVCModes mirrors Modes: exceptions on, then off (no spec recipe pins the second; reported).
var MSVCModes = [][]string{{"/EHsc"}, {"/D_HAS_EXCEPTIONS=0"}}
