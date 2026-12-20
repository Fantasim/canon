package cppgen_test

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// guardSrc is package g in data mode: nodes, a keyed list whose rows ref it, so its Load holds its own head; links, whose rows ref nodes, which its own Load does not hold (CODEGEN.md §5.9).
var guardSrc = map[string]string{"g/g.canon": `/// Heads held around a Load.
package g

/// A node, naming the next.
record Node {
  /// Its name.
  name: String
  /// The next node.
  next: ref nodes?
}

/// The nodes.
let nodes: [Node] keyed by name = [{ name: "a" }, { name: "b", next: "a" }]

/// A link to a node.
record Link {
  /// Its id.
  id: String
  /// The node.
  to: ref nodes
}

/// The links.
let links: [Link] keyed by id = [{ id: "l1", to: "a" }]

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/gd/g", namespace: "gd::g", mode: data }
`}

// guardRef is link l1 in the links file: its id, then its ref to node a (BINARY.md §4.4, §4.9); guardThrows the fewest throws the driver must see, one before nodes' head is held and one after.
var guardRef = []byte("\x02l1\x01a")

const guardThrows = 2

// guardDriver opens nodes from bytes with operator new throwing std::bad_alloc at its k-th allocation, for k = 1, 2, … until an Open returns, and after each throw opens links on the same thread, printing `after <k>: OK` or `after <k>: ERR <text>`, then `threw <count>`. ASan's stack-use-after-return detection is on, so a head left pointing into a frame the exception unwound is reported.
const guardDriver = `#include "gd/g/g.gen.h"
#include <cstdio>
#include <cstdlib>
#include <new>
#include <string>
#include <vector>

namespace {
std::size_t g_count = 0, g_fail = 0;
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
}  // namespace

extern "C" const char* __asan_default_options() { return "detect_stack_use_after_return=1"; }

void* operator new(std::size_t n) {
    if (g_fail != 0 && ++g_count == g_fail) throw std::bad_alloc();
    if (void* p = std::malloc(n == 0 ? 1 : n)) return p;
    throw std::bad_alloc();
}
void operator delete(void* p) noexcept { std::free(p); }
void operator delete(void* p, std::size_t) noexcept { std::free(p); }

int main(int argc, char** argv) {
    if (argc != 3) return 100;
    const std::vector<unsigned char> nodes = Bytes(argv[1]), links = Bytes(argv[2]);
    int threw = 0;
    for (std::size_t k = 1;; ++k) {
        std::string e;
        bool thrown = false;
        g_count = 0, g_fail = k;
        try {
            (void)gd::g::Nodes::Open(nodes.data(), nodes.size(), e);
        } catch (const std::bad_alloc&) {
            thrown = true;
        }
        g_fail = 0;
        if (!thrown) break;
        ++threw;
        e.clear();
        const auto l = gd::g::Links::Open(links.data(), links.size(), e);
        std::printf("after %zu: %s%s\n", k, l != nullptr ? "OK" : "ERR ", e.c_str());
    }
    std::printf("threw %d\n", threw);
    return 0;
}
`

// CODEGEN.md §5.9: the heads a Load holds are cleared by a guard on every exit, an exception included: nodes' Open, made to throw std::bad_alloc at each of its allocations in turn (some after its head is held, while its rows are read), leaves no head behind, so links' Open on the same thread, whose link names q, no node, gives binwire.Verdict's verdict (it accepts: links' Load holds no head of nodes) each time, under -fsanitize=address,undefined,alignment with stack-use-after-return detection, in every compiler.
func TestBinReadHeadsGuard(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := brSources(t, guardSrc)
	p, v := b.value(t, "g", "links")
	links := bytes.Clone(b.bins["links"])
	at := bytes.Index(links, guardRef)
	if at < 0 {
		t.Fatal("no link l1 to a")
	}
	links[at+len(guardRef)-1] = 'q'
	links = bindiff.Reseal(links)
	if want := brWant(t, p, v, links, nil); !want.OK {
		t.Fatalf("binwire refuses the links file: %s", want.Err)
	}
	run, sources := stLayout(t, b.cpp, guardDriver)
	nodesPath, linksPath := filepath.Join(run, "nodes"+binExt), filepath.Join(run, "links"+binExt)
	writeBytes(t, nodesPath, b.bins["nodes"])
	writeBytes(t, linksPath, links)
	for _, out := range buildAndRunModes(t, run, sources, [][]string{brSanitize}, nodesPath, linksPath) {
		lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		var threw int
		if _, err := fmt.Sscanf(lines[len(lines)-1], "threw %d", &threw); err != nil || threw != len(lines)-1 || threw < guardThrows {
			t.Fatalf("output:\n%s\nwant a throw at two allocations at least, each followed by its line", out)
		}
		for i, l := range lines[:threw] {
			if l != fmt.Sprintf("after %d: OK", i+1) {
				t.Errorf("after a throw: %q, want links accepted, as binwire.Verdict accepts it", l)
			}
		}
	}
}
