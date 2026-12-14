package cppgen_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
)

// keySlot is a Slot in the notation (bvNode), an item at every position.
const keySlot = `{"item": "sword", "maybe": "shield", "many": ["sword"], "rows": [["sword"], []], "byName": {"a": "shield"}, "counts": {"sword": 2}, "optional": [null, "shield"], "fallback": "shield", ` +
	`"u": "sword", "ou": "x", "ul": ["x", "shield"], "entries": [{"key": "sword"}, {"key": "shield"}], "vs": [{"k": "plain", "v": {"$arm": "plain", "v": 1}}, {"k": "pick", "v": {"$arm": "pick", "v": "shield"}}], "$best": "sword"}`

// keySlotFiles change keySlot at one position, from → to, each a file the reader refuses with the variant named: a key no item has, then a key repeated (the positions of CODEGEN.md §5.8, as the types decoders' TestCppOwnIDKeysRun).
var keySlotFiles = []struct{ what, from, to, variant string }{
	{"item", `"item": "sword"`, `"item": "zz"`, "unknown value zz"},
	{"maybe", `"maybe": "shield"`, `"maybe": "zz"`, "unknown value zz"},
	{"many", `"many": ["sword"]`, `"many": ["zz"]`, "unknown value zz"},
	{"rows", `"rows": [["sword"], []]`, `"rows": [[], ["zz"]]`, "unknown value zz"},
	{"byName", `"byName": {"a": "shield"}`, `"byName": {"a": "zz"}`, "unknown value zz"},
	{"counts", `"counts": {"sword": 2}`, `"counts": {"zz": 2}`, "unknown value zz"},
	{"optional", `"optional": [null, "shield"]`, `"optional": [null, "zz"]`, "unknown value zz"},
	{"fallback", `"fallback": "shield"`, `"fallback": "zz"`, "unknown value zz"},
	{"u", `"u": "sword"`, `"u": "zz"`, "unknown value zz"},
	{"ou", `"ou": "x"`, `"ou": "zz"`, "unknown value zz"},
	{"ul", `"ul": ["x", "shield"]`, `"ul": ["x", "zz"]`, "unknown value zz"},
	{"entries", `{"key": "shield"}`, `{"key": "zz"}`, "unknown value zz"},
	{"vs", `"v": "shield"}`, `"v": "zz"}`, "unknown value zz"},
	{"best", `"$best": "sword"`, `"$best": "zz"`, "unknown value zz"},
	{"entries repeated", `{"key": "shield"}`, `{"key": "sword"}`, "repeats"},
	{"counts repeated", `"counts": {"sword": 2}`, `"counts": {"sword": 2, "shield": 1, "sword": 3}`, "repeats"},
}

// BINARY.md §4.9, §4.8, §6.3, CODEGEN.md §2.8, §5.8 (key type), DECISIONS 312, 387 (CPP-BINREAD round 5): a class holding another package's id enum at every position a ref stands refuses, read by its own package (slot) and by another (wrap), a key no member has (`unknownValue`) and a key repeated (`keyRepeat`), with binwire.Verdict's text, byte for byte.
func TestBinReadIDPositions(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	k := newKeyForms(t)
	k.notation("good", "slot", keySlot)
	k.notation("good", "wrap", `{"slot": `+keySlot+`}`)
	for _, f := range keySlotFiles {
		text := strings.Replace(keySlot, f.from, f.to, 1)
		if text == keySlot {
			t.Fatalf("%s: %s is not in the slot", f.what, f.from)
		}
		k.notation(f.what, "slot", text)
		k.notation(f.what, "wrap", `{"slot": `+text+`}`)
		for _, r := range k.want[len(k.want)-2:] {
			if r.OK || !strings.Contains(r.Err, f.variant) {
				t.Errorf("%s: binwire.Verdict gives %q (ok %v), want a %s", f.what, r.Err, r.OK, f.variant)
			}
		}
	}
	k.hostile("slot", "keyRepeat")
	k.run(brSanitize)
}

