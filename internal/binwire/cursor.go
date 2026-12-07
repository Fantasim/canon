package binwire

import (
	"encoding/binary"
	"math"
	"unicode/utf8"
)

// cursor reads the items of one row (BINARY.md §6.3): pos the next byte and end the row's end, both offsets from the start of the file b. Each item is checked within its row, then its form; the caller checks its range.
type cursor struct {
	b        []byte
	pos, end int
}

// left is the bytes left in the row.
func (c *cursor) left() int { return c.end - c.pos }

// take is the next n bytes of the row and their offset, `truncated` at at when they run past it.
func (c *cursor) take(n, at int) ([]byte, error) {
	if (n < 0 || n > c.left()) && kept(vTruncated) {
		return nil, refuseAt(vTruncated, int64(at))
	}
	b := c.b[c.pos : c.pos+n]
	c.pos += n
	return b, nil
}

// uvarint is a minimal LEB128 of at most 10 bytes (BINARY.md §3): `truncated` past the row, `varintLong` for a tenth byte other than 01, `varintPadded` for a last byte 00 after the first, all at its first byte.
func (c *cursor) uvarint() (uint64, int, error) {
	at := c.pos
	var x uint64
	for i := range maxVarintBytes {
		if c.pos >= c.end && kept(vTruncated) {
			return 0, at, refuseAt(vTruncated, int64(at))
		}
		b := c.b[c.pos]
		c.pos++
		if i == maxVarintBytes-1 && b != varintLast && kept(vVarintLong) {
			return 0, at, refuseAt(vVarintLong, int64(at))
		}
		x |= uint64(b&varintPayload) << (varintGroup * i)
		if b < varintMore {
			if b == 0 && i > 0 && kept(vVarintPadded) {
				return 0, at, refuseAt(vVarintPadded, int64(at))
			}
			return x, at, nil
		}
	}
	// Unreachable while the tenth byte's check above holds: this guard alone removed is an equivalent mutant.
	if !kept(vVarintLong) {
		return x, at, nil
	}
	return 0, at, refuseAt(vVarintLong, int64(at))
}

// svarint is the zigzag integer a uvarint holds (BINARY.md §3).
func (c *cursor) svarint() (int64, int, error) {
	u, at, err := c.uvarint()
	return int64(u>>1) ^ -int64(u&1), at, err
}

// flag is a Bool or presence byte, 00 or 01, else `boolByte` (BINARY.md §4.1, §4.3).
func (c *cursor) flag() (bool, int, error) {
	at := c.pos
	b, err := c.take(1, at)
	if err != nil {
		return false, at, err
	}
	if b[0] > 1 && kept(vBoolByte) {
		return false, at, refuseAt(vBoolByte, int64(at), int64(b[0]))
	}
	return b[0] == 1, at, nil
}

// float is a little-endian IEEE float of bits bits, refused `float` when NaN, infinite or negative zero (BINARY.md §4.1): its value, widened, and its bytes.
func (c *cursor) float(bits int) (float64, []byte, error) {
	at := c.pos
	b, err := c.take(bits/bitsPerByte, at)
	if err != nil {
		return 0, nil, err
	}
	f := floatBytes(b)
	if (math.IsNaN(f) || math.IsInf(f, 0) || f == 0 && math.Signbit(f)) && kept(vFloat) {
		return 0, nil, refuseAt(vFloat, int64(at))
	}
	return f, b, nil
}

// floatBytes is the float the 4 or 8 little-endian bytes b hold, widened (BINARY.md §6.6).
func floatBytes(b []byte) float64 {
	if len(b) == u32Bytes {
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(b))
}

// toInt64 is u, at most math.MaxInt64.
func toInt64(u uint64) int64 {
	if u > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(u)
}

// toUint64 is n, at least 0.
func toUint64(n int64) uint64 {
	if n < 0 {
		return 0
	}
	return uint64(n)
}

// asInt64 is the two's-complement integer the 64 bits u hold (an i64 key column entry, BINARY.md §5.5).
func asInt64(u uint64) int64 { return int64(u>>1)<<1 | int64(u&1) }

// text is a String: its length, then within the row (`truncated`), then UTF-8 (`utf8`), both at the length's first byte (BINARY.md §6.3).
func (c *cursor) text() (string, int, error) {
	n, at, err := c.uvarint()
	if err != nil {
		return "", at, err
	}
	if n > toUint64(int64(c.left())) && kept(vTruncated) {
		return "", at, refuseAt(vTruncated, int64(at))
	}
	b, _ := c.take(int(toInt64(n)), at)
	if !utf8.Valid(b) && kept(vUTF8) {
		return "", at, refuseAt(vUTF8, int64(at))
	}
	return string(b), at, nil
}

// bitSet is a bit set of n bits, within the row, its bits past n 0, else `bitSet` at its first byte (BINARY.md §3).
func (c *cursor) bitSet(n int) ([]byte, int, error) {
	at := c.pos
	b, err := c.take((n+bitsPerByte-1)/bitsPerByte, at)
	if err != nil {
		return nil, at, err
	}
	if !spareClear(b, n) && kept(vBitSet) {
		return nil, at, refuseAt(vBitSet, int64(at))
	}
	return b, at, nil
}

// spareClear reports a bit set of n bits whose bits past n are 0.
func spareClear(b []byte, n int) bool {
	if n%bitsPerByte == 0 || len(b) == 0 {
		return true
	}
	return b[len(b)-1]>>(n%bitsPerByte) == 0
}

// bitAt is bit i of the bit set b.
func bitAt(b []byte, i int) bool { return b[i/bitsPerByte]&(1<<(i%bitsPerByte)) != 0 }

// u32At is the little-endian u32 at offset i of b, which holds it (BINARY.md §6.6).
func u32At(b []byte, i int) int64 { return int64(binary.LittleEndian.Uint32(b[i:])) }
