package std_test

import (
	"fmt"
	"math"
	"math/big"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// bitsSite is the call expression the host reports; every error of a built-in is located there (STDLIB.md §1.4).
var bitsSite = source.Span{File: 1, Start: 10, End: 25}

// bitsHost is countingHost at bitsSite, keeping every hard error a built-in reports.
type bitsHost struct {
	countingHost
	failed []diag.Finding
}

func (h *bitsHost) Fail(b *diag.Builder) { h.failed = append(h.failed, reported(b)...) }
func (h *bitsHost) Site() source.Span    { return bitsSite }

// reported is what builder b reports.
func reported(b *diag.Builder) []diag.Finding {
	bag := diag.NewBag(&source.FileSet{}, "")
	b.Report(bag)
	return bag.Findings()
}

// failure is the outcome text of a finding: its code, span and message.
func failure(f diag.Finding) string {
	return fmt.Sprintf("%s at %v: %s", f.Code, f.Span, f.Message)
}

// e4109 is the outcome of a shift whose count n is outside 0..63, built from the registry with fn and n.
func e4109(fn string, n int64) string {
	return failure(reported(diag.E4109.At(bitsSite, fn, n))[0])
}

// The Int patterns of the tables: 0x5555555555555555 and its complement 0xAAAAAAAAAAAAAAAA.
const (
	minInt = math.MinInt64
	maxInt = math.MaxInt64
	fives  = 0x5555555555555555
	tens   = -0x5555555555555556
)

// callBits runs bit function name on Ints: the result in decimal, or the one failure it reports.
// A result of another type, a step charged, or a provenance other than the call's is reported as such.
func callBits(name string, args ...value.Value) string {
	h := &bitsHost{}
	prov := &value.Prov{Kind: value.ProvComputed}
	v, ok := std.Free(h, &std.Call{Name: name, Args: args, Result: types.IntType, Prov: prov})
	if !ok {
		if len(h.failed) != 1 {
			return fmt.Sprintf("failed with %v", h.failed)
		}
		return failure(h.failed[0])
	}
	i, isInt := v.(*value.Int)
	switch {
	case !isInt || i.T != types.IntType:
		return fmt.Sprintf("%v of type %v", v, v.Type())
	case h.steps != 0:
		return fmt.Sprintf("%d steps", h.steps)
	case i.P != prov:
		return "a provenance other than the call's"
	}
	return fmt.Sprint(i.V)
}

// ints are Int values of xs.
func ints(xs ...int64) []value.Value {
	out := make([]value.Value, len(xs))
	for i, x := range xs {
		out[i] = integer(x)
	}
	return out
}

// bitCase is a bit function's arguments and its expected outcome, derived from STDLIB.md §2.5's definitions.
type bitCase struct {
	args []int64
	want string
}

func runBitCases(t *testing.T, name string, cases []bitCase) {
	t.Helper()
	for _, c := range cases {
		if got := callBits(name, ints(c.args...)...); got != c.want {
			t.Errorf("%s%v = %s, want %s", name, c.args, got, c.want)
		}
	}
}

// STDLIB.md §2.5 (bitAnd), DECISIONS 537 (D-BITS): AND of every argument on the 64-bit two's-complement pattern.
func TestBitAnd(t *testing.T) {
	runBitCases(t, "bitAnd", []bitCase{
		{[]int64{0, -1}, "0"},
		{[]int64{-1, -1}, "-1"},
		{[]int64{minInt, -1}, fmt.Sprint(minInt)},
		{[]int64{minInt, maxInt}, "0"},
		{[]int64{fives, -1}, fmt.Sprint(fives)},
		{[]int64{fives, tens}, "0"},
		{[]int64{-6, 7}, "2"},
		{[]int64{-6, -3}, "-8"},
		{[]int64{-1, maxInt, fives}, fmt.Sprint(fives)},
		{[]int64{12, 10, 9}, "8"},
		{[]int64{-1, -2, -4, -8}, "-8"},
	})
}

// STDLIB.md §2.5 (bitOr), DECISIONS 537 (D-BITS): OR of every argument.
func TestBitOr(t *testing.T) {
	runBitCases(t, "bitOr", []bitCase{
		{[]int64{0, 0}, "0"},
		{[]int64{minInt, maxInt}, "-1"},
		{[]int64{fives, tens}, "-1"},
		{[]int64{-6, 7}, "-1"},
		{[]int64{-8, 3}, "-5"},
		{[]int64{1, 2, 4}, "7"},
		{[]int64{minInt, 1, 0}, fmt.Sprint(minInt + 1)},
		{[]int64{0, -1}, "-1"},
	})
}

// STDLIB.md §2.5 (bitXor), DECISIONS 537 (D-BITS): exclusive OR of every argument, left to right.
func TestBitXor(t *testing.T) {
	runBitCases(t, "bitXor", []bitCase{
		{[]int64{minInt, maxInt}, "-1"},
		{[]int64{-1, maxInt}, fmt.Sprint(minInt)},
		{[]int64{-6, 7}, "-3"},
		{[]int64{5, 3, 6}, "0"},
		{[]int64{fives, -1}, fmt.Sprint(tens)},
		{[]int64{minInt, minInt}, "0"},
		{[]int64{1, 1, 1}, "1"},
		{[]int64{0, 0}, "0"},
	})
}

// STDLIB.md §2.5 (bitNot), DECISIONS 537 (D-BITS): the complement, −x − 1.
func TestBitNot(t *testing.T) {
	runBitCases(t, "bitNot", []bitCase{
		{[]int64{0}, "-1"},
		{[]int64{-1}, "0"},
		{[]int64{minInt}, fmt.Sprint(maxInt)},
		{[]int64{maxInt}, fmt.Sprint(minInt)},
		{[]int64{1}, "-2"},
		{[]int64{fives}, fmt.Sprint(tens)},
		{[]int64{-6}, "5"},
	})
}

// STDLIB.md §2.5 (shiftLeft), DECISIONS 537 (D-BITS): x × 2^n modulo 2^64, never E4101; E4109 outside 0..63.
func TestShiftLeft(t *testing.T) {
	runBitCases(t, "shiftLeft", []bitCase{
		{[]int64{0, 0}, "0"},
		{[]int64{0, 63}, "0"},
		{[]int64{1, 0}, "1"},
		{[]int64{1, 1}, "2"},
		{[]int64{1, 31}, "2147483648"},
		{[]int64{1, 32}, "4294967296"},
		{[]int64{1, 62}, "4611686018427387904"},
		{[]int64{1, 63}, fmt.Sprint(minInt)},
		{[]int64{-1, 0}, "-1"},
		{[]int64{-1, 1}, "-2"},
		{[]int64{-1, 62}, "-4611686018427387904"},
		{[]int64{-1, 63}, fmt.Sprint(minInt)},
		{[]int64{-3, 2}, "-12"},
		{[]int64{maxInt, 1}, "-2"},
		{[]int64{maxInt, 62}, "-4611686018427387904"},
		{[]int64{maxInt, 63}, fmt.Sprint(minInt)},
		{[]int64{minInt, 0}, fmt.Sprint(minInt)},
		{[]int64{minInt, 1}, "0"},
		{[]int64{minInt, 63}, "0"},
		{[]int64{3, 62}, "-4611686018427387904"},
		{[]int64{5, 61}, "-6917529027641081856"},
		{[]int64{fives, 1}, fmt.Sprint(tens)},
		{[]int64{1, -1}, e4109("shiftLeft", -1)},
		{[]int64{1, 64}, e4109("shiftLeft", 64)},
		{[]int64{0, 64}, e4109("shiftLeft", 64)},
		{[]int64{1, minInt}, e4109("shiftLeft", minInt)},
		{[]int64{1, maxInt}, e4109("shiftLeft", maxInt)},
	})
}

// STDLIB.md §2.5 (shiftRight), DECISIONS 537 (D-BITS): arithmetic, ⌊x / 2^n⌋, not logical; E4109 outside 0..63.
func TestShiftRight(t *testing.T) {
	runBitCases(t, "shiftRight", []bitCase{
		{[]int64{0, 63}, "0"},
		{[]int64{1, 0}, "1"},
		{[]int64{1, 1}, "0"},
		{[]int64{5, 1}, "2"},
		{[]int64{-1, 0}, "-1"},
		{[]int64{-1, 1}, "-1"},
		{[]int64{-1, 63}, "-1"},
		{[]int64{-4, 1}, "-2"},
		{[]int64{-5, 1}, "-3"},
		{[]int64{minInt, 0}, fmt.Sprint(minInt)},
		{[]int64{minInt, 1}, "-4611686018427387904"},
		{[]int64{minInt, 31}, "-4294967296"},
		{[]int64{minInt, 32}, "-2147483648"},
		{[]int64{minInt, 62}, "-2"},
		{[]int64{minInt, 63}, "-1"},
		{[]int64{maxInt, 1}, "4611686018427387903"},
		{[]int64{maxInt, 31}, "4294967295"},
		{[]int64{maxInt, 32}, "2147483647"},
		{[]int64{maxInt, 62}, "1"},
		{[]int64{maxInt, 63}, "0"},
		{[]int64{tens, 1}, "-3074457345618258603"},
		{[]int64{-1, -1}, e4109("shiftRight", -1)},
		{[]int64{minInt, 64}, e4109("shiftRight", 64)},
		{[]int64{1, minInt}, e4109("shiftRight", minInt)},
		{[]int64{1, maxInt}, e4109("shiftRight", maxInt)},
	})
}

// bitSamples are the patterns the definition sweeps run over.
var bitSamples = []int64{0, 1, -1, 2, -2, 7, -6, minInt, maxInt, minInt + 1, maxInt - 1, fives, tens, 123456789, -987654321}

// twos is the Int whose 64-bit two's-complement pattern is that of b (b modulo 2^64, read signed).
func twos(b *big.Int) string {
	m := new(big.Int).Lsh(big.NewInt(1), 64)
	r := new(big.Int).Mod(b, m)
	if r.Cmp(new(big.Int).Rsh(m, 1)) >= 0 {
		r.Sub(r, m)
	}
	return r.String()
}

// STDLIB.md §2.5, DECISIONS 537 (D-BITS): every count 0..63 against x × 2^n mod 2^64 and ⌊x / 2^n⌋ on big.Int.
func TestShiftsMatchTheirDefinitions(t *testing.T) {
	for _, x := range bitSamples {
		for n := range int64(64) {
			p := new(big.Int).Lsh(big.NewInt(1), uint(n))
			left := twos(new(big.Int).Mul(big.NewInt(x), p))
			if got := callBits("shiftLeft", ints(x, n)...); got != left {
				t.Errorf("shiftLeft(%d, %d) = %s, want %s", x, n, got, left)
			}
			right := new(big.Int).Div(big.NewInt(x), p).String() // Euclidean: the floor for a positive divisor
			if got := callBits("shiftRight", ints(x, n)...); got != right {
				t.Errorf("shiftRight(%d, %d) = %s, want %s", x, n, got, right)
			}
		}
	}
}

// checkFolds runs checkFold on every pair and triple of bitSamples.
func checkFolds(t *testing.T, name string, op func(z, a, b *big.Int) *big.Int) {
	t.Helper()
	for _, a := range bitSamples {
		for _, b := range bitSamples {
			checkFold(t, name, op, a, b)
			for _, c := range bitSamples {
				checkFold(t, name, op, a, b, c)
			}
		}
	}
}

// checkFold compares bit function name of xs with op folded over xs on big.Int.
func checkFold(t *testing.T, name string, op func(z, a, b *big.Int) *big.Int, xs ...int64) {
	t.Helper()
	if got, want := callBits(name, ints(xs...)...), bigFold(op, xs...); got != want {
		t.Errorf("%s%v = %s, want %s", name, xs, got, want)
	}
}

// bigFold folds op over xs left to right on unbounded two's-complement integers.
func bigFold(op func(z, a, b *big.Int) *big.Int, xs ...int64) string {
	acc := big.NewInt(xs[0])
	for _, x := range xs[1:] {
		acc = op(new(big.Int), acc, big.NewInt(x))
	}
	return twos(acc)
}

// STDLIB.md §2.5, DECISIONS 537 (D-BITS): and, or, xor of pairs and triples, and not, against big.Int's two's complement.
func TestBitsMatchTheirDefinitions(t *testing.T) {
	ops := map[string]func(z, a, b *big.Int) *big.Int{"bitAnd": (*big.Int).And, "bitOr": (*big.Int).Or, "bitXor": (*big.Int).Xor}
	for name, op := range ops {
		checkFolds(t, name, op)
	}
	for _, x := range bitSamples {
		want := twos(new(big.Int).Sub(new(big.Int).Neg(big.NewInt(x)), big.NewInt(1)))
		if got := callBits("bitNot", ints(x)...); got != want {
			t.Errorf("bitNot(%d) = %s, want %s", x, got, want)
		}
	}
}

// STDLIB.md §2.5, DECISIONS 537 (D-BITS): xor's identities, and(x, ~x) = 0, or(x, ~x) = -1, ~~x = x.
func TestBitIdentities(t *testing.T) {
	for _, x := range bitSamples {
		xs, not := fmt.Sprint(x), callBits("bitNot", ints(x)...)
		n := mustInt(t, not)
		for _, c := range []struct {
			name string
			args []int64
			want string
		}{
			{"bitXor", []int64{x, x}, "0"},
			{"bitXor", []int64{x, 0}, xs},
			{"bitXor", []int64{x, -1}, not},
			{"bitXor", []int64{x, fives, fives}, xs},
			{"bitAnd", []int64{x, n}, "0"},
			{"bitOr", []int64{x, n}, "-1"},
			{"bitNot", []int64{n}, xs},
		} {
			if got := callBits(c.name, ints(c.args...)...); got != c.want {
				t.Errorf("%s%v = %s, want %s", c.name, c.args, got, c.want)
			}
		}
	}
}

// mustInt is the Int a decimal outcome holds.
func mustInt(t *testing.T, s string) int64 {
	t.Helper()
	var n int64
	if _, err := fmt.Sscan(s, &n); err != nil {
		t.Fatalf("outcome %q is no Int", s)
	}
	return n
}

// STDLIB.md §2.5, TYPES.md §7.2: a sized argument is an Int; the result is an Int, checked where stored.
func TestBitsOfSizedArguments(t *testing.T) {
	small := &value.Int{V: 1, T: types.Int8Type}
	if got := callBits("shiftLeft", small, integer(7)); got != "128" {
		t.Errorf("shiftLeft(Int8 1, 7) = %s, want 128", got)
	}
	if got := callBits("bitNot", &value.Int{V: 0, T: types.UInt8Type}); got != "-1" {
		t.Errorf("bitNot(UInt8 0) = %s, want -1", got)
	}
}

// STDLIB.md §2.5 (signatures), §1.1: the parameter names of each bit function, for arguments given by name.
func TestBitParamNames(t *testing.T) {
	for _, c := range []struct {
		fn, param string
		want      int
	}{
		{"bitAnd", "a", 0}, {"bitAnd", "b", 1}, {"bitOr", "a", 0}, {"bitOr", "b", 1},
		{"bitXor", "a", 0}, {"bitXor", "b", 1}, {"bitNot", "x", 0},
		{"shiftLeft", "x", 0}, {"shiftLeft", "n", 1}, {"shiftRight", "x", 0}, {"shiftRight", "n", 1},
		{"shiftLeft", "y", -1}, {"bitNot", "n", -1},
	} {
		if got := std.ParamIndex(nil, c.fn, c.param); got != c.want {
			t.Errorf("ParamIndex(%s, %s) = %d, want %d", c.fn, c.param, got, c.want)
		}
	}
}

// STDLIB.md §2.5, EVALUATION.md §13.1, DECISIONS 537 (D-BITS): no bit function carries an entry position's mark.
func TestBitsCarryNoPosition(t *testing.T) {
	marked := &value.Int{V: 3, T: types.IntType, P: &value.Prov{Position: true}}
	for _, name := range []string{"bitAnd", "bitOr", "bitXor", "bitNot", "shiftLeft", "shiftRight"} {
		args := []value.Value{marked, integer(1)}
		if name == "bitNot" {
			args = args[:1]
		}
		c := &std.Call{Name: name, Args: args, Result: types.IntType}
		if std.CarriesPosition(c) {
			t.Errorf("%s carries the mark", name)
		}
		v, ok := std.Free(&bitsHost{}, c)
		if !ok || value.IsPosition(v) {
			t.Errorf("%s(marked 3, ...) = %v, %v: want an unmarked Int", name, v, ok)
		}
	}
}
