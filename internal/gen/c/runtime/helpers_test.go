package cruntime

import (
	"bytes"
	"fmt"
	"math/bits"
	"math/rand/v2"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag/catalog"
)

// The helpers program and the shape of its random cases (CODEGEN.md §8a.8 CS-32).
const (
	helpersSource = "helpers.c"
	errorsSpec    = "../../../../spec/ERRORS.md"
	planSpec      = "../../../../spec/IMPLEMENTATION-PLAN.md"
	wordBits      = 64
	maxWords      = 4
	maxBytes      = 64
	rounds        = 200
	faultCalls    = 5
	byteValues    = 256
	pairSep       = "|"
	popcntFlag    = "-mpopcnt"
	amd64         = "amd64"
	selectFmt     = "s %d %d"
	selectBound   = 63
	zeroText      = "0"
	noneText      = "-"
	portableName  = "portable"
)

// reSignal is a signalling call of canon_c.h: the code and the text it writes (ERRORS.md §1.6).
var reSignal = regexp.MustCompile(`canon_c_signal\(ev, "([^"]*)", "([^"]*)"\)`)

// CODEGEN.md §8a.8 CS-32, §8a.2.2 CL-07, CL-08, §8a.6 (DECISIONS 727): the population count, select, bit and the three rank widths, canon_str_eq and canon_str_cmp (byte order), canon_str_copy at every capacity, canon_str_of, select's bound (63 for an empty word, CL-14), and the fault functions (the first code and text kept, every signal counted) give what the Go reference gives, by gcc and clang, on the builtin and the portable paths (with -mpopcnt too, DECISIONS 739) and under the sanitizers.
func TestHelpers(t *testing.T) {
	t.Parallel()
	in, want := helperVectors(t)
	for _, compiler := range []string{gccName, clangName} {
		builds := []bitsBuild{
			{"native", compiler, []string{optO2}, 1},
			{portableName, compiler, []string{optO2, portableFlag}, 0},
			{"sanitized", compiler, []string{optO0, sanitize, noRecover}, 1},
		}
		if runtime.GOARCH == amd64 {
			builds = append(builds, bitsBuild{popcntInsn, compiler, []string{optO2, popcntFlag}, 1},
				bitsBuild{popcntInsn + nameSep + portableName, compiler, []string{optO2, popcntFlag, portableFlag}, 0})
		}
		for _, b := range builds {
			t.Run(compiler+nameSep+b.name, func(t *testing.T) {
				t.Parallel()
				got := buildAndRun(t, b, helpersSource, in)
				compareLines(t, got, append([]string{fmt.Sprintf(leLine, b.le)}, want...))
			})
		}
	}
}

// helperVectors is helpers.c's input and the lines it must print.
func helperVectors(t *testing.T) (string, []string) {
	t.Helper()
	rng := rand.New(rand.NewPCG(seedLo, seedHi))
	var in strings.Builder
	var want []string
	add := func(line, out string) {
		in.WriteString(line + newline)
		want = append(want, out+newline)
	}
	for range rounds {
		x := rng.Uint64() >> rng.IntN(wordBits)
		add(fmt.Sprintf("p %d", x), fmt.Sprint(bits.OnesCount64(x)))
		if x != 0 {
			i := rng.IntN(bits.OnesCount64(x))
			add(fmt.Sprintf(selectFmt, x, i), fmt.Sprint(selectBit(x, i)))
		}
		add(rankCase(rng))
		add(stringCase(rng))
		add(copyCase(rng))
		add(ofCase(rng))
	}
	add(fmt.Sprintf(selectFmt, 0, 0), fmt.Sprint(selectBound))
	for n := range faultCalls + 1 {
		add(fmt.Sprintf("f %d", n), faultLine(t, n))
	}
	return in.String(), want
}

// selectBit is the position of the i-th set bit of x, counted from 0.
func selectBit(x uint64, i int) int {
	for range i {
		x &= x - 1
	}
	return bits.TrailingZeros64(x)
}

