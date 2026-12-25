package ppc

import "math/bits"

// extend is the low width bits of v, a signed number, as a word of the same value: the processor's signed numbers
// are kept as words, so that no conversion of the host's can lose a bit.
func extend(v, width uint32) uint32 {
	sign := uint32(1) << (width - 1)
	return (v&(sign<<1-1) ^ sign) - sign
}

// negative reports the sign bit.
func negative(v uint32) bool { return v&signBit != 0 }

// magnitude is v's distance from 0 as a signed number.
func magnitude(v uint32) uint32 {
	if negative(v) {
		return -v
	}
	return v
}

// shiftSigned shifts v right by by, its sign filling from the left.
func shiftSigned(v, by uint32) uint32 {
	if negative(v) {
		return ^(^v >> by)
	}
	return v >> by
}

// multiplyHighSigned is the high word of the signed product.
func multiplyHighSigned(a, b uint32) uint32 {
	hi, _ := bits.Mul32(a, b)
	if negative(a) {
		hi -= b
	}
	if negative(b) {
		hi -= a
	}
	return hi
}

// quotientSigned is a divided by b, truncated toward 0, for a b that is not 0 and a quotient that fits.
func quotientSigned(a, b uint32) uint32 {
	q := magnitude(a) / magnitude(b)
	if negative(a) != negative(b) {
		return -q
	}
	return q
}

// compared is less, greater or equal as a CR field's bits.
func compared(a, b uint32) uint32 {
	switch {
	case a < b:
		return crLess
	case a > b:
		return crGreater
	}
	return crEqual
}

// comparedSigned is compared of the signed numbers: their order is the unsigned one with the sign bit turned.
func comparedSigned(a, b uint32) uint32 { return compared(a^signBit, b^signBit) }
