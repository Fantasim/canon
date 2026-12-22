package cppgen_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// brSrc is the binary readers' fixture: a snapshot of zones and links, gates with dependent values, tags of a refined count.
const brSrc = "testdata/binread/src"

// brSnapDriver loads the fixture's snapshot from each directory of its arguments and prints `OK` or the error; then opens each `tags` and `gates` file of the remaining `<value> <path>` pairs, a verdict block each.
const brSnapDriver = `#include "r/r.gen.h"
#include <cstdio>
#include <memory>
#include <string>
#include <vector>

namespace {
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
template <class T>
void Show(const std::shared_ptr<const T>& p, const std::string& error) {
    if (p) {
        std::printf("OK\n");
    } else {
        std::printf("ERR %s\n", error.c_str());
    }
}
}  // namespace

int main(int argc, char** argv) {
    for (int i = 1; i + 1 < argc; i += 2) {
        const std::string value = argv[i];
        std::printf("== %s\n", argv[i + 1]);
        std::string e;
        if (value == "snapshot") {
            Show(br::r::RSnapshot::Load(argv[i + 1], e), e);
            continue;
        }
        const std::vector<unsigned char> b = Bytes(argv[i + 1]);
        if (value == "tags") Show(br::r::Tags::Open(b.data(), b.size(), e), e);
        else Show(br::r::Gates::Open(b.data(), b.size(), e), e);
    }
    return 0;
}
`

// brSnapCase is one snapshot directory: its zones and links files (nil: missing) and the text it is refused with, "" for none.
type brSnapCase struct {
	name         string
	zones, links []byte
	want         func(dir string) string
}

// brBreak is f with its byte at i flipped and, when reseal, its checksums recomputed.
func brBreak(f []byte, i int, reseal bool) []byte {
	b := bytes.Clone(f)
	b[i] ^= 0xFF
	if reseal {
		bindiff.Reseal(b)
	}
	return b
}

// CODEGEN.md §5.11, ADR-0028 §6.14 (adjudication C2: Go's order): the snapshot reads and head-checks each file in the declaration order of its @reload values, every head first, then every file's rows in that order: a bad head in the second file is reported before a structural fault in the first file's rows; a bad head in the first file before a missing second file; a link naming a zone no zone file holds is `noEntry` when it is read, before a later structural fault of the same file; texts name the path.
func TestBinReadSnapshotOrder(t *testing.T) {
	t.Parallel()
	b := brBuild(t, brSrc, brData, func(_ string, s []byte) []byte { return s })
	zones, links := b.bins["zones"], b.bins["links"]
	badRow := brBreak(zones, len(zones)-8-1, true)         // a byte of the last row's padding area: a structural fault of the rows
	badHead := brBreak(links, 0, false)                    // the magic: notData
	refAt := bytes.Index(links, []byte("\x02l1\x01a")) + 3 // l1's ref to zone "a"
	badRef := bytes.Clone(links)
	badRef[refAt+1] = 'q'
	badRef = brBreak(badRef, len(badRef)-8-1, true)
	notData := func(file string) func(string) string {
		return func(dir string) string { return diag.E8154.TextNotData(dir + "/" + file) }
	}
	cases := []brSnapCase{
		{"second head first", badRow, badHead, notData("links.cbin")},
		{"first head, then missing", brBreak(zones, 0, false), nil, notData("zones.cbin")},
		{"noEntry when read", zones, badRef, func(dir string) string {
			return diag.E8154.TextNoEntry(dir+"/links.cbin", int64(refAt), "Link.to", "q")
		}},
	}
	dir, sources := stLayout(t, b.cpp, brSnapDriver)
	var args, want []string
	for i, c := range cases {
		d := filepath.Join(dir, "snap", string(rune('a'+i)))
		writeBytes(t, filepath.Join(d, "zones"+binExt), c.zones)
		if c.links != nil {
			writeBytes(t, filepath.Join(d, "links"+binExt), c.links)
		} else if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		args, want = append(args, "snapshot", d), append(want, "== "+d+"\nERR "+c.want(d)+"\n")
	}
	got, err := buildOne(brFirst(t, dir, sources), args)
	if err != nil {
		t.Fatal(err)
	}
	if got != strings.Join(want, "") {
		t.Errorf("snapshot verdicts:\n%s\nwant\n%s", got, strings.Join(want, ""))
	}
}

// BINARY.md §6.1 step 14 (adjudication R5), CODEGEN.md §5.15: tags, a keyed list whose count refinement is ..=2, read from a file of three rows (one a build with ..=3 writes: a refinement is no part of the schema, BINARY.md §2), its first chunk's checksum broken, is `elementCount` with the value's name as its site, at byte 20, before the chunk's fault; binwire.Verdict says the same.
func TestBinReadRefCount(t *testing.T) {
	t.Parallel()
	three := brBuild(t, brSrc, brData, func(_ string, s []byte) []byte { return s })
	two := brBuild(t, brSrc, brData, func(_ string, s []byte) []byte {
		s = bytes.Replace(s, []byte("(..=3)"), []byte("(..=2)"), 1)
		return bytes.Replace(s, []byte(`, { name: "z" }]`), []byte("]"), 1)
	})
	file := three.bins["tags"]
	file = brBreak(file, len(file)-1, false)
	p, v := two.value(t, "r", "tags")
	want := brWant(t, p, v, file, nil)
	if want.Err != diag.E8154.TextElementCount("tags.cbin", 20, "tags", "..=2") {
		t.Fatalf("binwire: %q", want.Err)
	}
	brCompare(t, brRun(t, two, brSnapDriver, nil, []brFile{{"tags", file}}), []bindiff.Result{want}, []string{"tags"})
}

// BIN-12 (BINARY.md §4.11, §6.3; DECISIONS 636; ADR-0028 §6.6 B5): every hostile file and mutant of gates gives binwire.Verdict's verdict: a tag differing from a discriminant inside the record (Gate.own, by kind) is `armMismatch` at the tag; one whose discriminant crosses a ref (Gate.far, by to.kind) is read by the tag; and a data emit holds no key-to-branch table.
func TestBinReadDepTag(t *testing.T) {
	t.Parallel()
	b := brBuild(t, brSrc, brData, func(_ string, s []byte) []byte { return s })
	if src := string(b.cpp["r/r.gen.cpp"]); strings.Contains(src, "Branches") {
		t.Error("a data emit holds a key-to-branch table")
	}
	p, v := b.value(t, "r", "gates")
	cases, err := bindiff.Hostile(b.bins["gates"], p, v, nil)
	if err != nil {
		t.Fatal(err)
	}
	files, want, names := []brFile(nil), []bindiff.Result(nil), []string(nil)
	arm := false
	for _, c := range cases {
		if c.Mode == binwire.Strict {
			arm = arm || strings.HasPrefix(c.Name, "armMismatch.")
			files, names = append(files, brFile{"gates", c.File}), append(names, c.Name)
			want = append(want, brWant(t, p, v, c.File, c.Held))
		}
	}
	for _, m := range bindiff.Mutants(b.bins["gates"], brMutants) {
		files, names, want = append(files, brFile{"gates", m.File}), append(names, "mutant"), append(want, brWant(t, p, v, m.File, nil))
	}
	if !arm {
		t.Error("the hostile set of gates holds no armMismatch file")
	}
	brCompare(t, brRun(t, b, brSnapDriver, nil, files), want, names)
}
