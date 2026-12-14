package smoke

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The framing Reseal reads (BINARY.md §5.2-§5.4, §5.8): the kind at byte 12, the head size H at 16, the
// row count at 20, the schema's length at 24 and its text from 26; the directory follows the schema,
// padded to 8, one 8-byte entry (end, CRC-32C) per chunk; the head's CRC is at H - 8.
const (
	kindAt      = 12
	headSizeAt  = 16
	rowCountAt  = 20
	schemaAt    = 24
	schemaFirst = 26
	entryBytes  = 8
	headTail    = 8
	minHead     = 32
	chunkRows   = 256
	kindValue   = 0
	align       = 8
	checksumTxt = "checksum"
)

// hostileDir is where `make fuzz-open-binary` copies the acceptance package's hostile set
// (examples/features/binary/hostile, GOLDEN-BINVERDICT's), when it exists.
const hostileDir = "hostile"

// reseal recomputes in place the CRC-32C of each chunk the directory names, then the head's, as
// binwire's FuzzBinMutate does: a part whose bounds b does not hold is left as it is. It returns b.
func reseal(b []byte) []byte {
	if len(b) < minHead {
		return b
	}
	h := int(binary.LittleEndian.Uint32(b[headSizeAt:]))
	if h < minHead || h > len(b) {
		return b
	}
	chunks := 1
	if b[kindAt] != kindValue {
		chunks = (int(binary.LittleEndian.Uint32(b[rowCountAt:])) + chunkRows - 1) / chunkRows
	}
	table := crc32.MakeTable(crc32.Castagnoli)
	dirAt := (schemaFirst + int(binary.LittleEndian.Uint16(b[schemaAt:])) + align - 1) &^ (align - 1)
	start := h
	for c := range chunks {
		entry := dirAt + entryBytes*c
		if entry+entryBytes > h-headTail {
			break
		}
		end := int(binary.LittleEndian.Uint32(b[entry:]))
		if end < start || end > len(b) {
			break
		}
		binary.LittleEndian.PutUint32(b[entry+4:], crc32.Checksum(b[start:end], table))
		start = end
	}
	binary.LittleEndian.PutUint32(b[h-headTail:], crc32.Checksum(b[:h-headTail], table))
	return b
}

// FuzzOpenBinary feeds arbitrary bytes to every generated Go reader of the acceptance package
// (ADR-0028 §9.7, IMPLEMENTATION-PLAN.md §7.7): none may panic or hang, and after an accepted Open
// every getter of every row must return. Each input is tried as it is and with its checksums
// resealed, so that it reaches past the checksums. The seeds are the package's binary goldens and
// its hostile set.
func FuzzOpenBinary(f *testing.F) {
	seeds, err := files(dataDir)
	if err != nil {
		f.Fatal(err)
	}
	for _, p := range seeds {
		b, err := os.ReadFile(p)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		for _, in := range [][]byte{b, reseal(append([]byte(nil), b...))} {
			for _, o := range openers {
				if v, err := o.open(append([]byte(nil), in...)); err == nil {
					dump(v)
				}
			}
		}
	})
}

// TestResealKeepsGoodFiles: resealing a good file changes no byte, and the readers accept it.
func TestResealKeepsGoodFiles(t *testing.T) {
	for _, o := range openers {
		good := readData(t, o.name)
		sealed := reseal(append([]byte(nil), good...))
		if string(sealed) != string(good) {
			t.Errorf("%s: reseal changed a good file", o.name)
		}
		if _, err := o.open(sealed); err != nil {
			t.Errorf("%s: a resealed good file is refused: %v", o.name, err)
		}
	}
}

// TestResealPassesChecksums: a one-byte change inside the chunks is refused at a checksum, and,
// resealed, is judged past it (accepted, or refused by another rule).
func TestResealPassesChecksums(t *testing.T) {
	for _, o := range openers {
		b := readData(t, o.name)
		h := int(binary.LittleEndian.Uint32(b[headSizeAt:]))
		b[h+(len(b)-h)/2] ^= 1
		if _, err := o.open(append([]byte(nil), b...)); err == nil || !strings.Contains(err.Error(), checksumTxt) {
			t.Errorf("%s: the changed file is not refused at a checksum: %v", o.name, err)
		}
		if _, err := o.open(reseal(append([]byte(nil), b...))); err != nil && strings.Contains(err.Error(), checksumTxt) {
			t.Errorf("%s: the resealed file is still refused at a checksum: %v", o.name, err)
		}
	}
}

// TestHostileSeedsDoNotPanic: every file of the hostile set, when present, is opened by every
// reader and, if accepted, walked; the verdicts are TestBinaryVerdicts'.
func TestHostileSeedsDoNotPanic(t *testing.T) {
	seeds, err := files(filepath.Join(dataDir, hostileDir))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range seeds {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range openers {
			if v, err := o.open(append([]byte(nil), b...)); err == nil {
				dump(v)
			}
		}
	}
}
