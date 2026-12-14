package gogen_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// unsetLib is package lib, baked, whose closed ids key the lists below: %s are its items.
const unsetLib = `/// Items, baked.
package lib

/// An item.
record Item {
  /// Its rank.
  rank: Int
}

/// The items.
let items: table Item = {
%s}

emit go { out: "@out/go/lib", package: "lib" }
`

// unsetSrc is package uz, in data mode: zones, keyed by an id of lib, whose rows hold refs to themselves as a map's keys, as the keys of keyed lists inside a value, of one record keyed by either of its fields and of one holding lists of itself, as the key of a record whose reader is cut, and as a union's base, whose literal is the id's first member; %s are Wide's fields before its key, then the zones.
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
  u: ref zones | "sword"
}

/// The zones.
let zones: [Zone] keyed by item = [
%s]

emit json { out: "@out/json/uz/" }
emit bin { out: "@out/bin/uz/" }
emit go { out: "@out/go/uz", package: "uz", mode: data }
`

// The shapes of the tests below: Wide's String fields, the line budget its reader is cut at, the ids lib holds when the reader is built and when the files are, and the many keys no member has of the allocation's files, short and long.
const (
	unsetWide    = 4
	unsetCut     = 6
	unsetMany    = 200
	unsetLong    = 40
	unsetFile    = "zones"
	unsetRefusal = "Zone.item: unknown value zz; "
	unsetRepeat  = "keyRepeat"
	unsetUnknown = "unknownValue"
)

// unsetBuilt and unsetAll are lib's ids when the reader is built, and when the files it reads are: zz and yy no member of the first.
var unsetBuilt, unsetAll = []string{"sword", "axe"}, []string{"sword", "axe", "zz", "yy"}

// unsetItems are lib's items of the ids.
func unsetItems(ids []string) string {
	var b strings.Builder
	for i, id := range ids {
		fmt.Fprintf(&b, "  %s { rank: %d }\n", id, i)
	}
	return b.String()
}

// unsetWideFields are Wide's fields before its key, and a row's values of them.
func unsetWideFields() (decl, values string) {
	var d, v strings.Builder
	for i := range unsetWide {
		fmt.Fprintf(&d, "  /// Field %d.\n  f%d: String\n", i, i)
		fmt.Fprintf(&v, "f%d: \"\", ", i)
	}
	return d.String(), v.String()
}

// unsetRow is a zone of item, field's value replaced by value when it is named; WIDE in value stands for a Wide's fields before its key.
func unsetRow(item, field, value string) string {
	_, wide := unsetWideFields()
	parts := []string{"item: " + item}
	for _, f := range [][2]string{{"by", "{}"}, {"peers", "[]"}, {"back", "[]"}, {"nests", "[]"}, {"wides", "[]"}, {"u", `"sword"`}} {
		if f[0] == field {
			f[1] = strings.ReplaceAll(value, "WIDE", wide)
		}
		parts = append(parts, f[0]+": "+f[1])
	}
	return "  { " + strings.Join(parts, ", ") + " },\n"
}

// unsetBuild builds lib with ids and uz with the zones rows.
func unsetBuild(t *testing.T, ids []string, rows ...string) *dataBuild {
	t.Helper()
	decl, _ := unsetWideFields()
	return buildDataSources(t, map[string]string{
		"lib/lib.canon": fmt.Sprintf(unsetLib, unsetItems(ids)),
		"uz/uz.canon":   fmt.Sprintf(unsetSrc, decl, strings.Join(rows, "")),
	})
}

// unsetReader is uz built with lib's unsetBuilt ids, its Go readers cut at unsetCut lines, with its differential.
func unsetReader(t *testing.T) (*dataBuild, *differential) {
	t.Helper()
	b := unsetBuild(t, unsetBuilt, unsetRow("sword", "", ""), unsetRow("axe", "", ""))
	b.files = replaceGo(b.files, generateGoWith(t, cutAt(unsetCut), b.pkgs["uz"]), "go/uz/")
	if !strings.Contains(string(b.files["go/uz/uz.gen.go"]), ir.GoPart("binWide", 1)+"(") {
		t.Error("Wide's reader is not cut")
	}
	return b, newDifferential(t, b, "uz")
}

// unsetFileOf is zones as the build with lib's unsetAll ids writes it, holding rows; its schema must be the reader's.
func unsetFileOf(t *testing.T, reader binValue, rows ...string) []byte {
	t.Helper()
	file := unsetBuild(t, unsetAll, rows...).value(t, "uz", unsetFile).file
	if schemaOf(file) != schemaOf(reader.file) {
		t.Fatalf("the file's schema %q is not the reader's %q", schemaOf(file), schemaOf(reader.file))
	}
	return file
}

// schemaOf is a file's schema identifier (BINARY.md §5.2).
func schemaOf(file []byte) string {
	return string(file[schemaTextAt : schemaTextAt+int(binary.LittleEndian.Uint16(file[schemaLenAt:]))])
}

// unsetTwice is file with the first yy its rows hold written zz, its checksums resealed: two equal keys no member has.
func unsetTwice(t *testing.T, file []byte) []byte {
	t.Helper()
	h := layoutOf(file).h
	at := bytes.Index(file[h:], []byte("\x02yy"))
	if at < 0 {
		t.Fatal("no yy in the rows")
	}
	return sealed(file, replaceAt(h+at+1, "zz"))
}

// unsetCases change one field of the first zone, sword, the others empty; rows zz and yy, ids no item of the reader's lib has, follow it, so a ref to either is found in the file's own key column: the file's first fault is the zz row's own key, `unknownValue`, unless twice, where two equal keys no member has, written by unsetTwice, come first (`keyRepeat`). The first eight are the review's shapes.
var unsetCases = []struct {
	name, field, value string
	twice              bool
}{
	{"by {zz:1, yy:2}", "by", "{ zz: 1, yy: 2 }", false},
	{"by {sword:1, zz:2}", "by", "{ sword: 1, zz: 2 }", false},
	{"by {zz:1, sword:2}", "by", "{ zz: 1, sword: 2 }", false},
	{"peers zz+yy", "peers", "[{ to: zz, from: sword, more: [] }, { to: yy, from: sword, more: [] }]", false},
	{"peers sword+zz", "peers", "[{ to: sword, from: zz, more: [] }, { to: zz, from: zz, more: [] }]", false},
	{"peers zz+sword", "peers", "[{ to: zz, from: sword, more: [] }, { to: sword, from: sword, more: [] }]", false},
	{"by, one unset twice", "by", "{ zz: 1, sword: 2, yy: 3 }", true},
	{"peers, one unset twice", "peers", "[{ to: zz, from: sword, more: [] }, { to: yy, from: sword, more: [] }]", true},
	{"back, keyed by its second field", "back", "[{ to: zz, from: zz, more: [] }, { to: zz, from: sword, more: [] }]", false},
	{"back, its second field twice", "back", "[{ to: sword, from: zz, more: [] }, { to: sword, from: yy, more: [] }]", true},
	{"lists inside the elements", "peers", "[{ to: zz, from: zz, more: [{ to: yy, from: zz, more: [] }] }, { to: yy, from: zz, more: [{ to: zz, from: zz, more: [] }, { to: sword, from: zz, more: [] }] }]", false},
	{"the key after the elements it holds", "nests", "[{ inner: [{ inner: [], at: yy }], at: zz }, { inner: [{ inner: [], at: zz }], at: sword }]", false},
	{"the key after the elements it holds, twice", "nests", "[{ inner: [], at: zz }, { inner: [{ inner: [], at: sword }], at: yy }]", true},
	{"a cut reader's key", "wides", "[{ WIDEkey: zz }, { WIDEkey: yy }, { WIDEkey: sword }]", false},
	{"a cut reader's key, twice", "wides", "[{ WIDEkey: zz }, { WIDEkey: yy }]", true},
	{"a union's base, the literal's member", "u", "zz", false},
}

// BINARY.md §6.2, §6.3, §7, CODEGEN.md §5.8, §5.9 (GO-BIN-READ round 4; DECISIONS 689's order changes in BIN-HELDCHAIN): a key of the file's own keyed list that no member of the held closed id has is compared by the wire text read, never as the id's first member its slot holds until its row is refused: refs to two such rows, or to one and to that first member, repeat nothing in a map or in a keyed list inside a value, whichever field keys it, wherever it stands among the element's fields, in a reader cut or whole, and a union whose literal is that first member reads the text, not the literal; the same such key twice is `keyRepeat`. Each file, the good one and its directed hostile set get binwire.Verdict's verdict, through every getter of an accepted file.
func TestBinReadUnsetKeys(t *testing.T) {
	b, x := unsetReader(t)
	bv := b.value(t, "uz", unsetFile)
	files := []diffFile{{unsetFile, "as built", bv.file}}
	for _, c := range unsetCases {
		file := unsetFileOf(t, bv, unsetRow("sword", c.field, c.value), unsetRow("zz", "", ""), unsetRow("yy", "", ""))
		want, text := unsetUnknown, unsetRefusal
		if c.twice {
			file, want, text = unsetTwice(t, file), unsetRepeat, ": a key repeats "
		}
		if got, variant := dataVerdict(t, bv, unsetFile+dataExt, file, x.heldOf(unsetFile)); variant != want || !strings.Contains(got, text) {
			t.Errorf("%s: binwire says %q (%s), want %s %q", c.name, got, variant, want, text)
		}
		files = append(files, diffFile{unsetFile, c.name, file})
	}
	cases, err := bindiff.Hostile(bv.file, bv.p, bv.v, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if c.Mode == binwire.Strict {
			files = append(files, diffFile{unsetFile, c.Name, c.File})
		}
	}
	if n := x.compare(t, files); n == 0 {
		t.Error("no file was accepted")
	}
}

// unsetManyFile is zones whose first row's map and peers hold unsetMany keys no member of the reader's lib has, each pad longer, each the key of a row after it.
func unsetManyFile(t *testing.T, reader binValue, pad string) []byte {
	t.Helper()
	ids := slices.Clone(unsetBuilt)
	var by, peers, rows []string
	for i := range unsetMany {
		id := fmt.Sprintf("z%d%s", i, pad)
		ids = append(ids, id)
		by, peers = append(by, id+": 1"), append(peers, "{ to: "+id+", from: "+id+", more: [] }")
		rows = append(rows, unsetRow(id, "", ""))
	}
	first := strings.Replace(unsetRow("sword", "by", "{ "+strings.Join(by, ", ")+" }"), "peers: []", "peers: ["+strings.Join(peers, ", ")+"]", 1)
	decl, _ := unsetWideFields()
	a := buildDataSources(t, map[string]string{
		"lib/lib.canon": fmt.Sprintf(unsetLib, unsetItems(ids)),
		"uz/uz.canon":   fmt.Sprintf(unsetSrc, decl, first+strings.Join(rows, "")),
	})
	file := a.value(t, "uz", unsetFile).file
	if schemaOf(file) != schemaOf(reader.file) {
		t.Fatalf("the file's schema %q is not the reader's %q", schemaOf(file), schemaOf(reader.file))
	}
	return file
}

// BINARY.md §7, CODEGEN.md §5.9 (GO-BIN-READ round 4): the wire texts a reader keeps of keys no member may have are within the bound n × ZonesAllocPerByte, for a file of hundreds of them as a map's keys and a keyed list's, short and long, the good file and its directed hostile set, with the rendering of a refusal beside it as TestBinAllocBound allows; a file of them is refused as binwire refuses it.
func TestBinAllocUnsetKeys(t *testing.T) {
	b, x := unsetReader(t)
	bv := b.value(t, "uz", unsetFile)
	files := []diffFile{{unsetFile, "as built, first", bv.file}, {unsetFile, "as built", bv.file}}
	for _, pad := range []string{"", strings.Repeat("y", unsetLong)} {
		files = append(files, diffFile{unsetFile, fmt.Sprintf("%d keys no member has, %d bytes longer", unsetMany, len(pad)), unsetManyFile(t, bv, pad)})
	}
	x.compare(t, files[len(files)-2:])
	shown := len(files)
	cases, err := bindiff.Hostile(bv.file, bv.p, bv.v, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if c.Mode == binwire.Strict {
			files = append(files, diffFile{unsetFile, c.Name, c.File})
		}
	}
	dir := t.TempDir()
	reqs := make([]bindiff.Request, len(files))
	for i, f := range files {
		path := filepath.Join(dir, fmt.Sprintf("%06d.cbin", i))
		if err := os.WriteFile(path, f.file, dataFilePerm); err != nil {
			t.Fatal(err)
		}
		reqs[i] = bindiff.Request{Value: diffMeasure + unsetFile, Path: path}
	}
	got, err := bindiff.Run(x.cmd(), reqs)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range got[1:] {
		f := files[i+1]
		var n, s, text int
		if _, err := fmt.Sscan(r.Dump, &n, &s, &text); err != nil {
			t.Fatal(err)
		}
		bound := len(f.file) * s
		if text > 0 {
			bound += refusalCopies*text + refusalArgs
		}
		if n > bound {
			t.Errorf("%s: %d bytes allocated %d, past n × %d (a text of %d)", f.name, len(f.file), n, s, text)
		}
		if i+1 < shown {
			t.Logf("%s: %d bytes allocated %d of %d (S %d)", f.name, len(f.file), n, bound, s)
		}
	}
}

// unsetHolderSrc is package uz, in data mode: a zone, keyed by an id of lib, held by two keyed lists, its peers keyed by a ref into zones, which a reader checks in zones' key column only while it reads zones' file (ir.GoRefHolderFile); %s are the zones.
const unsetHolderSrc = `/// Zones held by two lists.
package uz

