package cppgen_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// The sources of codedSrc: lib, baked, whose tiers are coded; cc's head, whose kinds are; a list of cc, its name %[1]s, its record %[2]s, keyed by %[3]s, and its entries %[4]s; cc's emits in mode %[1]s.
const (
	codedLib = `/// Tiers, baked.
package lib

/// A tier.
record Tier {
  /// Its code.
  code: Int16 @stable
}

/// The tiers.
let tiers: stable table Tier = {
  x { code: 300 }
  y { code: -2 }
  z { code: 7 }
}

emit cpp { out: "@out/cpp/lib", namespace: "ch::lib", mode: baked }
`
	codedHead = `/// Lists keyed by coded refs, each refing itself.
package cc

import lib

/// A kind.
record Kind {
  /// Its code.
  code: UInt8 @stable
}

/// The kinds.
let kinds: stable table Kind = {
  x { code: 9 }
  y { code: 4 }
  z { code: 200 }
}
`
	codedList = `
/// A row and its peers.
record %[2]s {
  /// Its key.
  key: ref %[3]s
  /// A peer.
  peer: ref %[1]s
  /// A peer, maybe.
  opt: (ref %[1]s)?
  /// Peers.
  many: [ref %[1]s]
  /// Counts by peer.
  by: {ref %[1]s: Int}
  /// Peers by name.
  to: {String: ref %[1]s}
}
/// Rows, one key left out.
let %[1]s: [%[2]s] keyed by key = [%[4]s]
`
	codedTail = `
emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/cc", namespace: "ch::cc", mode: %[1]s }
`
	codedRowX = `{ key: x, peer: y, opt: x, many: [y, x], by: { x: 1, y: 2 }, to: { "a": y } }`
	codedRowY = `{ key: y, peer: x, many: [], by: {}, to: {} }`
)

// codedLists are the lists of cc: a coded leaf one step down a ref into the list (ownOne, forOne) and two (ownTwo, forTwo), of cc's table and of lib's; the key each is keyed by.
var codedLists = []struct{ name, record, key string }{
	{"ownOne", "OwnRow", "kinds"}, {"ownTwo", "OwnUpRow", "ownOne"}, {"forOne", "ForRow", "lib.tiers"}, {"forTwo", "ForUpRow", "forOne"},
}

// codedSrc is the fixture with cc in mode.
func codedSrc(mode string) map[string]string {
	var b strings.Builder
	b.WriteString(codedHead)
	for _, l := range codedLists {
		fmt.Fprintf(&b, codedList, l.name, l.record, l.key, "\n  "+codedRowX+",\n  "+codedRowY+",\n")
	}
	fmt.Fprintf(&b, codedTail, mode)
	src := b.String()
	if mode != brData { // only a data emit reads a .cbin
		src = strings.Replace(src, "emit bin { out: \"@out/data/\" }\n", "", 1)
	}
	return map[string]string{"lib/lib.canon": codedLib, "cc/cc.canon": src}
}

// codedEdits replace one position of codedPeers, a row in the notation (bvNode), by a key no row has: each position a ref into the list stands at.
const codedPeers = `[{"key": "x", "peer": "y", "opt": "x", "many": ["y", "x"], "by": {"x": 1, "y": 2}, "to": {"a": "y"}}, {"key": "y", "peer": "x", "many": [], "by": {}, "to": {}}]`

var codedEdits = []struct{ site, from, to string }{
	{"peer", `"peer": "y"`, `"peer": "z"`}, {"opt", `"opt": "x"`, `"opt": "z"`}, {"many[]", `["y", "x"]`, `["y", "z"]`},
	{"by{key}", `{"x": 1, "y": 2}`, `{"x": 1, "z": 2}`}, {"to{value}", `{"a": "y"}`, `{"a": "z"}`},
}