// rankCase is one rank command over a random bitmap of up to maxWords words, its directory and a row, and its line: the bit, then rank8, rank16 and rank32, equal.
func rankCase(rng *rand.Rand) (string, string) {
	k := 1 + rng.IntN(maxWords)
	words, dir := make([]string, k), make([]string, k)
	bm := make([]uint64, k)
	set := 0
	for j := range k {
		bm[j] = rng.Uint64() >> rng.IntN(wordBits)
		words[j], dir[j] = fmt.Sprint(bm[j]), fmt.Sprint(set)
		set += bits.OnesCount64(bm[j])
	}
	r := rng.IntN(k * wordBits)
	below := 0
	for b := range r {
		below += int(bm[b/wordBits] >> (b % wordBits) & 1)
	}
	bit := bm[r/wordBits] >> (r % wordBits) & 1
	line := fmt.Sprintf("r %d %d %s %s", r, k, strings.Join(words, space), strings.Join(dir, space))
	return line, fmt.Sprintf("%d %d %d %d", bit, below, below, below)
}

// randomBytes are up to maxBytes random bytes, a NUL and bytes past 0x7f among them; none is NUL when noNUL.
func randomBytes(rng *rand.Rand, noNUL bool) []byte {
	b := make([]byte, rng.IntN(maxBytes+1))
	for i := range b {
		b[i] = byte(rng.IntN(byteValues))
		if noNUL && b[i] == 0 {
			b[i] = 1
		}
	}
	return b
}

// byteList is the length of b then its bytes, as helpers.c reads a string.
func byteList(b []byte) string {
	parts := []string{fmt.Sprint(len(b))}
	for _, c := range b {
		parts = append(parts, fmt.Sprint(c))
	}
	return strings.Join(parts, space)
}

// stringCase compares two strings, often one a prefix of the other or equal, and its line: equal, then the sign of the byte order.
func stringCase(rng *rand.Rand) (string, string) {
	a := randomBytes(rng, false)
	b := slices.Clone(a[:rng.IntN(len(a)+1)])
	if rng.IntN(2) == 0 {
		b = randomBytes(rng, false)
	}
	eq := 0
	if bytes.Equal(a, b) {
		eq = 1
	}
	return fmt.Sprintf("e %s %s", byteList(a), byteList(b)), fmt.Sprintf("%d %d", eq, bytes.Compare(a, b))
}

// copyCase copies a string into a buffer of a random capacity, 0 and past the length included, and its line: the length, then the buffer's bytes.
func copyCase(rng *rand.Rand) (string, string) {
	s := randomBytes(rng, false)
	capacity := rng.IntN(maxBytes + 2)
	out := []string{fmt.Sprint(len(s))}
	n := min(len(s), max(capacity-1, 0))
	for i := range capacity {
		switch {
		case i < n:
			out = append(out, fmt.Sprint(s[i]))
		case i == n:
			out = append(out, zeroText)
		default:
			out = append(out, fmt.Sprint('x'))
		}
	}
	return fmt.Sprintf("c %d %s", capacity, byteList(s)), strings.Join(out, space)
}

// ofCase measures a C string of random non-NUL bytes, and its line: the length, and 1 for a ptr that is the argument.
func ofCase(rng *rand.Rand) (string, string) {
	s := randomBytes(rng, true)
	return "o " + byteList(s), fmt.Sprintf("%d 1", len(s))
}

// faultLine is what n alternating fault calls leave in a zeroed canon_eval: canon_c_width_fault's pair, kept from the first call, and n; "-" and 0 for none. The pairs are canon_c.h's, each a pair of ERRORS.md §1.6.
func faultLine(t *testing.T, n int) string {
	t.Helper()
	pairs := reSignal.FindAllStringSubmatch(Header, -1)
	if len(pairs) != 2 {
		t.Fatalf("canon_c.h holds %d signalling calls, want the width and the range fault", len(pairs))
	}
	checkSection16(t, pairs)
	if n == 0 {
		return strings.Join([]string{noneText, noneText, zeroText}, pairSep)
	}
	return strings.Join([]string{pairs[0][1], pairs[0][2], fmt.Sprint(n)}, pairSep)
}

// checkSection16 fails t unless every (code, text) pair is one of ERRORS.md §1.6's.
func checkSection16(t *testing.T, pairs [][]string) {
	t.Helper()
	errs, err := os.ReadFile(errorsSpec)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := os.ReadFile(planSpec)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Parse(errs, plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pairs {
		if !slices.Contains(cat.Runtime, catalog.RuntimeText{Code: p[1], Text: p[2]}) {
			t.Errorf("(%s, %q) is not a pair of ERRORS.md §1.6", p[1], p[2])
		}
	}
}
