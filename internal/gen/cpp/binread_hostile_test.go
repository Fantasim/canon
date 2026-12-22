package cppgen_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// brDriver is a verdict driver of the optional-storage fixture's data emit: each `<value> <path>` pair of its arguments opened from bytes through its container's or record's Open, its verdict printed as bindiff.Parse reads it (`== <path>`, then `OK` or `ERR <text>`; ADR-0028 §9.6 Decision 1).
const brDriver = `#include "o/o.gen.h"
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
        const std::vector<unsigned char> b = Bytes(argv[i + 1]);
        std::printf("== %s\n", argv[i + 1]);
        std::string e;
        if (value == "items") Show(os::o::Items::Open(b.data(), b.size(), e), e);
        else if (value == "hold") Show(os::o::Hw::Open(b.data(), b.size(), e), e);
        else if (value == "holder") Show(os::o::Holder::Open(b.data(), b.size(), e), e);
        else Show(os::o::OpenWnone(b.data(), b.size(), e), e);
    }
    return 0;
}
`

// brSanitize are the flags a hostile file's reader is built with: address, undefined behaviour and alignment, no recovery (ADR-0028 §6, Tests: TestBinReadHostile).
var brSanitize = []string{"-fsanitize=address,undefined,alignment", "-fno-sanitize-recover=all", "-fno-omit-frame-pointer"}

// brValues are the fixture's values the driver opens.
var brValues = []string{"items", "wnone", "hold", "holder"} // wnone is read by its free OpenWnone: W has two values, so no static Open (CODEGEN.md §5.9; log-2026-12-15 "CPP-VALUELABEL")

// brMutants is how many seeded mutants of each value's file the hostile test reads (ADR-0028 §9.6).
const brMutants = 60

// BIN-24, BIN-26, BINARY.md §6, CODEGEN.md §5.9 (ADR-0028 §6.3, §6.6; adjudication R35): every file of the directed hostile set of each value of the fixture (one per row-level E8154 variant and operator its file has room for, ties included), and seeded mutants of each, read by the generated C++ readers built with -fsanitize=address,undefined,alignment in every compiler, give binwire.Verdict's verdict in its strict mode with the reader's held set, byte for byte: the same first failure with the same text, or acceptance.
func TestBinReadHostile(t *testing.T) {
	t.Parallel()
	b := brBuild(t, osSrc, brData, func(_ string, s []byte) []byte { return s })
	var files []brFile
	var want []bindiff.Result
	var names []string
	for _, name := range brValues {
		p, v := b.value(t, "o", name)
		good := b.bins[name]
		cases, err := bindiff.Hostile(good, p, v, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			if c.Mode != binwire.Strict {
				continue
			}
			files, names = append(files, brFile{name, c.File}), append(names, name+": "+c.Name)
			want = append(want, brWant(t, p, v, c.File, brHeld(b.pkgs, p, c.Held)))
		}
		for i, m := range bindiff.Mutants(good, brMutants) {
			files, names = append(files, brFile{name, m.File}), append(names, fmt.Sprintf("%s: mutant %d %v", name, i, m.Ops))
			want = append(want, brWant(t, p, v, m.File, brHeld(b.pkgs, p, nil)))
		}
	}
	if !slices.ContainsFunc(want, func(r bindiff.Result) bool { return !r.OK }) {
		t.Fatal("no hostile file refused: the set reaches no check")
	}
	brCompare(t, brRun(t, b, brDriver, brSanitize, files), want, names)
}

// brHeld is the C++ reader's held set, bindiff.HeldOf of p's cpp emit (its owners' baked tables and its load.defines tables, CODEGEN.md §5.8), with extra, a hostile case's own held tables, added (BINARY.md §6.3).
func brHeld(pkgs []*ir.Package, p *ir.Package, extra binwire.Held) binwire.Held {
	held := bindiff.HeldOf(pkgs, p, cppEmit(p))
	if len(extra) == 0 {
		return held
	}
	out := binwire.Held{}
	maps.Copy(out, held)
	maps.Copy(out, extra)
	return out
}
