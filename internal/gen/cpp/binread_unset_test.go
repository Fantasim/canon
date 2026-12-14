package cppgen_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// unsetLib is package lib, baked, whose ids key the lists below.
const unsetLib = `/// Items, baked.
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

emit cpp { out: "@out/cpp/lib", namespace: "un::lib", mode: baked }
`

// unsetSrc is package uz, in data mode: zones, keyed by an id of lib, whose rows hold refs to it as a map's keys, as the keys of nested keyed lists, one record of two lists keyed by either of its fields and one holding lists of itself, and as a union's base; %s are fields of Wide, a record wide enough for its reader to be cut, keyed by its last field.
const unsetSrc = `/// Zones that ref themselves.
package uz

import lib

/// A peer, keyed by either ref.
record Peer {
  /// To.
  to: ref zones
  /// From.
  from: ref zones
  /// Peers of the peer, after its own keys.
  more: [Peer] keyed by to
}

/// A nest whose key follows the nests it holds.
record Nest {
  /// Inner nests.
  inner: [Nest] keyed by at
  /// Its key.
  at: ref zones
}

/// A wide row.
record Wide {
%s  /// Its key.
  key: ref zones
}

/// A zone of an item.
record Zone {
  /// Its item.
  item: ref lib.items
  /// Counts by zone.
  by: {ref zones: Int}
  /// Peers by to.
  peers: [Peer] keyed by to
  /// Peers by from.
  back: [Peer] keyed by from
  /// Nests.
  nests: [Nest] keyed by at
  /// Wide rows.
  wides: [Wide] keyed by key
  /// A zone, or a word.
  u: ref zones | "x"
}

/// The zones.
let zones: [Zone] keyed by item = [
  { item: sword, by: { axe: 1 }, peers: [], back: [], nests: [], wides: [], u: "x" },
  { item: axe, by: {}, peers: [], back: [], nests: [], wides: [], u: sword },
]

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/uz", namespace: "un::uz", mode: data }
`

// unsetWide is how many String fields Wide holds before its key.
const unsetWide = 1100

// unsetWideFields are Wide's fields as Canon declares them, and as the notation (bvNode) writes them.
func unsetWideFields() (canon, notation string) {
	var c, n strings.Builder
	for i := range unsetWide {
		fmt.Fprintf(&c, "  /// Field %d.\n  f%d: String\n", i, i)
		fmt.Fprintf(&n, `"f%d": "", `, i)
	}
	return c.String(), n.String()
}

// unsetCase is a file of zones: its name, the field of the first zone it sets and its value, and whether a key repeats in it.
type unsetCase struct {
	name, field, value string
	repeat             bool
}

// unsetCases change one field of the first zone, the others empty; rows zz and yy, ids no item has, follow it, so each ref to them stands in the key column: the file's first fault is the zz row's own key, `unknownValue`, unless repeat, where two equal keys, known or not, come first.
var unsetCases = []unsetCase{
	{"map, two unset", "by", `{"zz": 1, "yy": 2}`, false},
	{"map, the first member and one unset", "by", `{"sword": 1, "zz": 2}`, false},
	{"map, one unset twice", "by", `{"zz": 1, "sword": 2, "zz": 3}`, true},
	{"nested list, two unset", "peers", `[{"to": "zz", "from": "sword", "more": []}, {"to": "yy", "from": "sword", "more": []}]`, false},
	{"nested list, the first member and one unset", "peers", `[{"to": "sword", "from": "zz", "more": []}, {"to": "zz", "from": "zz", "more": []}]`, false},
	{"nested list, one unset twice", "peers", `[{"to": "zz", "from": "sword", "more": []}, {"to": "zz", "from": "yy", "more": []}]`, true},
	{"nested list by its second field", "back", `[{"to": "zz", "from": "zz", "more": []}, {"to": "zz", "from": "sword", "more": []}]`, false},
	{"nested list by its second field, twice", "back", `[{"to": "zz", "from": "yy", "more": []}, {"to": "sword", "from": "yy", "more": []}]`, true},
	{"lists inside the elements", "peers", `[{"to": "zz", "from": "zz", "more": [{"to": "yy", "from": "zz", "more": []}]}, {"to": "yy", "from": "zz", "more": [{"to": "yy", "from": "zz", "more": []}, {"to": "zz", "from": "zz", "more": []}]}]`, false},
	{"the key after the elements it holds", "nests", `[{"inner": [{"inner": [], "at": "yy"}], "at": "zz"}, {"inner": [{"inner": [], "at": "zz"}], "at": "yy"}, {"inner": [], "at": "sword"}]`, false},
	{"the key after the elements it holds, twice", "nests", `[{"inner": [], "at": "zz"}, {"inner": [{"inner": [], "at": "yy"}], "at": "zz"}]`, true},
	{"a cut reader's key", "wides", `[{WIDE"key": "zz"}, {WIDE"key": "yy"}, {WIDE"key": "sword"}]`, false},
	{"a cut reader's key, twice", "wides", `[{WIDE"key": "zz"}, {WIDE"key": "zz"}]`, true},
	{"a union", "u", `"zz"`, false},
}

