package cppruntime

import (
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"math/rand/v2"
	"testing"
)

// The CRC corpus: its driver, the check value of BINARY.md §3, and a buffer long enough for every length and offset.
const (
	crcMain     = "bin_crc_main.cpp"
	crcCheck    = "123456789"
	crcCheckSum = 0xE3069283
	crcSeed     = 20261206
	crcLongest  = 4096 + 8
	crcOK       = "ok"
	crcFormat   = "%08x %s"
)

// TestBinRuntimeCRC proves BINARY.md §3 and CODEGEN.md §7.5a: Crc32c of "123456789" is 0xE3069283, equals Go's Castagnoli CRC, and its slicing-by-8 over the eight constexpr tables equals a one-table loop on every length 0-4,096 at every offset 0-7, on every compiler row.
func TestBinRuntimeCRC(t *testing.T) {
	r := rand.New(rand.NewPCG(crcSeed, crcSeed))
	long := make([]byte, crcLongest)
	for i := range long {
		long[i] = byte(r.Uint32())
	}
	castagnoli := crc32.MakeTable(crc32.Castagnoli)
	cases := []probeCase{
		{hex.EncodeToString([]byte(crcCheck)) + newline, fmt.Sprintf(crcFormat, uint32(crcCheckSum), crcOK)},
		{hex.EncodeToString(long) + newline, fmt.Sprintf(crcFormat, crc32.Checksum(long, castagnoli), crcOK)},
		{newline, fmt.Sprintf(crcFormat, 0, crcOK)},
	}
	if got := crc32.Checksum([]byte(crcCheck), castagnoli); got != crcCheckSum {
		t.Fatalf("Go's Castagnoli CRC of %q is %08x, BINARY.md §3 says %08x", crcCheck, got, crcCheckSum)
	}
	eachCompiler(t, crcMain, checkedFlags(), func(t *testing.T, exe string) {
		compareOutput(t, crcMain, exe, cases)
	})
}