// BINARY.md §4.9, §6.3 ("coded or not"), CODEGEN.md §5.3, §5.8 (CPP-BINREAD round 5, item 6): a ref into the file's own list, whose chain ends at a coded table one step or two down, of the package or of another, plain, optional, a list element, a map key and a map value, is read as a code: outside its type `intRange`, no member's `unknownValue`, then no key of the column `noEntry` naming the entry's key; every directed hostile file gives binwire.Verdict's verdict, byte for byte.
func TestBinReadCodedChains(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := brSources(t, codedSrc(brData))
	var files []brFile
	var want []bindiff.Result
	var names []string
	var classes []brClass
	for _, l := range codedLists {
		p, v := b.value(t, "cc", l.name)
		add := func(name string, file []byte) bindiff.Result {
			r := brWant(t, p, v, file, brHeld(b.pkgs, p, nil))
			files, names, want = append(files, brFile{l.name, file}), append(names, l.name+": "+name), append(want, r)
			return r
		}
		if r := add("good", b.bins[l.name]); !r.OK {
			t.Errorf("%s: binwire refuses the build's file: %s", l.name, r.Err)
		}
		for _, e := range codedEdits {
			text := ": " + l.record + "." + e.site + ": no entry z; "
			if r := add(e.site, bvFile(t, p, v, strings.Replace(codedPeers, e.from, e.to, 1))); !strings.Contains(r.Err, text) {
				t.Errorf("%s: binwire gives %q, want %q", l.name, r.Err, text)
			}
		}
		cases, err := bindiff.Hostile(b.bins[l.name], p, v, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			if c.Mode == binwire.Strict {
				add(c.Name, c.File)
			}
		}
		for _, variant := range []string{"intRange", "unknownValue", "noEntry"} {
			if !slices.ContainsFunc(cases, func(c bindiff.Case) bool { return c.Want == variant }) {
				t.Errorf("the hostile set of %s holds no %s file", l.name, variant)
			}
		}
		classes = append(classes, brClass{l.name, "ch::cc::" + strings.ToUpper(l.name[:1]) + l.name[1:]})
	}
	driver := brShowDriver([]string{"cc/cc.gen.h"}, codedFound, classes)
	brCompare(t, brRun(t, b, driver, brSanitize, files), want, names)
}

// codedFound checks that every ref of an accepted list is the key of a row of it.
const codedFound = `template <class V>
bool Found(const V& v) {
    for (const auto& row : v.All()) {
        if (v.Find(row.GetKeyKey()) != &row || v.Find(row.GetPeerKey()) == nullptr) return false;
        if (row.GetOptKey() && v.Find(*row.GetOptKey()) == nullptr) return false;
        for (const auto k : row.GetManyKeys()) if (v.Find(k) == nullptr) return false;
        for (const auto& e : row.GetBy()) if (v.Find(e.first) == nullptr) return false;
        for (const auto& e : row.GetTo()) if (v.Find(e.second) == nullptr) return false;
    }
    return true;
}
`

// binwireFix is binwire's fixture of refusals, from whose coded rows on codedFixFrom, before codedFixTo, the test takes badges, awards and peers.
const (
	binwireFix   = "../../binwire/testdata/fixtures/fix/fix.canon"
	codedFixFrom = "/// A coded row."
	codedFixTo   = "/// An enum whose members' wire"
)