// unsetRow is a zone of item in the notation, with field's value replaced when it is named.
func unsetRow(item, field, value string) string {
	row := `{"item": "` + item + `"`
	for _, f := range []struct{ name, empty string }{{"by", "{}"}, {"peers", "[]"}, {"back", "[]"}, {"nests", "[]"}, {"wides", "[]"}, {"u", `"x"`}} {
		if f.name == field {
			f.empty = value
		}
		row += `, "` + f.name + `": ` + f.empty
	}
	return row + "}"
}

// unsetFile is c's file of zones, value v of package p: the first zone with c's field, then rows zz and yy, notation standing for WIDE in c's value.
func unsetFile(t *testing.T, p *ir.Package, v *ir.Value, c unsetCase, notation string) []byte {
	t.Helper()
	rows := []string{unsetRow("sword", c.field, strings.ReplaceAll(c.value, "WIDE", notation)), unsetRow("zz", "", ""), unsetRow("yy", "", "")}
	return bvFile(t, p, v, "["+strings.Join(rows, ", ")+"]")
}

// unsetText is what binwire.Verdict's text on a case's file holds: the zz row's own key, or, when a key repeats, the repeat.
func unsetText(repeat bool) string {
	if repeat {
		return ": a key repeats "
	}
	return "Zone.item: unknown value zz; "
}

// BINARY.md §6.3, §7, CODEGEN.md §5.8, §5.9: a key of the file's own list no member of the held id has is compared by the wire text read, never as a member: refs to two such rows, or to one and to the id's first member, repeat nothing in a map or in a keyed list inside a value, whichever field keys it, wherever it stands among the element's fields, in a reader cut or whole; the same such key twice is `keyRepeat`. Each file, and every directed hostile file, gives binwire.Verdict's verdict.
func TestBinReadUnsetKeys(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	canon, notation := unsetWideFields()
	b := brSources(t, map[string]string{"lib/lib.canon": unsetLib, "uz/uz.canon": fmt.Sprintf(unsetSrc, canon)})
	if !strings.Contains(string(b.cpp["uz/uz.gen.cpp"]), "ReadWide2(") {
		t.Error("Wide's reader is not cut")
	}
	p, v := b.value(t, "uz", "zones")
	held := brHeld(b.pkgs, p, nil)
	var files []brFile
	var want []bindiff.Result
	var names []string
	add := func(name string, file []byte) bindiff.Result {
		r := brWant(t, p, v, file, held)
		files, names, want = append(files, brFile{"zones", file}), append(names, name), append(want, r)
		return r
	}
	add("good", b.bins["zones"])
	for _, c := range unsetCases {
		if r := add(c.name, unsetFile(t, p, v, c, notation)); !strings.Contains(r.Err, unsetText(c.repeat)) {
			t.Errorf("%s: binwire gives %q, want %q", c.name, r.Err, unsetText(c.repeat))
		}
	}
	cases, err := bindiff.Hostile(b.bins["zones"], p, v, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if c.Mode == binwire.Strict {
			add(c.Name, c.File)
		}
	}
	driver := brShowDriver([]string{"uz/uz.gen.h"}, "template <class V>\nbool Found(const V&) { return true; }\n", []brClass{{"zones", "un::uz::Zones"}})
	brCompare(t, brRun(t, b, driver, brSanitize, files), want, names)
}

