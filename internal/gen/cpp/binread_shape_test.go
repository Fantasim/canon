package cppgen_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	// shapeGroups is how many times the 90-field record repeats shapeKinds; shapeEntries its table's entries, keyed shapeKey and their position.
	shapeGroups  = 10
	shapeEntries = 3
	shapeKey     = "r"
	// shapeText is the String of field g, row r: a two-byte character and an escape.
	shapeText = "é%d\\t%d"
)

// shapeTones are the enum's live members, a retired one between them (its ordinal is loud's minus one).
var shapeTones = []string{"soft", "loud"}

// shapeKind is one field shape of the 90-field record: its Canon type and its literal at group g, row r.
type shapeKind struct {
	canon string
	lit   func(g, r int) string
}

// shapeKinds are the shapes of a row of items, each of a kind a binary reader reads differently (BINARY.md §4): sized integers, a Float32 and a Float in its bits, a String, a Bool in the bit area, a Duration, an enum, a list, and optionals in the bit area.
var shapeKinds = []shapeKind{
	{"Int8", func(g, r int) string { return fmt.Sprint((g*7+r*13)%100 - 50) }},
	{"UInt32?", func(g, r int) string { return shapeOpt(g, r, fmt.Sprint(g*1000003+r)) }},
	{"Float32", func(g, r int) string { return fmt.Sprintf("%d.%d", g-r, g*r+1) }},
	{"String", func(g, r int) string { return fmt.Sprintf(`"`+shapeText+`"`, g, r) }},
	{"Bool", func(g, r int) string { return fmt.Sprint((g+r)%2 == 0) }},
	{"Duration", func(g, r int) string { return fmt.Sprintf("%dms", g*100+r) }},
	{"Tone", func(g, r int) string { return shapeTones[(g+r)%len(shapeTones)] }},
	{"[Int]", func(g, r int) string { return fmt.Sprintf("[%d, %d]", g, -r) }},
	{"Float?", func(g, r int) string { return shapeOpt(g+1, r, fmt.Sprintf("%d.25", r-g)) }},
}

// shapeOpt is lit on rows where g + r is even, none on the others.
func shapeOpt(g, r int, lit string) string {
	if (g+r)%2 == 0 {
		return lit
	}
	return "none"
}

// shapeSource is package i: the 90-field record Item, its table items of shapeEntries entries, a data emit.
func shapeSource() string {
	var b strings.Builder
	b.WriteString("/// 90 fields of every kind a row of items holds: ADR-0028 §6.\npackage i\n\n/// A tone.\nenum Tone { soft, retired old, loud }\n\n/// An item.\nrecord Item {\n")
	for g := range shapeGroups {
		for k, s := range shapeKinds {
			fmt.Fprintf(&b, "  /// Field %d of group %d.\n  f%dn%d: %s\n", k, g, g, k, s.canon)
		}
	}
	b.WriteString("}\n\n/// The items.\nlet items: table Item = {\n")
	for r := range shapeEntries {
		fmt.Fprintf(&b, "  %s%d {", shapeKey, r)
		sep := " "
		for g := range shapeGroups {
			for k, s := range shapeKinds {
				fmt.Fprintf(&b, "%sf%dn%d: %s", sep, g, k, s.lit(g, r))
				sep = ", "
			}
		}
		b.WriteString(" }\n")
	}
	b.WriteString("}\n\nemit json { out: \"@out/data/\" }\nemit bin { out: \"@out/data/\" }\nemit cpp { out: \"@out/cpp/i\", namespace: \"sh::i\", mode: data }\n")
	return b.String()
}

