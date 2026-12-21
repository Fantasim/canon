package cgen

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// CODEGEN.md §3.4 CN-07, §8a.4 CS-08, DECISIONS 423: a C string literal writes a byte past 0x7f and a control byte as a three-digit octal escape (never a greedy hex one), a ? after a ? as \?, and \, ", newline and tab with a backslash; the defines header's form keeps bytes past 0x7f as they are, as C++ writes them.
func TestQuote(t *testing.T) {
	for _, c := range []struct{ in, c, cpp string }{
		{"Rinn's", `"Rinn's"`, `"Rinn's"`},
		{"caf\xc3\xa9", `"caf\303\251"`, "\"caf\xc3\xa9\""},
		{"a\x001", `"a\0001"`, `"a\0001"`},
		{"??=", `"?\?="`, `"?\?="`},
		{"???", `"?\?\?"`, `"?\?\?"`},
		{"\"\\\n\t\r\x7f", `"\"\\\n\t\015\177"`, `"\"\\\n\t\015\177"`},
		{"", `""`, `""`},
	} {
		if got := quote(c.in, true); got != c.c {
			t.Errorf("C %q: %s, want %s", c.in, got, c.c)
		}
		if got := quote(c.in, false); got != c.cpp {
			t.Errorf("C++ %q: %s, want %s", c.in, got, c.cpp)
		}
	}
}

// CODEGEN.md §8a.4 CS-08: a float constant is a hex float computed from its bits, f-suffixed for Float32; a value not exactly of its width (NaN, an infinity, a binary64 value in a Float32 slot) is malformed IR.
func TestHexFloat(t *testing.T) {
	for _, c := range []struct {
		v    float64
		bits int
		want string
	}{
		{0.15, 64, "0x1.3333333333333p-3"}, {math.Copysign(0, -1), 64, "-0x0p+0"}, {5e-324, 64, "0x1p-1074"},
		{math.MaxFloat64, 64, "0x1.fffffffffffffp+1023"}, {0.5, 32, "0x1p-1f"}, {-3.25, 32, "-0x1.ap+1f"}, {1, 64, "0x1p+0"},
	} {
		got, err := hexFloat(c.v, c.bits)
		if err != nil || got != c.want {
			t.Errorf("%v at %d bits: %s, %v; want %s", c.v, c.bits, got, err, c.want)
		}
	}
	for _, c := range []struct {
		v    float64
		bits int
	}{{math.NaN(), 64}, {math.Inf(1), 64}, {0.1, 32}} {
		if _, err := hexFloat(c.v, c.bits); !errors.Is(err, errMalformed) {
			t.Errorf("%v at %d bits: %v, want errMalformed", c.v, c.bits, err)
		}
	}
}

// CODEGEN.md §8a.4 CS-07, CS-08: an integer constant is its type's INTn_C or UINTn_C macro; a signed type's smallest value, whose digits are no literal of the type, is written (-INTn_C(max) - 1).
func TestIntMacro(t *testing.T) {
	for _, c := range []struct {
		bits   int
		signed bool
		v      int64
		want   string
	}{
		{64, true, 99, "INT64_C(99)"}, {64, true, -5, "INT64_C(-5)"},
		{64, true, math.MinInt64, "(-INT64_C(9223372036854775807) - 1)"},
		{32, true, math.MinInt32, "(-INT32_C(2147483647) - 1)"}, {8, true, -128, "(-INT8_C(127) - 1)"},
		{8, false, 200, "UINT8_C(200)"}, {64, false, -1, "UINT64_C(18446744073709551615)"}, {16, true, 7, "INT16_C(7)"},
	} {
		if got := intMacro(c.bits, c.signed, c.v); got != c.want {
			t.Errorf("%d bits signed %v %d: %s, want %s", c.bits, c.signed, c.v, got, c.want)
		}
	}
}

// CODEGEN.md §8a.3 CS-04: a stamp hashes a block without its comment lines (// lines and a /* */ comment's), and a code line beginning with * counts.
func TestStampOf(t *testing.T) {
	code := "int f(int *out) {\n    *out = 1;\n    return 0;\n}"
	commented := "/// doc\n/**\n * block \\\n */\nint f(int *out) {\n    // note\n    *out = 1;\n    return 0;\n}"
	if stampOf(code) != stampOf(commented) {
		t.Error("comment lines move the stamp")
	}
	if stampOf(code) == stampOf(strings.Replace(code, "*out = 1;", "*out = 2;", 1)) {
		t.Error("a code line beginning with * is left out of the stamp")
	}
	if len(stampOf(code)) != len(zeroStamp) {
		t.Errorf("stamp %q is not 16 hex digits", stampOf(code))
	}
}
