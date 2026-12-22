package cppgen_test

import (
	"encoding/binary"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	// osSourceO is package o's source under osSrc; allocRowCountAt the head's row count (BINARY.md §5.2); binMaxRows the most rows and elements a file holds (BINARY.md §7).
	osSourceO       = "o/o.canon"
	allocRowCountAt = 20
	binMaxRows      = 1<<24 - 1
	// The head's size, its schema's length and the words and bits a file is laid out in (BINARY.md §5.2-§5.4); allocThree absent elements check allocNones against binwire.
	allocHeadSizeAt = 16
	allocSchemaAt   = 24
	allocSchemaLen  = 2
	allocWord       = 8
	allocBits       = 8
	allocThree      = 3
	// allocRowEnd is a row end's size, the u32 before each row (BINARY.md §5.4).
	allocRowEnd = 4
	// allocHead is the smallest head (BINARY.md §5.2): every shorter prefix of a value's file is read too, down to 0 bytes, where n × S is 0 and a refusal's text is all the bound allows.
	allocHead = 32
	// allocRefusalSlack is an empirical margin for what rendering a refusal allocates beside its text (BINARY.md §7), not a derived bound: Render also grows its names vector and builds a string per placeholder, and appends the text to one std::string, so it also allocates each capacity it outgrows, under twice the text's length rounded up to the allocator's granule (libc++: 48, 96 and 192 bytes for a 96-byte text, 240 beyond it; libstdc++: 31, 61, 121); an Open's texts here are under allocRefusalText bytes (its label `<value>.cbin`), which allocWithin checks wherever the slack is used; the Refusal's arguments fit std::string's inline buffer.
	allocRefusalSlack = 256
	allocRefusalText  = 128
)

// brAllocDriver opens each `<value> <path>` pair of its arguments from bytes, counting the bytes operator new hands out while Open runs, after one warm-up Open of the first good file (first-use costs that do not scale with the file), and prints, per file, its length, those bytes, the value's detail::k<V>AllocPerByte and the length of its refusal's text (0 when it accepts).
const brAllocDriver = `#include "o/o.gen.h"
#include <atomic>
#include <cstdio>
#include <cstdlib>
#include <new>
#include <optional>
#include <string>
#include <vector>

namespace {
std::atomic<std::size_t> g_bytes{0};
std::vector<unsigned char> Bytes(const char* path) {
    std::vector<unsigned char> out;
    std::FILE* f = nullptr;
#ifdef _MSC_VER
    if (fopen_s(&f, path, "rb") != 0) f = nullptr;
#else
    f = std::fopen(path, "rb");
#endif
    if (f == nullptr) return out;
    unsigned char block[4096];
    for (std::size_t n; (n = std::fread(block, 1, sizeof block, f)) > 0;) out.insert(out.end(), block, block + n);
    std::fclose(f);
    return out;
}
template <class Open>
std::size_t Count(Open open) {
    const std::size_t before = g_bytes.load();
    open();
    return g_bytes.load() - before;
}
}  // namespace

void* operator new(std::size_t n) {
    g_bytes += n;
    if (void* p = std::malloc(n == 0 ? 1 : n)) return p;
    throw std::bad_alloc();
}
void operator delete(void* p) noexcept { std::free(p); }
void operator delete(void* p, std::size_t) noexcept { std::free(p); }

int main(int argc, char** argv) {
    namespace o = os::o;
    for (int i = 1; i + 1 < argc; i += 2) {
        const std::string value = argv[i];
        const std::vector<unsigned char> b = Bytes(argv[i + 1]);
        std::string e;
        std::size_t n = 0, s = 0;
        if (value == "items") {
            n = Count([&] { o::Items::Open(b.data(), b.size(), e); }), s = o::detail::kItemsAllocPerByte;
        } else if (value == "hold") {
            n = Count([&] { o::Hw::Open(b.data(), b.size(), e); }), s = o::detail::kHoldAllocPerByte;
        } else if (value == "slots") {
            n = Count([&] { o::Slots::Open(b.data(), b.size(), e); }), s = o::detail::kSlotsAllocPerByte;
        } else if (value == "dots") {
            n = Count([&] { o::Dots::Open(b.data(), b.size(), e); }), s = o::detail::kDotsAllocPerByte;
        } else if (value == "notes") {
            n = Count([&] { o::Ns::Open(b.data(), b.size(), e); }), s = o::detail::kNotesAllocPerByte;
        } else {
            n = Count([&] { o::Holder::Open(b.data(), b.size(), e); }), s = o::detail::kHolderAllocPerByte;
        }
        std::printf("%s %zu %zu %zu %zu\n", i == 1 ? "warm" : value.c_str(), b.size(), n, s, e.size());
    }
    std::printf("S %zu %zu %zu %zu %zu\n", o::detail::kSlotsAllocPerByte, 8 * sizeof(std::optional<o::Dot>), o::detail::kNotesAllocPerByte,
                sizeof(o::Notes), 8 * sizeof(std::string));
    return 0;
}
`

