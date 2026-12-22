package cppgen_test

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/testkit/cxx/config"
)

// What the ThreadSanitizer probe builds and says (DECISIONS 718).
const (
	tsanFlag      = "-fsanitize=thread"
	tsanProbeSrc  = "int main() { return 0; }\n"
	tsanProbeExe  = "tsanprobe"
	tsanLostFmt   = "%s cannot link %s: the ThreadSanitizer row is dropped (DECISIONS 718)\n%s"
	tsanProbeLang = "c++"
)

// tsanLinks reports whether cc links a trivial program under ThreadSanitizer (Windows clang has no TSan runtime): a row that cannot ends t, a skip, a failure under CANON_REQUIRE_CXX, quoting the compiler's output.
func tsanLinks(t *testing.T, cc string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), cc, tsanFlag, "-x", tsanProbeLang, "-", "-o", filepath.Join(t.TempDir(), exe(tsanProbeExe)))
	cmd.Stdin = strings.NewReader(tsanProbeSrc)
	out, err := cxx.Compile(cmd) // a slot, and cxx.Timeout once it is held
	if err == nil {
		return
	}
	msg := fmt.Sprintf(tsanLostFmt, filepath.Base(cc), tsanFlag, out)
	if config.RequireCxx() {
		t.Fatal(msg)
	}
	t.Skip(msg)
}

// brKeptDriver opens the fixture's items table from a buffer, sums every row through its getters, overwrites the buffer with 0xFF, and sums again, then sums it from eight threads at once: a container keeping no byte of its input, immutable once Open returns, gives one sum (ADR-0028 §6.2; CODEGEN.md §5.9). Find returns the row At gives, across calls (401).
const brKeptDriver = `#include "o/o.gen.h"
#include <cstdio>
#include <string>
#include <thread>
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
std::string Sum(const os::o::Items& items) {
    std::string s;
    for (std::size_t i = 0; i < items.Len(); ++i) {
        const os::o::Item& it = items.At(i);
        if (items.Find(it.GetId()) != &it) s += "find!";
        s += it.GetId() + ":" + it.GetName() + ":" + (it.GetPrice() ? std::to_string(*it.GetPrice()) : "-") + ":";
        s += (it.GetX() ? std::to_string(*it.GetX()) : "-") + ":" + (it.GetHot() ? "1" : "0") + ":";
        s += (it.GetNote() ? *it.GetNote() : std::string("-")) + ":" + std::to_string(it.GetTags() ? it.GetTags()->size() : 99) + ";";
    }
    return s;
}
}  // namespace

int main(int argc, char** argv) {
    if (argc < 2) return 1;
    std::vector<unsigned char> b = Bytes(argv[1]);
    std::string e;
    const auto items = os::o::Items::Open(b.data(), b.size(), e);
    if (!items) {
        std::printf("ERR %s\n", e.c_str());
        return 0;
    }
    const std::string before = Sum(*items);
    for (unsigned char& x : b) x = 0xFF;
    const std::string after = Sum(*items);
    std::vector<std::string> sums(8);
    std::vector<std::thread> ts;
    for (std::size_t t = 0; t < sums.size(); ++t) ts.emplace_back([&, t] { sums[t] = Sum(*items); });
    for (std::thread& t : ts) t.join();
    bool same = before == after;
    for (const std::string& s : sums) same = same && s == before;
    std::printf("%s %zu %s\n", same ? "same" : "differs", items->Len(), before.c_str());
    return 0;
}
`

// brKeptWant is what the driver prints of the fixture's items: every row, its getters' values (testdata/optstore/src/o/o.canon).
const brKeptWant = "same 8 a:a:1:5:1:n:2;b:b:-:-:0:-:99;c:c:-:3:0:n:99;d:d:-:5:1:n:99;e:e:-:5:0:n:99;g:g:-:5:0:n:0;h:h:8:5:1:n:99;i:i:-:5:0:n:99;\n"

// ADR-0028 §6.2 (D-CPPBINREAD), CODEGEN.md §5.9: Open over a buffer that is then overwritten with 0xFF keeps every row and every getter's value, as read; Find returns the row At gives.
func TestBinReadNoBytesKept(t *testing.T) {
	t.Parallel()
	b := brBuild(t, osSrc, brData, func(_ string, s []byte) []byte { return s })
	dir, sources := stLayout(t, b.cpp, brKeptDriver)
	path := filepath.Join(dir, "items"+binExt)
	writeBytes(t, path, b.bins["items"])
	osRunAll(t, build{dir: dir, sources: sources}, []string{path}, brKeptWant)
}

// D-CPPBINREAD (ADR-0028 §6.2): eight threads read one container under -fsanitize=thread with no race reported, each reading what Open read; skipped where clang++ cannot build with TSan.
func TestBinReadConcurrent(t *testing.T) {
	t.Parallel()
	b := brBuild(t, osSrc, brData, func(_ string, s []byte) []byte { return s })
	dir, sources := stLayout(t, b.cpp, brKeptDriver)
	path := filepath.Join(dir, "items"+binExt)
	writeBytes(t, path, b.bins["items"])
	compilers, include := cxx.Toolchain(t)
	i := slices.IndexFunc(compilers, cxx.IsClang)
	if i < 0 {
		t.Skip("no Clang row for -fsanitize=thread")
	}
	clang := compilers[i]
	tsanLinks(t, clang)
	got, err := buildOne(build{cc: clang, include: include, bin: filepath.Join(dir, exe("tsan")), dir: dir, mode: []string{tsanFlag, "-g"}, sources: sources}, []string{path})
	if err != nil {
		t.Fatal(err)
	}
	if got != brKeptWant {
		t.Errorf("%q, want %q", got, brKeptWant)
	}
}