// unsetAllocMain is the main of brAllocDriver's text for uz: each `<value> <path>` pair's bytes opened as zones, its line as allocWithin reads it.
const unsetAllocMain = `int main(int argc, char** argv) {
    for (int i = 1; i + 1 < argc; i += 2) {
        const std::vector<unsigned char> b = Bytes(argv[i + 1]);
        std::string e;
        const std::size_t n = Count([&] { un::uz::Zones::Open(b.data(), b.size(), e); });
        std::printf("%s %zu %zu %zu %zu\n", i == 1 ? "warm" : argv[i], b.size(), n, un::uz::detail::kZonesAllocPerByte, e.size());
    }
    return 0;
}
`

// unsetMany is how many ids no item has unsetManyFile refs, each unsetLong bytes longer than a std::string keeps in place.
const unsetMany, unsetLong = 200, 40

// unsetManyFile is zones with unsetMany rows no member has, each a key of the first row's map and of its lists, the keys long or short.
func unsetManyFile(t *testing.T, b *brProject, pad string) []byte {
	t.Helper()
	p, v := b.value(t, "uz", "zones")
	var by, peers, rows []string
	for i := range unsetMany {
		id := fmt.Sprintf("z%d%s", i, pad)
		by, peers = append(by, fmt.Sprintf(`"%s": 1`, id)), append(peers, fmt.Sprintf(`{"to": "%s", "from": "%s", "more": []}`, id, id))
		rows = append(rows, unsetRow(id, "", ""))
	}
	first := strings.Replace(unsetRow("sword", "by", "{"+strings.Join(by, ", ")+"}"), `"peers": []`, `"peers": [`+strings.Join(peers, ", ")+"]", 1)
	return bvFile(t, p, v, "["+first+", "+strings.Join(rows, ", ")+"]")
}

// BINARY.md §7, CODEGEN.md §5.9: the wire texts a reader keeps of keys no member may have are within the bound n × detail::k<V>AllocPerByte, for a file of hundreds of them, short and past a std::string's own buffer, the good file and its hostile set.
func TestBinAllocUnsetKeys(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := brSources(t, map[string]string{"lib/lib.canon": unsetLib, "uz/uz.canon": fmt.Sprintf(unsetSrc, "")})
	p, v := b.value(t, "uz", "zones")
	cases, err := bindiff.Hostile(b.bins["zones"], p, v, nil)
	if err != nil {
		t.Fatal(err)
	}
	files := [][]byte{b.bins["zones"], b.bins["zones"], unsetManyFile(t, b, ""), unsetManyFile(t, b, strings.Repeat("y", unsetLong))}
	for _, c := range cases {
		if c.Mode == binwire.Strict {
			files = append(files, c.File)
		}
	}
	helpers, _, ok := strings.Cut(brAllocDriver, "int main(")
	if !ok {
		t.Fatal("brAllocDriver has no main")
	}
	dir, sources := stLayout(t, b.cpp, strings.Replace(helpers, "o/o.gen.h", "uz/uz.gen.h", 1)+unsetAllocMain)
	var args []string
	for i, f := range files {
		path := filepath.Join(dir, "in", fmt.Sprintf("%04d%s", i, binExt))
		writeBytes(t, path, f)
		args = append(args, "zones", path)
	}
	for _, line := range strings.Split(strings.TrimSpace(brRunOne(t, dir, sources, args)), "\n")[1:] {
		allocWithin(t, line)
	}
}

// unsetSnapSrc is package us, in data mode, whose snapshot reads ups, keyed by a ref into zones, then tops, keyed by a ref into ups, then zones, keyed by an id of lib: a chain of heads, each list read before the one it names but tops.
const unsetSnapSrc = `/// A snapshot of lists keyed by refs into one another.
package us

import lib

/// A row keyed by a zone.
record Up {
  /// Its zone.
  key: ref zones
}

/// The ups.
@reload
let ups: [Up] keyed by key = [{ key: sword }]

/// A row keyed by an up.
record Top {
  /// Its up.
  key: ref ups
}

/// The tops.
@reload
let tops: [Top] keyed by key = [{ key: sword }]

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
emit cpp { out: "@out/cpp/us", namespace: "un::us", mode: data }
`

