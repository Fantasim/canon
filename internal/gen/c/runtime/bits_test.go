package cruntime

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"
)

// The bit-reader program, the windows of CL-11 and CL-05's tails, and the shape of the random arrays (CODEGEN.md §8a.2.3).
const (
	bitsSource   = "bits.c"
	window32     = 32
	window64     = 64
	maxWidth32   = 25
	maxWidth64   = 57
	tail32       = 3
	tail64       = 7
	byteBits     = 8
	maxCodes     = 96
	extraReads   = 24
	seedHi       = 0x43414e4f4e
	seedLo       = 0x433131
	arrayCmd     = "a"
	queryCmd     = "q"
	leLine       = "le %d\n"
	sanitize     = "-fsanitize=address,undefined"
	noRecover    = "-fno-sanitize-recover=all"
	optO0        = "-O0"
	reportedMost = 10
)

// bitsBuild is one build of bits.c: a compiler, its flags, and the window path canon_c.h compiles under them.
type bitsBuild struct {
	name, compiler string
	flags          []string
	le             int
}

// CODEGEN.md §8a.2.3 CL-11, CL-12 (DECISIONS 723): canon_c_bits32 (widths 1 to 25, three bytes of tail) and canon_c_bits64 (1 to 57, seven) read random codes of every width, at every code's position and at random bit positions, from arrays exactly as long as CL-05 makes them, as the Go reference reads the stream: least significant bit first, bit b in byte b/8. Both paths, the little-endian load and CANON_C_PORTABLE_BITS's shifts, by gcc and clang, optimised and under AddressSanitizer and UBSan, so a read past the tail or an unwidened shift fails.
func TestBitReaders(t *testing.T) {
	t.Parallel()
	in, want := bitVectors()
	for _, compiler := range []string{gccName, clangName} {
		for _, b := range []bitsBuild{
			{"little-endian load", compiler, []string{optO2}, 1},
			{"portable shifts", compiler, []string{optO2, portableFlag}, 0},
			{"little-endian load, sanitized", compiler, []string{optO0, sanitize, noRecover}, 1},
			{"portable shifts, sanitized", compiler, []string{optO0, sanitize, noRecover, portableFlag}, 0},
		} {
			t.Run(compiler+nameSep+b.name, func(t *testing.T) {
				t.Parallel()
				got := buildAndRun(t, b, bitsSource, in)
				compareLines(t, got, append([]string{fmt.Sprintf(leLine, b.le)}, want...))
			})
		}
	}
}

// buildAndRun compiles source as b says, at C99 under §9's warnings, and returns what it prints for stdin.
func buildAndRun(t *testing.T, b bitsBuild, source, stdin string) string {
	t.Helper()
	dir := scratch(t, Header, source)
	exe := strings.TrimSuffix(source, filepath.Ext(source))
	args := append(append(append([]string{std99}, cStrict()...), b.flags...), outFlag, exe, source)
	mustCC(t, dir, tool(t, b.compiler), args...)
	return run(t, dir, filepath.Join(dir, exe), stdin)
}

// compareLines compares the lines printed with want's, reporting at most reportedMost mismatches.
func compareLines(t *testing.T, got string, want []string) {
	t.Helper()
	lines := strings.SplitAfter(got, newline)
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) != len(want) {
		t.Fatalf("%d lines printed, want %d", len(lines), len(want))
	}
	bad := 0
	for i := range want {
		if lines[i] != want[i] {
			if bad++; bad <= reportedMost {
				t.Errorf("line %d: %q, want %q", i+1, lines[i], want[i])
			}
		}
	}
	if bad > reportedMost {
		t.Errorf("%d mismatched lines of %d", bad, len(want))
	}
}

// bitVectors is bits.c's input and the lines it must print: for each window and width, one array of random codes packed by the Go writer with a random tail, every code's position read, then random positions.
func bitVectors() (string, []string) {
	rng := rand.New(rand.NewPCG(seedHi, seedLo))
	var in strings.Builder
	var want []string
	for _, window := range []int{window32, window64} {
		maxWidth, tail := maxWidth32, tail32
		if window == window64 {
			maxWidth, tail = maxWidth64, tail64
		}
		for w := 1; w <= maxWidth; w++ {
			m := 1 + rng.IntN(maxCodes)
			buf := pack(rng, w, m, tail)
			fmt.Fprintf(&in, "%s %d", arrayCmd, len(buf))
			for _, b := range buf {
				fmt.Fprintf(&in, " %d", b)
			}
			in.WriteString(newline)
			for _, pos := range positions(rng, w, m) {
				fmt.Fprintf(&in, "%s %d %d %d\n", queryCmd, window, w, pos)
				want = append(want, fmt.Sprintf("%d\n", readBits(buf, pos, w)))
			}
		}
	}
	return in.String(), want
}

// pack writes m random codes of width w (the first all ones, the second zero) as CL-11 lays them out, then tail random bytes.
func pack(rng *rand.Rand, w, m, tail int) []byte {
	buf := make([]byte, (m*w+byteBits-1)/byteBits, (m*w+byteBits-1)/byteBits+tail)
	mask := uint64(1)<<w - 1
	for i := range m {
		code := rng.Uint64() & mask
		switch i {
		case 0:
			code = mask
		case 1:
			code = 0
		}
		for b := range w {
			if code>>b&1 == 1 {
				bit := i*w + b
				buf[bit/byteBits] |= 1 << (bit % byteBits)
			}
		}
	}
	for range tail {
		buf = append(buf, byte(rng.Uint32()))
	}
	return buf
}

// positions are every code's bit position, then extraReads random positions a code of width w may start at.
func positions(rng *rand.Rand, w, m int) []int {
	var out []int
	for i := range m {
		out = append(out, i*w)
	}
	for range extraReads {
		out = append(out, rng.IntN(m*w-w+1))
	}
	return out
}

// readBits is the reference reader: w bits from bit pos of buf, least significant first, bit b being bit b%8 of byte b/8.
func readBits(buf []byte, pos, w int) uint64 {
	var v uint64
	for b := range w {
		bit := pos + b
		v |= uint64(buf[bit/byteBits]>>(bit%byteBits)&1) << b
	}
	return v
}
