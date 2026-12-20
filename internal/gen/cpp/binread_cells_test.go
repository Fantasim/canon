package cppgen_test

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// cellsSrc is e.b, baked, whose Band's lookup bonus takes two refs into its table items, and e.a, in data mode, whose zone holds a Band: the zone's file writes two id domains, each a count then its keys (BINARY.md §4.12).
var cellsSrc = map[string]string{
	"b/b.canon": `/// Items and bands, baked.
package b

/// An item.
record Item {
  /// Its rank.
  rank: Int
}

/// The items.
let items: table Item = {
  low { rank: 1 }
  high { rank: 2 }
}

/// A band.
record Band {
  /// Its base.
  base: Int
  /// Its bonus for two items.
  export fn bonus(self, t: ref items, u: ref items) -> Int { return self.base + t.rank + u.rank }
}

emit cpp { out: "@out/cpp/e/b/out", namespace: "e::b", mode: baked }
`,
	"a/a.canon": `/// A zone, in data mode.
package a

import b { Band }

/// A zone.
record Zone {
  /// Its band.
  band: Band
}

/// The zone.
let zone: Zone = { band: { base: 3 } }

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/e/a/out", namespace: "e::a", mode: data }
`,
}

// cellsDriver prints the verdict of e.a's Zone::Open on each path of its arguments, as bindiff.Parse reads a driver's output.
const cellsDriver = `#include "e/a/out/a.gen.h"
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
        const auto zone = e::a::Zone::Open(b.data(), b.size(), e);
        std::printf("== %s\n%s%s\n", argv[i], zone != nullptr ? "OK" : "ERR ", zone != nullptr ? "" : e.c_str());
    }
    return 0;
}
`

// cellsWide is the count of the first domain of cellsEmpty: past the 8,192 cells on its own (types.MaxLookupCells).
const cellsWide = 9000

// cellsEmpty is the zone's good file with its lookup's domains {cellsWide, 0}: the first cellsWide empty keys, the second none, and no cell; one row, its framing rewritten and resealed (allocRow).
func cellsEmpty(t *testing.T, good []byte) []byte {
	t.Helper()
	h := int(binary.LittleEndian.Uint32(good[allocHeadSizeAt:]))
	row := good[h+allocRowEnd : h+allocRowEnd+int(binary.LittleEndian.Uint32(good[h:]))]
	at := bytes.Index(row, []byte("\x02\x04high\x03low\x02\x04high"))
	if at < 0 {
		t.Fatalf("no lookup domains in the zone's row % x", row)
	}
	lookup := binary.AppendUvarint(nil, cellsWide)
	lookup = append(lookup, make([]byte, cellsWide)...)
	return allocRow(good, append(slices.Clone(row[:at]), append(lookup, 0)...))
}

// BINARY.md §6.3 "A lookup" (BIN-24), §4.12: the product of a lookup's domain counts is at most 8,192, computed without overflow, so a domain of count 0 makes it 0 whatever the others' counts: a lookup whose domains count {9000, 0} is not `cells`, it reads on to its domains' order, which binwire.Verdict refuses with `domainOrder` at the second empty key; the C++ reader gives the same verdict, byte for byte (binwire's cellCount).
func TestBinReadEmptyDomainCells(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := brSources(t, cellsSrc)
	p, v := b.value(t, "a", "zone")
	file := cellsEmpty(t, b.bins["zone"])
	want := brWant(t, p, v, file, nil)
	if want.OK || want.Err == "" {
		t.Fatalf("binwire accepts the file: %+v", want)
	}
	run, sources := stLayout(t, b.cpp, cellsDriver)
	path := filepath.Join(run, "empty"+binExt)
	writeBytes(t, path, file)
	text := "== " + path + "\nERR " + want.Err + "\n"
	for _, out := range buildAndRun(t, run, sources, path) {
		res, err := bindiff.Parse(bytes.NewReader([]byte(out)))
		if err != nil || len(res) != 1 || res[0].OK || res[0].Err != want.Err {
			t.Errorf("got:\n%s\nwant:\n%s", out, text)
		}
	}
}
