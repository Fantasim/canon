package cppgen_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// keptRowsSrc is a table whose rows hold refs to its own rows: a nested record's ref, read before the row's own refs but
// resolved after them, an optional ref and a list of refs.
const keptRowsSrc = `/// Refs a resolver sets.
package k

/// A hop to a node.
record Hop {
  /// Where it goes.
  to: ref nodes
}

/// A node.
record Node {
  /// A hop, read before the node's own refs.
  inner: Hop
  /// The next node.
  next: ref nodes?
  /// Other nodes.
  many: [ref nodes]
}

/// The nodes.
let nodes: table Node = {
  a { inner: { to: c }, next: b, many: [c, a] }
  b { inner: { to: a }, many: [] }
  c { inner: { to: b }, next: a, many: [b, b, c] }
}

emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/k", namespace: "kr::k", mode: data }
`

// keptRowsProbe is the test-only hook the reader's translation unit is built with: it counts each resolve that took
// its reader's kept row (hit) and each that searched the head again.
const keptRowsProbe = "extern unsigned long canon_test_kept_hits, canon_test_kept_searches;\n" +
	"#define CANON_RUNTIME_BIN_KEPT_PROBE(hit) ((hit) ? ++canon_test_kept_hits : ++canon_test_kept_searches)\n"

// keptRowsDriver opens nodes.cbin and prints, per row, its id and where each of its refs points: the id of the row, and
// whether that row is the one Find gives for its key; then how many resolves took a kept row and how many searched.
const keptRowsDriver = `#include "k/k.gen.h"
#include <cstdio>
#include <string>
#include <vector>

unsigned long canon_test_kept_hits = 0;
unsigned long canon_test_kept_searches = 0;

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
std::string To(const kr::k::Nodes& all, const kr::k::Node* n) {
    if (n == nullptr) return "-";
    return n->GetId() + (all.Find(n->GetId()) == n ? "" : "!");
}
}  // namespace

int main(int argc, char** argv) {
    if (argc != 2) return 100;
    const std::vector<unsigned char> b = Bytes(argv[1]);
    std::string e;
    const auto nodes = kr::k::Nodes::Open(b.data(), b.size(), e);
    if (nodes == nullptr) {
        std::printf("error %s\n", e.c_str());
        return 0;
    }
    for (std::size_t i = 0; i < nodes->Len(); ++i) {
        const kr::k::Node& r = nodes->At(i);
        std::string out = r.GetId() + " inner " + To(*nodes, &r.GetInner().GetTo()) + " next " + To(*nodes, r.GetNext()) + " many";
        for (const kr::k::Node* m : r.GetMany()) out += " " + To(*nodes, m);
        std::printf("%s\n", out.c_str());
    }
    std::printf("kept %lu searched %lu\n", canon_test_kept_hits, canon_test_kept_searches);
    return 0;
}
`

// keptRowsWant is what keptRowsDriver prints of keptRowsSrc's nodes.
const keptRowsWant = "a inner c next b many c a\nb inner a next - many\nc inner b next a many b b c\nkept 10 searched 0\n"

// ADR-0028 §6.8: each ref, set after the last row, points at its key's row, and every resolve takes its reader's kept row with no second search: the nested record's ref read first, the optional ref and each ref of the list.
func TestBinReadKeptRows(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, "project.canon"), []byte(stProject))
	writeBytes(t, filepath.Join(dir, "k", "k.canon"), []byte(keptRowsSrc))
	b := brAnalyze(t, dir)
	const reader = "k/k.gen.cpp"
	if !strings.Contains(string(b.cpp[reader]), "KeptKeyColumnRow") {
		t.Fatalf("%s resolves no ref from a kept row", reader)
	}
	b.cpp[reader] = append([]byte(keptRowsProbe), b.cpp[reader]...)
	run, sources := stLayout(t, b.cpp, keptRowsDriver)
	path := filepath.Join(run, "nodes"+binExt)
	writeBytes(t, path, b.bins["nodes"])
	for _, out := range buildAndRun(t, run, sources, path) {
		if out != keptRowsWant {
			t.Errorf("got:\n%s\nwant:\n%s", out, keptRowsWant)
		}
	}
}
