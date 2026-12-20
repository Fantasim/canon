package cppgen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// domainIDs are e.b's item ids in entry order, which is not their key order (BINARY.md §4.12 writes a ref domain in key order).
var domainIDs = []string{"low", "high"}

// foreignDomain is emptyOwner with e.b's table holding low (rank 1) then high (rank 2): Band's lookup bonus over e.b's ids has the cells base + rank, 4 then 5, in entry order; e.a, in data mode, reads a Band (CODEGEN.md §5.10, §2.8).
func foreignDomain() (owner, reader *ir.Package) {
	owner, reader = emptyOwner()
	items := owner.Values[0]
	tbl := &value.Table{}
	var dom []value.Value
	for i, id := range domainIDs {
		rank := pkgRecordType("e.b", "Item", "rank")
		tbl.Entries = append(tbl.Entries, &value.Record{T: rank, Fields: []value.Value{num(int64(i + 1))}, Ident: &value.Identity{Key: value.Key{S: id}}})
		dom = append(dom, &value.Ref{T: &types.RefType{}, Key: value.Key{S: id}})
	}
	items.V, items.IDs = tbl, domainIDs
	band := owner.Types[1].(*ir.Record)
	bonus := band.Methods[0]
	bonus.Domains = [][]value.Value{dom}
	bonus.Instances[0].Table = &ir.LookupTable{Domains: [][]value.Value{dom}, Cells: []value.Value{num(4), num(5)}}
	return owner, reader
}

// domainDriver prints, for `good <path>`, the Band's bonus for each id in entry order, and for each other `<name> <path>` pair the verdict of e.a's Zone::Open on its bytes, as bindiff.Parse reads a driver's output.
const domainDriver = `#include "e/a/out/a.gen.h"
#include <cstdio>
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
}  // namespace

int main(int argc, char** argv) {
    for (int i = 1; i + 1 < argc; i += 2) {
        const std::vector<unsigned char> b = Bytes(argv[i + 1]);
        std::string e;
        const auto zone = e::a::Zone::Open(b.data(), b.size(), e);
        if (std::string(argv[i]) == "good") {
            if (zone == nullptr) {
                std::printf("good: %s\n", e.c_str());
                continue;
            }
            const e::b::Band& band = zone->GetBand();
            std::printf("good: low=%lld high=%lld\n", static_cast<long long>(band.Bonus(e::b::ItemId::low)),
                        static_cast<long long>(band.Bonus(e::b::ItemId::high)));
            continue;
        }
        std::printf("== %s\n", argv[i + 1]);
        if (zone != nullptr) {
            std::printf("OK\n");
        } else {
            std::printf("ERR %s\n", e.c_str());
        }
    }
    return 0;
}
`

// CODEGEN.md §5.10, §2.8, §5.9, BINARY.md §4.12, §6.3: a data reader of another package's record whose lookup takes a ref into the owner's baked table reads the file's domain, its keys in key order (high, low), and the cells in that order, yet Bonus(id) gives each id its own cell (low 4, high 5, the ids in entry order); every directed hostile file of the zone, a domain out of order (domainOrder) and one not the build's (domain) among them, is refused with binwire.Verdict's text, byte for byte.
func TestBinReadForeignDomain(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	dir := t.TempDir()
	var sources []string
	owner, reader := foreignDomain()
	for _, p := range []*ir.Package{owner, reader} {
		e := cppEmit(p)
		out := filepath.Join(dir, filepath.FromSlash(e.Dir))
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFiles(t, out, generate(t, p))
		segs := strings.Split(p.Name, ".")
		sources = append(sources, e.Dir+"/"+segs[len(segs)-1]+".gen.cpp")
	}
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(domainDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	v := reader.Values[0]
	domainRun(t, build{dir: dir, sources: append(sources, "main.cpp")}, reader, v, bvEncode(t, reader, v))
}

// codedDomainSrc is e.b, baked, whose stable table items has codes in neither its entry order (low, high, mid) nor its key order (high, low, mid): high 3, mid 5, low 7; and e.a, in data mode, whose zone holds a Band, whose lookup bonus takes a ref into items (CODEGEN.md §5.3, §5.10; DECISIONS 619).
var codedDomainSrc = map[string]string{
	"b/b.canon": `/// Items and bands, baked.
package b

/// An item.
record Item {
  /// Its code.
  code: UInt8 @stable
  /// Its rank.
  rank: Int
}

/// The items.
let items: stable table Item = {
  low { code: 7, rank: 1 }
  high { code: 3, rank: 2 }
  mid { code: 5, rank: 3 }
}

/// A band.
record Band {
  /// Its base.
  base: Int
  /// Its bonus for an item.
  export fn bonus(self, t: ref items) -> Int { return self.base + t.rank }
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

// CODEGEN.md §5.3, §5.10, BINARY.md §4.9, §4.12, §6.3 (canon build reaches it): a data reader of another package's record whose lookup takes a ref into the owner's coded table reads the domain as codes, in increasing code order (high, mid, low), each within its code type and held by a member, and stores each cell where Bonus(id) finds it (low 4, high 5); every directed hostile file of the zone is refused with binwire.Verdict's text, byte for byte, domain and domainOrder among them.
func TestBinReadCodedDomain(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := brSources(t, codedDomainSrc)
	p, v := b.value(t, "a", "zone")
	run, sources := stLayout(t, b.cpp, domainDriver)
	domainRun(t, build{dir: run, sources: sources}, p, v, b.bins["zone"])
}

// domainRun builds b's sources in b's dir with every compiler and runs domainDriver on good, the zone of package p's value v, then on every strict directed hostile file of it: the good file's bonuses are 4 and 5, each hostile file's verdict binwire.Verdict's, and the set holds a domain and a domainOrder file.
func domainRun(t *testing.T, b build, p *ir.Package, v *ir.Value, good []byte) {
	t.Helper()
	dir := b.dir
	goodPath := filepath.Join(dir, "good"+binExt)
	writeBytes(t, goodPath, good)
	cases, err := bindiff.Hostile(good, p, v, nil)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"good", goodPath}
	var want strings.Builder
	want.WriteString("good: low=4 high=5\n")
	var variants []string
	for i, c := range cases {
		if c.Mode != binwire.Strict {
			continue
		}
		path := filepath.Join(dir, "in", fmt.Sprintf("%04d%s", i, binExt))
		writeBytes(t, path, c.File)
		args = append(args, "hostile", path)
		r := brWant(t, p, v, c.File, c.Held)
		want.WriteString("== " + path + "\n")
		if r.OK {
			want.WriteString("OK\n")
		} else {
			want.WriteString("ERR " + r.Err + "\n")
		}
		variants = append(variants, c.Name)
	}
	for _, name := range []string{"domain", "domainOrder"} { // E8154's variants (ERRORS.md)
		if !slices.ContainsFunc(variants, func(v string) bool { return strings.HasPrefix(v, name+".") }) {
			t.Errorf("no hostile file of variant %s among %v", name, variants)
		}
	}
	for _, out := range buildAndRun(t, dir, b.sources, args...) {
		if out != want.String() {
			t.Errorf("got:\n%s\nwant:\n%s", out, want.String())
		}
	}
}