// BINARY.md §6.3, CODEGEN.md §5.8 (item 6): binwire's own fixture fix.peers, a list keyed by a coded ref whose rows ref it, and fix.awards are read by generated C++; every directed hostile file, peers.noEntry.set among them, gives binwire.Verdict's verdict.
func TestBinReadFixPeers(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	text, err := os.ReadFile(binwireFix)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(text), codedFixFrom)
	rest, _, end := strings.Cut(rest, codedFixTo)
	if !ok || !end {
		t.Fatalf("%s holds no coded section", binwireFix)
	}
	src := "/// Coded rows.\npackage fix\n\n" + codedFixFrom + rest + "emit json { out: \"@out/data/\" }\nemit bin { out: \"@out/data/\" }\nemit cpp { out: \"@out/cpp/fix\", namespace: \"fx::fix\", mode: data }\n"
	b := brSources(t, map[string]string{"fix/fix.canon": src})
	var files []brFile
	var want []bindiff.Result
	var names []string
	for _, name := range []string{"peers", "awards"} {
		p, v := b.value(t, "fix", name)
		cases, err := bindiff.Hostile(b.bins[name], p, v, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range append(cases, bindiff.Case{Name: "good", File: b.bins[name]}) {
			if c.Mode == binwire.Strict {
				files, names = append(files, brFile{name, c.File}), append(names, name+"."+c.Name)
				want = append(want, brWant(t, p, v, c.File, nil))
			}
		}
	}
	if i := slices.Index(names, "peers.noEntry.set"); i < 0 || !strings.Contains(want[i].Err, ": Peer.peer: no entry veteran; ") {
		t.Errorf("no file peers.noEntry.set naming the id's wire, never its code, among %v", names)
	}
	driver := brShowDriver([]string{"fix/fix.gen.h"}, "template <class V>\nbool Found(const V&) { return true; }\n", []brClass{{"peers", "fx::fix::Peers"}, {"awards", "fx::fix::Awards"}})
	brCompare(t, brRun(t, b, driver, brSanitize, files), want, names)
}

// codedModesMain prints what a baked cc's lists, or a types cc's decoder, hold of the fixture's first row.
const (
	codedBakedMain = `#include "cc/cc.gen.h"
#include <cstdio>
template <class V>
void Show(const V& v) {
    const auto& row = v.At(0);
    std::printf("%d %d %d %d\n", static_cast<int>(row.GetKeyKey()), static_cast<int>(row.GetPeerKey()), static_cast<int>(row.GetBy().Len()),
                static_cast<int>(v.Find(row.GetPeerKey())->GetKeyKey()));
}
int main() {
    Show(ch::cc::GetOwnOne());
    Show(ch::cc::GetOwnTwo());
    Show(ch::cc::GetForOne());
    Show(ch::cc::GetForTwo());
    return 0;
}
`
	codedTypesMain = `#include "cc/cc.gen.h"
#include <cstdio>
#include <string>
template <class R>
void Show(const char* text) {
    std::string e;
    const auto row = R::Parse(text, e);
    if (!row) {
        std::printf("%s\n", e.c_str());
        return;
    }
    std::printf("%d %d %d\n", static_cast<int>(row->GetKeyKey()), static_cast<int>(row->GetPeerKey()), static_cast<int>(row->GetBy().Len()));
}
int main() {
    const char* good = "{\"key\": \"x\", \"peer\": \"y\", \"opt\": \"x\", \"many\": [\"y\"], \"by\": {\"x\": 1}, \"to\": {\"a\": \"y\"}}";
    const char* bad = "{\"key\": \"x\", \"peer\": \"q\", \"many\": [], \"by\": {}, \"to\": {}}";
    Show<ch::cc::OwnRow>(good);
    Show<ch::cc::OwnUpRow>(good);
    Show<ch::cc::ForRow>(good);
    Show<ch::cc::ForUpRow>(good);
    Show<ch::cc::OwnUpRow>(bad);
    Show<ch::cc::ForUpRow>(bad);
    return 0;
}
`
)

// CODEGEN.md §5.3, §5.8, §5.13 (item 6): the same shapes in baked and types mode compile and hold their codes: a baked list finds its peers, a types decoder refuses a key no member has.
func TestCodedChainsOtherModes(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	for _, c := range []struct{ mode, main, want string }{
		{"baked", codedBakedMain, "9 4 2 4\n9 4 2 4\n300 -2 2 -2\n300 -2 2 -2\n"},
		{"types", codedTypesMain, "9 4 1\n9 4 1\n300 -2 1\n300 -2 1\nOwnUpRow: $.peer: unknown value q\nForUpRow: $.peer: unknown value q\n"},
	} {
		t.Run(c.mode, func(t *testing.T) {
			b := brSources(t, codedSrc(c.mode))
			dir, sources := stLayout(t, b.cpp, c.main)
			for _, out := range buildAndRun(t, dir, sources) {
				if out != c.want {
					t.Errorf("got:\n%s\nwant:\n%s", out, c.want)
				}
			}
		})
	}
}