// shapeDriver opens items.cbin from bytes and prints each row's fields, in declaration order, each as binwire.DumpValue writes it (CONFORMANCE §9.2) and followed by a space; then whether Find(id) is &At(i) for each row (401).
func shapeDriver() string {
	var calls strings.Builder
	for g := range shapeGroups {
		for k := range shapeKinds {
			fmt.Fprintf(&calls, "        out += D(r.GetF%dN%d()) + \" \";\n", g, k)
		}
	}
	return `#include "i/i.gen.h"
#include <chrono>
#include <cstdio>
#include <cstring>
#include <optional>
#include <string>
#include <type_traits>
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
std::string Hex(const unsigned char* p, std::size_t n) {
    static const char digits[] = "0123456789abcdef";
    std::string out;
    for (std::size_t i = 0; i < n; ++i) {
        out += digits[p[i] >> 4];
        out += digits[p[i] & 15];
    }
    return out;
}
template <class F>
std::string Bits(F f) {
    unsigned char b[sizeof f];
    std::memcpy(b, &f, sizeof f);
    unsigned char be[sizeof f];
    for (std::size_t i = 0; i < sizeof f; ++i) be[i] = b[sizeof f - 1 - i];
    return "f" + Hex(be, sizeof f);
}
std::string D(bool v) { return v ? "T" : "F"; }
std::string D(float v) { return Bits(v); }
std::string D(double v) { return Bits(v); }
std::string D(const std::string& v) { return "s" + Hex(reinterpret_cast<const unsigned char*>(v.data()), v.size()); }
std::string D(std::chrono::milliseconds v) { return std::to_string(static_cast<long long>(v.count())) + "ms"; }
template <class T, std::enable_if_t<std::is_integral_v<T> && !std::is_same_v<T, bool>, int> = 0>
std::string D(T v) { return std::to_string(static_cast<long long>(v)); }
template <class T, std::enable_if_t<std::is_enum_v<T>, int> = 0>
std::string D(T v) { return "#" + std::to_string(static_cast<long long>(v)); }
template <class T>
std::string D(const std::optional<T>& v) { return v ? "?" + D(*v) : "~"; }
template <class T>
std::string D(const std::vector<T>& v) {
    std::string out = "[";
    for (const T& e : v) out += D(e) + " ";
    return out + "]";
}
}  // namespace

int main(int argc, char** argv) {
    if (argc != 2) return 100;
    const std::vector<unsigned char> b = Bytes(argv[1]);
    std::string e;
    const auto items = sh::i::Items::Open(b.data(), b.size(), e);
    if (items == nullptr) {
        std::printf("error %s\n", e.c_str());
        return 0;
    }
    for (std::size_t i = 0; i < items->Len(); ++i) {
        const sh::i::Item& r = items->At(i);
        std::string out;
` + calls.String() + `        std::printf("%s\n", out.c_str());
    }
    for (std::size_t i = 0; i < items->Len(); ++i) {
        const std::string id = "` + shapeKey + `" + std::to_string(i);
        std::printf("find %s %s\n", id.c_str(), items->Find(id) == &items->At(i) ? "at" : "elsewhere");
    }
    return 0;
}
`
}

// shapeWant is each row of items, value v of package p, as the driver prints it: every field through binwire.DumpValue, an optional one as an optional value, then the Find lines.
func shapeWant(t *testing.T, p *ir.Package, v *ir.Value) string {
	t.Helper()
	tbl, ok := v.V.(*value.Table)
	rec, isRec := v.Type.Elem.Named.(*ir.Record)
	if !ok || !isRec || len(tbl.Entries) != shapeEntries {
		t.Fatalf("items is no table of %d Items", shapeEntries)
	}
	var b strings.Builder
	for _, row := range tbl.Entries {
		for i, f := range rec.Fields {
			ft := f.Type
			if f.Optional {
				ft = ir.TypeRef{Kind: types.Optional, Elem: &f.Type}
			}
			b.WriteString(binwire.DumpValue(p, &ft, row.Fields[i], nil) + " ")
		}
		b.WriteString("\n")
	}
	for r := range shapeEntries {
		fmt.Fprintf(&b, "find %s%d at\n", shapeKey, r)
	}
	return b.String()
}

// CODEGEN.md §5.9, §7.6, BINARY.md §4, CONFORMANCE §9.2, DECISIONS 401 (ADR-0028 §6, Tests: the prototype made permanent): a 90-field record table of every kind a row of items holds, written by binwire (canon build's emit bin), opened by the generated C++ reader with every compiler: every field of every row through its getter equals binwire.DumpValue of the build's value (a Float32's and a Float's bits, a String's bytes, a Bool and an absent optional from the bit area, an enum's ordinal past a retired member), and Find(id) is the address At(i) gives.
func TestBinReadItemsShape(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	dir := t.TempDir()
	writeBytes(t, filepath.Join(dir, "project.canon"), []byte(stProject))
	writeBytes(t, filepath.Join(dir, "i", "i.canon"), []byte(shapeSource()))
	b := brAnalyze(t, dir)
	p, v := b.value(t, "i", "items")
	want := shapeWant(t, p, v)
	run, sources := stLayout(t, b.cpp, shapeDriver())
	path := filepath.Join(run, "items"+binExt)
	writeBytes(t, path, b.bins["items"])
	for _, out := range buildAndRun(t, run, sources, path) {
		if out != want {
			t.Errorf("got:\n%s\nwant:\n%s", out, want)
		}
	}
}