// CODEGEN.md §5.9, §5.11, BINARY.md §6.2, §6.3: in a snapshot a list keyed by a ref into another whose one key no member has equals its own head, and passes; the list that holds the key itself, read last, is refused (`unknownValue`), one step up the chain and two; a key field that does differ from its head is `keyField`, its member known or not.
func TestBinReadUnsetSnapshot(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := brSources(t, map[string]string{"lib/lib.canon": unsetLib, "us/us.canon": unsetSnapSrc})
	p, ups := b.value(t, "us", "ups")
	_, tops := b.value(t, "us", "tops")
	_, zones := b.value(t, "us", "zones")
	held := brHeld(b.pkgs, p, nil)
	row := func(field string, keys ...string) string {
		for i, k := range keys {
			keys[i] = `{"` + field + `": "` + k + `"}`
		}
		return "[" + strings.Join(keys, ", ") + "]"
	}
	upsZZ, topsZZ, zonesZZ := bvFile(t, p, ups, row("key", "zz")), bvFile(t, p, tops, row("key", "zz")), bvFile(t, p, zones, row("item", "zz"))
	pair, zonesPair := bvFile(t, p, ups, row("key", "zz", "yy")), bvFile(t, p, zones, row("item", "zz", "yy"))
	swapped := slices.Clone(pair) // row 0 holds yy, its head zz
	copy(swapped[strings.LastIndex(string(swapped), "zz"):], "yy")
	bindiff.Reseal(swapped)
	verdict := func(file []byte, name string) func(dir string) (text, variant string) {
		return func(dir string) (string, string) {
			_, v := b.value(t, "us", name)
			label := dir + "/" + name + binExt
			_, err := binwire.Verdict(p, v, file, binwire.Reader{Label: label, Held: held, Mode: binwire.Strict})
			var r *binwire.RefusalError
			if !errors.As(err, &r) {
				t.Fatalf("%s: binwire gives %v, want a refusal", label, err)
			}
			return r.Text(label), r.Variant
		}
	}
	run, sources := stLayout(t, b.cpp, strings.NewReplacer("r/r.gen.h", "us/us.gen.h", "br::r::RSnapshot", "un::us::UsSnapshot",
		"if (value == \"tags\") Show(br::r::Tags::Open(b.data(), b.size(), e), e);\n        else Show(br::r::Gates::Open(b.data(), b.size(), e), e);", "").Replace(brSnapDriver))
	var args []string
	var want strings.Builder
	for _, c := range []struct {
		name             string
		ups, tops, zones []byte
		want             func(dir string) (text, variant string)
		refused          string // the variant of the file named by want
	}{
		{"good", b.bins["ups"], b.bins["tops"], b.bins["zones"], nil, ""},
		{"one key no member has", upsZZ, topsZZ, zonesZZ, verdict(zonesZZ, "zones"), "unknownValue"},
		{"a row other than its head", swapped, topsZZ, zonesPair, verdict(swapped, "ups"), "keyField"},
	} {
		dir := filepath.Join(run, "snap", c.name)
		writeBytes(t, filepath.Join(dir, "ups"+binExt), c.ups)
		writeBytes(t, filepath.Join(dir, "tops"+binExt), c.tops)
		writeBytes(t, filepath.Join(dir, "zones"+binExt), c.zones)
		args = append(args, "snapshot", dir)
		text := "OK"
		if c.want != nil {
			refusal, variant := c.want(dir)
			if text = "ERR " + refusal; variant != c.refused {
				t.Errorf("%s: binwire gives %q, want %s", c.name, text, c.refused)
			}
		}
		want.WriteString("== " + dir + "\n" + text + "\n")
	}
	got, err := buildOne(brFirst(t, run, sources), args)
	if err != nil {
		t.Fatal(err)
	}
	if got != want.String() {
		t.Errorf("snapshot verdicts:\n%s\nwant\n%s", got, want.String())
	}
}
