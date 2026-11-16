package cxx

import (
	"os"
	"runtime"
	"slices"
	"strings"
)

// ExactnessSets are the flag sets a float-exactness build adds to Flags for cc: -O2 -march=x86-64-v3, and
// for Clang also -ffp-contract=fast; off x86-64, -O2 alone. A caller that RUNS the binary uses RunSets.
func ExactnessSets(cc string) [][]string { return exactnessSets(cc, runtime.GOARCH) }

// exactnessSets is ExactnessSets for a given GOARCH.
func exactnessSets(cc, goarch string) [][]string {
	if goarch != archAmd64 {
		return [][]string{{optO2}}
	}
	base := []string{optO2, marchV3}
	sets := [][]string{base}
	if strings.Contains(baseName(cc), "clang") {
		sets = append(sets, append(slices.Clone(base), contractFast))
	}
	return sets
}

// RunSets are the sets to build and run for cc: ExactnessSets where FMAHost holds, else -O2 with host defaults (DECISIONS 545).
func RunSets(cc string) [][]string { return runSets(cc, runtime.GOARCH, FMAHost()) }

// runSets is RunSets for a given GOARCH and FMA probe result.
func runSets(cc, goarch string, fma bool) [][]string {
	if goarch == archAmd64 && !fma {
		return [][]string{{optO2}}
	}
	return exactnessSets(cc, goarch)
}

// baseName is the last element of a slash-separated compiler path.
func baseName(path string) string {
	return path[strings.LastIndexByte(path, '/')+1:]
}

// FMAHost reports whether an x86-64 Linux CPU lists avx2 and fma, the gate for running -march=x86-64-v3 builds.
func FMAHost() bool { return hostHas(fmaFlags) }

// V3Host reports whether an x86-64 Linux CPU has all of GOAMD64=v3 (cpuinfo lists no osxsave).
func V3Host() bool { return hostHas(v3Flags) }

// hostHas reads cpuinfoPath and applies cpuHasFlags; any other platform, or an unreadable file, is false.
func hostHas(want []string) bool {
	if runtime.GOOS != osLinux || runtime.GOARCH != archAmd64 {
		return false
	}
	data, err := os.ReadFile(cpuinfoPath)
	return err == nil && cpuHasFlags(string(data), want)
}

// cpuHasFlags reports whether the first "flags" line of /proc/cpuinfo text lists every name in want, whole words.
func cpuHasFlags(info string, want []string) bool {
	for line := range strings.SplitSeq(info, "\n") {
		key, list, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) != cpuinfoFlagsKey {
			continue
		}
		have := strings.Fields(list)
		for _, w := range want {
			if !slices.Contains(have, w) {
				return false
			}
		}
		return true
	}
	return false
}
