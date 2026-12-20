package cxx

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const exactnessProbeMain = `#include <cstdio>
int main() { volatile double x = 0.4; std::printf("%.17g\n", x * 1.1 + 0.3); return 0; }
`

// TestExactnessSetsCompile proves every compiler row accepts its exactness sets under Flags, and
// runs the binary where FMAHost allows (DECISIONS 517).
func TestExactnessSetsCompile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "probe.cpp")
	if err := os.WriteFile(src, []byte(exactnessProbeMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, cc := range Compilers(t) {
		for i, set := range ExactnessSets(cc) {
			bin := filepath.Join(dir, "probe"+strconv.Itoa(i))
			args := slices.Concat(Flags, set, []string{"-o", bin, src})
			if out, err := Compile(exec.Command(cc, args...)); err != nil {
				t.Fatalf("%s %v: %v\n%s", cc, set, err, out)
			}
			if !FMAHost() && runtime.GOARCH == archAmd64 {
				continue
			}
			if _, err := Output(exec.Command(bin)); err != nil {
				t.Errorf("%s %v: run: %v", cc, set, err)
			}
		}
	}
}

// TestFlagsDoNotPinContraction proves Flags no longer passes -ffp-contract=off: the construction
// must hold at the consumer's defaults (DECISIONS 517).
func TestFlagsDoNotPinContraction(t *testing.T) {
	for _, f := range Flags {
		if f == "-ffp-contract=off" {
			t.Errorf("Flags still holds %s", f)
		}
	}
}

// TestExactnessSets proves the exactness flag sets: -O2 -march=x86-64-v3 at the default contraction,
// and Clang also at -ffp-contract=fast; elsewhere -O2 alone (DECISIONS 517, 545 (D-CONFRUN)).
func TestExactnessSets(t *testing.T) {
	v3 := []string{"-O2", "-march=x86-64-v3"}
	fast := []string{"-O2", "-march=x86-64-v3", "-ffp-contract=fast"}
	tests := []struct {
		name, cc, goarch string
		want             [][]string
	}{
		{"gcc amd64", "/usr/bin/g++", "amd64", [][]string{v3}},
		{"clang amd64", "/usr/bin/clang++", "amd64", [][]string{v3, fast}},
		{"libc++ wrapper amd64", "/tmp/canon-cxx-libcxx/clang++-libcxx", "amd64", [][]string{v3, fast}},
		{"gcc arm64", "g++", "arm64", [][]string{{"-O2"}}},
		{"clang arm64", "clang++", "arm64", [][]string{{"-O2"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exactnessSets(tt.goarch, strings.Contains(tt.cc, "clang"))
			if !slices.EqualFunc(got, tt.want, slices.Equal[[]string]) {
				t.Errorf("exactnessSets(%q, clang of %q) = %v, want %v", tt.goarch, tt.cc, got, tt.want)
			}
		})
	}
}

// TestRunSets proves a binary to run gets the v3 sets only where the CPU has FMA, else -O2 alone (DECISIONS 545 (D-CONFRUN)).
func TestRunSets(t *testing.T) {
	v3 := []string{"-O2", "-march=x86-64-v3"}
	fast := []string{"-O2", "-march=x86-64-v3", "-ffp-contract=fast"}
	only := [][]string{{"-O2"}}
	tests := []struct {
		name, cc, goarch string
		fma              bool
		want             [][]string
	}{
		{"amd64 fma clang", "clang++", "amd64", true, [][]string{v3, fast}},
		{"amd64 fma gcc", "g++", "amd64", true, [][]string{v3}},
		{"amd64 no fma clang", "clang++", "amd64", false, only},
		{"arm64", "g++", "arm64", false, only},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := runSets(tt.goarch, tt.fma, strings.Contains(tt.cc, "clang"))
			if !slices.EqualFunc(got, tt.want, slices.Equal[[]string]) {
				t.Errorf("runSets = %v, want %v", got, tt.want)
			}
		})
	}
}

const cpuinfoV3 = "processor\t: 0\nflags\t\t: fpu sse2 avx avx2 bmi1 bmi2 f16c fma abm movbe\n"

// TestCPUHasFlags proves the /proc/cpuinfo parse: whole-word match on the flags line, so "fma"
// does not match "fma4" and a list missing one name is refused (DECISIONS 517).
func TestCPUHasFlags(t *testing.T) {
	tests := []struct {
		name, info string
		want       []string
		ok         bool
	}{
		{"v3", cpuinfoV3, v3Flags, true},
		{"fma and avx2", cpuinfoV3, fmaFlags, true},
		{"missing movbe", "flags : avx avx2 bmi1 bmi2 f16c fma abm\n", v3Flags, false},
		{"fma4 is not fma", "flags : avx2 fma4\n", fmaFlags, false},
		{"no flags line", "processor : 0\n", fmaFlags, false},
		{"empty", "", fmaFlags, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cpuHasFlags(tt.info, tt.want); got != tt.ok {
				t.Errorf("cpuHasFlags = %v, want %v", got, tt.ok)
			}
		})
	}
}

// TestV3ImpliesFMA proves the host probes agree: a v3 host has FMA and AVX2 (DECISIONS 517).
func TestV3ImpliesFMA(t *testing.T) {
	if V3Host() && !FMAHost() {
		t.Error("V3Host() true but FMAHost() false")
	}
}
