package cppgen_test

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// The layout TestBinReadShortRows writes (BINARY.md §5.2-§5.5): a keyed list file's head is its fixed part and schema, padded, the directory of ⌈R / 256⌉ entries (a u32 end, a u32 CRC), the key column (R i64 keys, here 0 to R − 1), the order (R u32 row numbers), padding and the head checksum; each chunk here is 8 zero bytes.
const (
	shortHeadSizeAt = 16
	shortSchemaAt   = 24
	shortSchemaLen  = 2
	shortWord       = 8
	shortKey        = 8
	shortOrder      = 4
	shortChunkRows  = 256
	shortChunks     = (binMaxRows + shortChunkRows - 1) / shortChunkRows
)

// shortRows is good, dots' keyed list file, made to claim 16,777,215 rows over 65,536 chunks of 8 bytes each: a whole and valid head, resealed, each chunk far too short for its 256 rows' ends (ADR-0028 §6.8, R6).
func shortRows(good []byte) []byte {
	pad := func(n int) int { return (n + shortWord - 1) / shortWord * shortWord }
	dirAt := pad(shortSchemaAt + shortSchemaLen + int(binary.LittleEndian.Uint16(good[shortSchemaAt:])))
	head := pad(dirAt+shortWord*shortChunks+(shortKey+shortOrder)*binMaxRows) + shortWord
	b := make([]byte, 0, head+shortWord*shortChunks)
	b = append(b, good[:dirAt]...)
	binary.LittleEndian.PutUint32(b[shortHeadSizeAt:], uint32(head))
	binary.LittleEndian.PutUint32(b[allocRowCountAt:], binMaxRows)
	for i := range shortChunks {
		b = binary.LittleEndian.AppendUint32(b, uint32(head+shortWord*(i+1)))
		b = binary.LittleEndian.AppendUint32(b, 0)
	}
	for i := range binMaxRows {
		b = binary.LittleEndian.AppendUint64(b, uint64(i))
	}
	for i := range binMaxRows {
		b = binary.LittleEndian.AppendUint32(b, uint32(i))
	}
	b = append(b, make([]byte, head-len(b)+shortWord*shortChunks)...)
	return bindiff.Reseal(b)
}

// ADR-0028 §6.8 (adjudication R6, Gap 7), BINARY.md §5.4, §6.3, §7: a keyed list file whose head claims 16,777,215 rows over 65,536 chunks of 8 bytes is refused with binwire.Verdict's text by the generated reader built with -fsanitize=address,undefined,alignment, with each compiler in turn; opening it allocates at most n × detail::kDotsAllocPerByte bytes, n its length, and less than 16,777,215 rows' storage: the bytes after its head cannot hold R rows, so rows are read chunk by chunk, each chunk's once its row ends are proved, never into rows_ sized by the claim.
func TestBinReadShortRows(t *testing.T) { // serial: under -race its 200 MB file takes the binary to 6 GB
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := allocBuild(t)
	path, want := shortRowsHelper(t)
	dir, sources := stLayout(t, b.cpp, shortDriver)
	all, include := cxx.Toolchain(t)
	for _, cc := range rowsFor(t, all, brSanitize) { // one at a time: each run holds the 200 MB file
		out, err := buildOne(build{cc: cc, include: include, bin: filepath.Join(dir, exe(filepath.Base(cc))), dir: dir, mode: brSanitize, sources: sources}, []string{path})
		if err != nil || out != "ERR "+want+"\n" {
			t.Errorf("%s: %v %q, want ERR %q", filepath.Base(cc), err, out, want)
		}
	}
	good := filepath.Join(dir, "dots"+binExt)
	writeBytes(t, good, b.bins["dots"])
	lines := allocRunArgs(t, b, []string{"dots", good, "dots", path})
	allocWithin(t, lines[1])
	f := strings.Fields(lines[1])
	if got, err := strconv.Atoi(f[shortBytesField]); err != nil || got >= binMaxRows*shortRowFloor {
		t.Errorf("opening it allocated %s bytes (%v): rows sized by the claim", f[shortBytesField], err)
	}
}

// shortRowsEnv names, in the test binary TestBinReadShortRows starts again, the directory TestBinReadShortRowsFile writes the file and binwire's text into: building it and judging it take about 2 GB, which the test process itself must not reach (a compiler forked from it inherits its peak RSS, which TestBulkCompilesBounded reads).
const (
	shortRowsEnv  = "CANON_TEST_SHORTROWS_DIR"
	shortFile     = "short.cbin"
	shortWantFile = "want.txt"
)

// shortRowsHelper runs TestBinReadShortRowsFile in a child process and returns the path of the file it wrote and binwire.Verdict's text on it; the test process never holds the file.
func shortRowsHelper(t *testing.T) (path, want string) {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestBinReadShortRowsFile$", "-test.count=1")
	cmd.Env = append(os.Environ(), shortRowsEnv+"="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("helper: %v\n%s", err, out)
	}
	text, err := os.ReadFile(filepath.Join(dir, shortWantFile))
	if err != nil || len(text) == 0 {
		t.Fatalf("binwire accepts a head claiming 16,777,215 rows over 8-byte chunks (%v)", err)
	}
	return filepath.Join(dir, shortFile), string(text)
}

// TestBinReadShortRowsFile is TestBinReadShortRows' helper, run only in the child process it starts: it writes shortRows' file and binwire.Verdict's text on it ("" when accepted).
func TestBinReadShortRowsFile(t *testing.T) {
	dir := os.Getenv(shortRowsEnv)
	if dir == "" {
		t.Skip("TestBinReadShortRows' helper")
	}
	b := allocBuild(t)
	p, v := b.value(t, "o", "dots")
	short := shortRows(b.bins["dots"])
	writeBytes(t, filepath.Join(dir, shortFile), short)
	writeBytes(t, filepath.Join(dir, shortWantFile), []byte(brWant(t, p, v, short, nil).Err))
}

// shortBytesField is the bytes field of an allocation line (`<value> <n> <bytes> <S> <refusal's length>`); shortRowFloor bytes per claimed row stay below a Dot's storage (an Int and an optional String, 40 bytes or more) and above what the head's key and order copies take (12).
const (
	shortBytesField = 2
	shortRowFloor   = 32
)

// shortDriver opens the file argv[1] names as o's dots and prints `OK` or `ERR <text>`.
const shortDriver = `#include "o/o.gen.h"
#include <cstdio>
#include <string>
#include <vector>

int main(int argc, char** argv) {
    for (int i = 1; i < argc; ++i) {
        std::vector<unsigned char> b;
        std::FILE* f = nullptr;
#ifdef _MSC_VER
        if (fopen_s(&f, argv[i], "rb") != 0) f = nullptr;
#else
        f = std::fopen(argv[i], "rb");
#endif
        if (f != nullptr) {
            unsigned char block[4096];
            for (std::size_t n; (n = std::fread(block, 1, sizeof block, f)) > 0;) b.insert(b.end(), block, block + n);
            std::fclose(f);
        }
        std::string e;
        if (os::o::Dots::Open(b.data(), b.size(), e) != nullptr) {
            std::printf("OK\n");
        } else {
            std::printf("ERR %s\n", e.c_str());
        }
    }
    return 0;
}
`