// allocExtra is added to package o for the bound's own files (ADR-0028 §6, Tests: TestBinAllocBoundCpp, TestBinReadShortRows): slots, a list of optional Dots, each absent one a bit (none8x's shape); notes, a list of records of eight optional Strings, all absent in one byte; dots, a keyed list keyed by an Int.
const allocExtra = `
/// Slots: a list of optional dots.
record Slots {
  /// The slots.
  slots: [Dot?]
}

/// Two slots, one absent.
let slots: Slots = { slots: [none, { dx: 1 }] }

/// Eight optional strings.
record Notes {
  /// Note 0.
  n0: String?
  /// Note 1.
  n1: String?
  /// Note 2.
  n2: String?
  /// Note 3.
  n3: String?
  /// Note 4.
  n4: String?
  /// Note 5.
  n5: String?
  /// Note 6.
  n6: String?
  /// Note 7.
  n7: String?
}

/// A list of notes.
record Ns {
  /// The notes.
  ns: [Notes]
}

/// Two notes, the first with none.
let notes: Ns = { ns: [{}, { n0: "a" }] }

/// Dots keyed by their x: a keyed list file, its keys integers.
let dots: [Dot] keyed by dx = [{ dx: 1 }, { dx: 2, nm: "b" }]
`

// allocBuild is the optional-storage fixture in data mode with allocExtra added to package o.
func allocBuild(t *testing.T) *brProject {
	t.Helper()
	return brBuild(t, osSrc, brData, func(name string, s []byte) []byte {
		if name == osSourceO {
			return append(s, allocExtra...)
		}
		return s
	})
}

// allocValues are the values of package o, allocExtra's included (slots, notes, dots), whose files the bound reads.
var allocValues = []string{"items", "hold", "holder", "slots", "notes", "dots"}

// allocClaim16M is a table file whose head claims 16,777,215 rows (BINARY.md §7's claim16M): the row count at byte 20, resealed.
func allocClaim16M(good []byte) []byte {
	b := slices.Clone(good)
	binary.LittleEndian.PutUint32(b[allocRowCountAt:], binMaxRows)
	return bindiff.Reseal(b)
}

// allocNone8x is slots' file, good, with its list holding 16,777,215 absent Dots: 2 MiB of presence bits (BINARY.md §7's none8x), written by allocNones, whose layout for three is binwire's (bvEncode), so the test process never holds 16,777,215 values.
func allocNone8x(t *testing.T, p *ir.Package, v *ir.Value, good []byte) []byte {
	t.Helper()
	rec, ok := v.V.(*value.Record)
	if !ok {
		t.Fatal("slots is no record")
	}
	none := &value.None{}
	vv, three := *v, *rec
	three.Fields = []value.Value{&value.List{Elems: []value.Value{none, none, none}}}
	vv.V = &three
	if want := bvEncode(t, p, &vv); !slices.Equal(allocNones(good, allocThree), want) {
		t.Fatal("allocNones writes three absent Dots otherwise than binwire")
	}
	return allocNones(good, binMaxRows)
}

// allocNones is good, a value file of one row whose record holds one list of optional elements, with that list holding n absent ones: its row the count, a uvarint, then ⌈n / 8⌉ zero bytes (BINARY.md §4.7), written by allocRow.
func allocNones(good []byte, n int) []byte {
	row := binary.AppendUvarint(nil, uint64(n))
	return allocRow(good, append(row, make([]byte, (n+allocBits-1)/allocBits)...))
}

// allocRow is good, a value file of one row, with that row replaced by row, in the one chunk after the head (its row end, the row, padding), the directory's end moved, resealed (BINARY.md §5.4).
func allocRow(good, row []byte) []byte {
	h := int(binary.LittleEndian.Uint32(good[allocHeadSizeAt:]))
	b := slices.Clone(good[:h])
	b = binary.LittleEndian.AppendUint32(b, uint32(len(row)))
	b = append(b, row...)
	b = append(b, make([]byte, (allocWord-len(b)%allocWord)%allocWord)...)
	dirAt := allocSchemaAt + allocSchemaLen + int(binary.LittleEndian.Uint16(good[allocSchemaAt:]))
	dirAt = (dirAt + allocWord - 1) / allocWord * allocWord
	binary.LittleEndian.PutUint32(b[dirAt:], uint32(len(b)))
	return bindiff.Reseal(b)
}

