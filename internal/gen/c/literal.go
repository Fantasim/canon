package cgen

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

// quote is a string literal of s's bytes (CODEGEN.md §3.4 CN-07, DECISIONS 423): the escapes table, a control byte as a three-digit octal escape (which no following digit extends), a ? after a ? as \? so no trigraph forms; with highOctal a byte past 0x7f in octal too, as C writes it, else as it is, as C++'s defines header writes it (733).
func quote(s string, highOctal bool) string {
	var b strings.Builder
	b.WriteByte(quoteMark)
	for i := range len(s) {
		c := s[i]
		esc, escaped := escapes[c]
		switch {
		case escaped:
			b.WriteString(esc)
		case c == questionByte && i > 0 && s[i-1] == questionByte:
			b.WriteString(escapedQuestion)
		case c < spaceByte || c == asciiDel || highOctal && c > asciiDel:
			fmt.Fprintf(&b, octalEscapeFormat, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte(quoteMark)
	return b.String()
}

// hexFloat is v as a hex float literal computed from its bits, f-suffixed at 32 bits (CODEGEN.md §8a.4 CS-08); a value that is not exactly one of the width (NaN, an infinity, a binary64 value in a Float32 slot) is malformed.
func hexFloat(v float64, bits int) (string, error) {
	if !ir.ExactAt(v, bits) {
		return "", fmt.Errorf(fmtFloat, errMalformed, v, bits)
	}
	text := strconv.FormatFloat(v, hexFloatFormat, -1, bits)
	at := strings.LastIndex(text, exponentMark) + len(exponentMark) + 1 // past the sign: FormatFloat pads the exponent
	digits := strings.TrimLeft(text[at:], zeroDigit)
	if digits == "" {
		digits = zeroDigit
	}
	text = text[:at] + digits
	if bits == bits32 {
		text += float32Suffix
	}
	return text, nil
}

// intMacro is v as its type's INTn_C or UINTn_C macro (CODEGEN.md §8a.4 CS-08); a signed type's smallest value, whose digits are no literal of the type, is (-INTn_C(max) - 1).
func intMacro(bits int, signed bool, v int64) string {
	switch {
	case !signed:
		return fmt.Sprintf(intMacroFormat, upperUnsigned, bits, unsignedOf(v))
	case v == -(int64(1) << (bits - 1)):
		return fmt.Sprintf(intMinFormat, bits, -(v + 1))
	}
	return fmt.Sprintf(intMacroFormat, "", bits, v)
}

// wordMacro is the low bits of w, bits of them, as an unsigned literal of that width.
func wordMacro(bits int, w uint64) string {
	return fmt.Sprintf(intMacroFormat, upperUnsigned, bits, w&(^uint64(0)>>(bits64-bits)))
}

// unsignedOf is the unsigned value whose 64 bits v holds: v, or v + 2^64 for a value past INT64_MAX.
func unsignedOf(v int64) *big.Int {
	u := big.NewInt(v)
	if v < 0 {
		u.Add(u, new(big.Int).Lsh(big.NewInt(1), bits64))
	}
	return u
}

// intType is the <stdint.h> type of a width and signedness (CODEGEN.md §4.1, §8a.4 CS-07).
func intType(bits int, signed bool) string {
	if signed {
		return fmt.Sprintf(intTypeFormat, "", bits)
	}
	return fmt.Sprintf(intTypeFormat, lowerUnsigned, bits)
}

// width is a type's bit width, 64 where the IR leaves it unset (Int, Float).
func width(t ir.TypeRef) int {
	if t.Bits == 0 {
		return bits64
	}
	return t.Bits
}

// defineInt is a define's integer as C++ writes it (CODEGEN.md §7.9, DECISIONS 717): decimal, LL at or below -2^31, the smallest Int as an expression.
func defineInt(v int64) string {
	text := strconv.FormatInt(v, decimalBase)
	switch {
	case v == math.MinInt64:
		return fmt.Sprintf(intMinDefineFormat, math.MinInt64+1)
	case v <= math.MinInt32:
		return text + cppruntime.LongLongSuffix
	}
	return text
}