// idSnapSrc is package sn, in data mode, whose snapshot reads links, each naming a zone, before zones, keyed by an id of package lib.
var idSnapSrc = map[string]string{
	"lib/lib.canon": `/// Items, baked.
package lib

/// An item.
record Item {
  /// Its rank.
  rank: Int
}

/// The items.
let items: table Item = {
  sword { rank: 1 }
  axe { rank: 2 }
}

emit cpp { out: "@out/cpp/lib", namespace: "is::lib", mode: baked }
`,
	"sn/sn.canon": `/// A snapshot of links into zones.
package sn

import lib

/// A link.
record Link {
  /// Its name.
  name: String
  /// Its zone.
  to: ref zones
}

/// The links.
@reload
let links: [Link] keyed by name = [{ name: "a", to: sword }]

/// A zone of an item.
record Zone {
  /// Its item.
  item: ref lib.items
}

/// The zones.
@reload
let zones: [Zone] keyed by item = [{ item: sword }]

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/sn", namespace: "is::sn", mode: data }
`,
}

// CODEGEN.md §5.9, §5.11, BINARY.md §6.3 (CPP-BINREAD round 5): in a snapshot a ref into a list keyed by another package's id is looked up in that list's head as it is read: a key the head lacks is `noEntry` at the ref, an id no member has included; one the head holds and no member has passes, as binwire lets it, and the list's own row, read later, is refused `unknownValue`. Where such a ref is itself a key, TestBinReadUnsetSnapshot and TestBinReadUnsetKeys.
func TestBinReadIDSnapshot(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := brSources(t, idSnapSrc)
	p, links := b.value(t, "sn", "links")
	_, zones := b.value(t, "sn", "zones")
	to := func(key string) []byte { return bvFile(t, p, links, `[{"name": "a", "to": "`+key+`"}]`) }
	bad := bvFile(t, p, zones, `[{"item": "zz"}]`)
	run, sources := stLayout(t, b.cpp, strings.NewReplacer("r/r.gen.h", "sn/sn.gen.h", "br::r::RSnapshot", "is::sn::SnSnapshot",
		"if (value == \"tags\") Show(br::r::Tags::Open(b.data(), b.size(), e), e);\n        else Show(br::r::Gates::Open(b.data(), b.size(), e), e);", "").Replace(brSnapDriver))
	var args []string
	var want strings.Builder
	for _, c := range []struct {
		dir          string
		links, zones []byte
		want         func(dir string) string
	}{
		{"good", to("sword"), b.bins["zones"], nil},
		{"no row", to("axe"), b.bins["zones"], func(dir string) string {
			return diag.E8154.TextNoEntry(dir+"/links.cbin", refAt(t, to("axe"), "axe"), "Link.to", "axe")
		}},
		{"no row, no member", to("zz"), b.bins["zones"], func(dir string) string {
			return diag.E8154.TextNoEntry(dir+"/links.cbin", refAt(t, to("zz"), "zz"), "Link.to", "zz")
		}},
		{"a row of no member", to("zz"), bad, func(dir string) string {
			held := brHeld(b.pkgs, p, nil)
			return bvVerdict(t, p, zones, bad, binwire.Reader{Label: dir + "/zones.cbin", Held: held})
		}},
	} {
		dir := filepath.Join(run, "snap", c.dir)
		writeBytes(t, filepath.Join(dir, "links"+binExt), c.links)
		writeBytes(t, filepath.Join(dir, "zones"+binExt), c.zones)
		args = append(args, "snapshot", dir)
		verdict := "OK"
		if c.want != nil {
			verdict = "ERR " + c.want(dir)
		}
		want.WriteString("== " + dir + "\n" + verdict + "\n")
	}
	got, err := buildOne(brFirst(t, run, sources), args)
	if err != nil {
		t.Fatal(err)
	}
	if got != want.String() {
		t.Errorf("snapshot verdicts:\n%s\nwant\n%s", got, want.String())
	}
}

// refAt is the offset of the last String key in file: its length's byte.
func refAt(t *testing.T, file []byte, key string) int64 {
	t.Helper()
	at := bytes.LastIndex(file, append([]byte{byte(len(key))}, key...))
	if at < 0 {
		t.Fatalf("no key %s in the file", key)
	}
	return int64(at)
}
