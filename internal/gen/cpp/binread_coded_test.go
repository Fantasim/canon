package cppgen_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/value"
)

// brCodedDriver is a verdict driver of the coded-ids fixture's data emit (testdata/codedids/src/dt): styles, a coded table, and holders, whose refs are codes.
const brCodedDriver = `#include "dt/dt.gen.h"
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
        if (value == "styles") Show(cd::dt::Styles::Open(b.data(), b.size(), e), e);
        else Show(cd::dt::Holders::Open(b.data(), b.size(), e), e);
    }
    return 0;
}
`

// brCodedVariants are the coded refusals the hostile set of the fixture must reach (ADR-0028 §6.7): a key-column code within its type no member holds, a row count short of the member count, a code field other than its code, a ref's code no member holds.
var brCodedVariants = []string{"keyCode", "noRow", "codeField", "unknownValue"}

// ADR-0028 §6.7, BINARY.md §5.5, §6.1 step 12, §6.2 step 4, §6.3; CODEGEN.md §5.3, §5.9 (D-CODEINDEX): a coded table read from binary gives Get of every member its row and FindByCode its row through the id (testdata/codedids/data.cpp), also from a file whose rows are in another entry order than the generated id's, written by binwire.Encode from the value with its entries reversed (rowOf_ is filled from each row's position); and each coded refusal of the hostile set (keyCode, noRow, codeField, unknownValue, keyRange and the order) gives binwire.Verdict's text, byte for byte.
func TestBinReadCoded(t *testing.T) {
	t.Parallel()
	dir, sources := cdLayout(t, "data.cpp")
	b := brBuild(t, filepath.Join(cdDir, "src"), "baked", func(_ string, s []byte) []byte { return s })
	p, styles := b.value(t, "dt", "styles")
	reversed := *styles
	tbl, ok := styles.V.(*value.Table)
	if !ok {
		t.Fatal("styles holds no table")
	}
	entries := slices.Clone(tbl.Entries)
	slices.Reverse(entries)
	reversed.V = &value.Table{T: tbl.T, Entries: entries, P: tbl.P}
	file, err := binwire.Encode(&binwire.Input{Pkg: p, Value: &reversed})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rev", "styles"+binExt)
	writeBytes(t, path, file)
	osRunAll(t, build{dir: dir, sources: sources}, []string{path, filepath.Join(dir, filepath.FromSlash(cdHolder))}, cdOK)
	brCodedRefusals(t, b, p)
}

// brCodedRefusals reads the hostile sets of styles and holders with the generated readers, and checks the coded variants are among those refused.
func brCodedRefusals(t *testing.T, b *brProject, p *ir.Package) {
	t.Helper()
	var files []brFile
	var want []bindiff.Result
	var names []string
	reached := map[string]bool{}
	for _, name := range []string{"styles", "holders"} {
		_, v := b.value(t, "dt", name)
		cases, err := bindiff.Hostile(b.bins[name], p, v, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			if c.Mode != binwire.Strict {
				continue
			}
			reached[strings.SplitN(c.Name, ".", 2)[0]] = true
			files, names = append(files, brFile{name, c.File}), append(names, name+": "+c.Name)
			want = append(want, brWant(t, p, v, c.File, c.Held))
		}
	}
	for _, variant := range brCodedVariants {
		if !reached[variant] {
			t.Errorf("the hostile set of the coded fixture holds no %s file", variant)
		}
	}
	brCompare(t, brRun(t, b, brCodedDriver, nil, files), want, names)
}