// BINARY.md §7 (D-BINRESOURCE as adjudication C1 rules it; ADR-0028 §6.8, adjudication R7): reading a file of n bytes allocates at most n × detail::k<V>AllocPerByte bytes through operator new, the constant named through the header, plus the text of a refusal when it refuses (and allocRefusalSlack, its std::string's growth): each value's good file, every file of its directed hostile set (count16M among them), seeded mutants, claim16M (a head claiming 16,777,215 rows), none8x (16,777,215 absent elements in 2 MiB) and every prefix of the good file shorter than a head, 0 bytes included (the container is made only once the head is read), after a warm-up Open. S itself is the generator's: for slots, 8 × sizeof(std::optional<Dot>) (an absent element is one bit), and for notes sizeof(Notes), at least 8 × sizeof(std::string) (eight absent Strings in one byte), each computed by sizeof in the compiled driver. cells2^48 is binwire's alone (ADR-0028 §9.5: an integer domain, which no generated reader reads).
func TestBinAllocBoundCpp(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := allocBuild(t)
	files := []brFile{{"items", b.bins["items"]}}
	for _, name := range allocValues {
		p, v := b.value(t, "o", name)
		files = append(files, brFile{name, b.bins[name]})
		cases, err := bindiff.Hostile(b.bins[name], p, v, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			if c.Mode == binwire.Strict {
				files = append(files, brFile{name, c.File})
			}
		}
		for _, m := range bindiff.Mutants(b.bins[name], brMutants) {
			files = append(files, brFile{name, m.File})
		}
	}
	p, v := b.value(t, "o", "slots")
	files = append(files, brFile{"items", allocClaim16M(b.bins["items"])}, brFile{"slots", allocNone8x(t, p, v, b.bins["slots"])})
	for _, name := range allocValues {
		for n := range allocHead + 1 {
			files = append(files, brFile{name, b.bins[name][:n]})
		}
	}
	lines := allocRun(t, b, files)
	allocSizes(t, lines[len(lines)-1])
	for _, line := range lines[1 : len(lines)-1] {
		allocWithin(t, line)
	}
}

// allocRun runs brAllocDriver over files, each `<value> <path>`, the first the warm-up, and returns its lines.
func allocRun(t *testing.T, b *brProject, files []brFile) []string {
	t.Helper()
	dir := t.TempDir()
	var args []string
	for i, f := range files {
		path := filepath.Join(dir, fmt.Sprintf("%04d%s", i, binExt))
		writeBytes(t, path, f.data)
		args = append(args, f.value, path)
	}
	return allocRunArgs(t, b, args)
}

// allocRunArgs runs brAllocDriver with args, `<value> <path>` pairs, the first the warm-up, and returns its lines.
func allocRunArgs(t *testing.T, b *brProject, args []string) []string {
	t.Helper()
	dir, sources := stLayout(t, b.cpp, brAllocDriver)
	return strings.Split(strings.TrimSpace(brRunOne(t, dir, sources, args)), "\n")
}

// allocWithin checks one driver line, `<value> <n> <bytes allocated> <S> <refusal's length>`: allocated ≤ n × S, plus the refusal's text and allocRefusalSlack when it refuses, for every n, 0 included; a text under allocRefusalText bytes wherever the slack is used.
func allocWithin(t *testing.T, line string) {
	t.Helper()
	f := strings.Fields(line)
	n, _ := strconv.Atoi(f[1])
	got, _ := strconv.Atoi(f[2])
	s, _ := strconv.Atoi(f[3])
	text, _ := strconv.Atoi(f[4])
	bound := n * s
	if text > 0 {
		bound += text + allocRefusalSlack
	}
	if got > bound || got > n*s && text >= allocRefusalText {
		t.Errorf("%s: a file of %d bytes allocated %d bytes, past %d × %d plus a refusal of %d bytes and %d", f[0], n, got, n, s, text, allocRefusalSlack)
	}
}

// allocSizes checks the driver's last line, `S <slots' S> <8 × sizeof(std::optional<Dot>)> <notes' S> <sizeof(Notes)> <8 × sizeof(std::string)>`.
func allocSizes(t *testing.T, line string) {
	t.Helper()
	var slots, optDot, notes, sizeNotes, strings8 int
	if _, err := fmt.Sscanf(line, "S %d %d %d %d %d", &slots, &optDot, &notes, &sizeNotes, &strings8); err != nil {
		t.Fatalf("%q: %v", line, err)
	}
	if slots != optDot {
		t.Errorf("slots' S is %d, not 8 × sizeof(std::optional<Dot>) = %d", slots, optDot)
	}
	if notes != sizeNotes || notes < strings8 {
		t.Errorf("notes' S is %d, not sizeof(Notes) = %d of at least 8 × sizeof(std::string) = %d", notes, sizeNotes, strings8)
	}
}

// brRunOne builds sources in dir with the first compiler cxx.Toolchain finds and runs it with args.
func brRunOne(t *testing.T, dir string, sources, args []string) string {
	t.Helper()
	out, err := buildOne(brFirst(t, dir, sources), args)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