import lib

/// A peer.
record Peer {
  /// To.
  to: ref zones
}

/// A zone.
record Zone {
  /// Its item.
  item: ref lib.items
  /// Peers.
  peers: [Peer] keyed by to
}

/// The zones.
let zones: [Zone] keyed by item = [
%s]

/// Other zones.
let others: [Zone] keyed by item = [
  { item: sword, peers: [] },
]

emit json { out: "@out/json/uz/" }
emit bin { out: "@out/bin/uz/" }
emit go { out: "@out/go/uz", package: "uz", mode: data }
`

// BINARY.md §6.3, CODEGEN.md §5.8, §5.9 (GO-BIN-READ round 4): a class two values hold checks a ref into one of them in that value's key column only while it reads that value's file; there a key no member of the held id has is compared by its wire text, so refs to two such rows repeat nothing, and the file is refused at the row holding the key, as binwire refuses it.
func TestBinReadUnsetHolder(t *testing.T) {
	src := func(ids []string, rows string) map[string]string {
		return map[string]string{"lib/lib.canon": fmt.Sprintf(unsetLib, unsetItems(ids)), "uz/uz.canon": fmt.Sprintf(unsetHolderSrc, rows)}
	}
	b := buildDataSources(t, src(unsetBuilt, "  { item: sword, peers: [] },\n  { item: axe, peers: [] },\n"))
	if !strings.Contains(string(b.files["go/uz/uz.gen.go"]), "hold string, wires []string)") {
		t.Error("Peer's reader checks no ref by its holder")
	}
	bv := b.value(t, "uz", unsetFile)
	file := buildDataSources(t, src(unsetAll, "  { item: sword, peers: [{ to: zz }, { to: yy }] },\n  { item: zz, peers: [] },\n  { item: yy, peers: [] },\n")).value(t, "uz", unsetFile).file
	if schemaOf(file) != schemaOf(bv.file) {
		t.Fatal("the file's schema is not the reader's")
	}
	x := newDifferential(t, b, "uz")
	if text, variant := dataVerdict(t, bv, unsetFile+dataExt, file, x.heldOf(unsetFile)); variant != unsetUnknown || !strings.Contains(text, unsetRefusal) {
		t.Errorf("binwire says %q (%s), want %s", text, variant, unsetRefusal)
	}
	x.compare(t, []diffFile{{unsetFile, "as built", bv.file}, {unsetFile, "peers zz+yy", file}})
}
