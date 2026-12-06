package binwire

import (
	"encoding/binary"
	"hash/crc32"
)

// crcTable is CRC-32C's, the Castagnoli polynomial (BINARY.md §3).
var crcTable = crc32.MakeTable(crc32.Castagnoli)

// appendUvarint is minimal unsigned LEB128, at most 10 bytes (BINARY.md §3).
func appendUvarint(b []byte, x uint64) []byte { return binary.AppendUvarint(b, x) }

// appendSvarint is the uvarint of n's zigzag form, 2n or −2n − 1 (BINARY.md §3).
func appendSvarint(b []byte, n int64) []byte { return binary.AppendVarint(b, n) }

// appendBits is a bit set: bit i in byte i/8 at weight 2^(i mod 8), the last byte's spare bits 0 (BINARY.md §3).
func appendBits(b []byte, bits []bool) []byte {
	start := len(b)
	b = append(b, make([]byte, (len(bits)+bitsPerByte-1)/bitsPerByte)...)
	for i, set := range bits {
		if set {
			b[start+i/bitsPerByte] |= 1 << (i % bitsPerByte)
		}
	}
	return b
}

// pad8 is b with zero bytes up to the next multiple of 8 of its length (BINARY.md §3).
func pad8(b []byte) []byte {
	return append(b, make([]byte, padLen(len(b)))...)
}

func padLen(n int) int { return (align - n%align) % align }

func crc(b []byte) uint32 { return crc32.Checksum(b, crcTable) }

func appendU32(b []byte, x uint32) []byte { return binary.LittleEndian.AppendUint32(b, x) }
