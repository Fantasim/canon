package gogen_test

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// unsetSnapSrc is package game, in data mode, whose snapshot reads ups, keyed by a ref into zones and counting by refs into zones, then tops, keyed by a ref into ups, then zones, keyed by an id of lib: ups is read before the list its refs name; %s are the rows of each.
const unsetSnapSrc = `/// A snapshot of lists keyed by refs into one another.
package game

import lib

/// A row keyed by a zone.
record Up {
  /// Its zone.
  key: ref zones
  /// Counts by zone.
  by: {ref zones: Int}
}

/// The ups.
@reload
let ups: [Up] keyed by key = [%s]

/// A row keyed by an up.
record Top {
  /// Its up.
  key: ref ups
}

/// The tops.
@reload
let tops: [Top] keyed by key = [%s]

/// A zone of an item.
record Zone {
  /// Its item.
  item: ref lib.items
}

/// The zones.
@reload
let zones: [Zone] keyed by item = [%s]

emit json { out: "@out/json/game/" }
emit bin { out: "@out/bin/game/" }
emit go { out: "@out/go/game", package: "game", mode: data }
`

// unsetSnapMain is a driver printing, for each directory its arguments name, OK or ERR and the error of game.Store.Reload of it.
const unsetSnapMain = `package main

import (
	"fmt"
	"os"

	"example.com/data/go/game"
)

func main() {
	for _, dir := range os.Args[1:] {
		if err := game.Store.Reload(dir); err != nil {
			fmt.Println("ERR " + err.Error())
			continue
		}
		fmt.Println("OK")
	}
}
`

// unsetSnapValues are the snapshot's values in declaration order: the order Reload reads their chunks in.
var unsetSnapValues = []string{"ups", "tops", "zones"}

// unsetUps are rows of ups keyed by keys, counting nothing.
func unsetUps(keys ...string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = "{ key: " + k + ", by: {} }"
	}
	return out
}

// unsetSnapBuild builds lib with ids and game with the rows of ups and the keys of tops and zones.
func unsetSnapBuild(t *testing.T, ids []string, ups, tops, zones []string) *dataBuild {
	t.Helper()
	rows := func(field string, keys []string) string {
		out := make([]string, len(keys))
		for i, k := range keys {
			out[i] = "{ " + field + ": " + k + " }"
		}
		return strings.Join(out, ", ")
	}
	return buildDataSources(t, map[string]string{
		"lib/lib.canon":   fmt.Sprintf(unsetLib, unsetItems(ids)),
		"game/game.canon": fmt.Sprintf(unsetSnapSrc, strings.Join(ups, ", "), rows("key", tops), rows("item", zones)),
	})
}

// unsetSnapWant is the verdict of a Reload of dir holding files, read as b's reader reads them: OK, or ERR and the first refusal binwire.Verdict gives, the values' files in declaration order (CODEGEN.md §5.11), with the variant refused.
func unsetSnapWant(t *testing.T, b *dataBuild, dir string, files map[string][]byte) (string, string) {
	t.Helper()
	p := b.pkgs["game"]
	pkgs := slices.Collect(maps.Values(b.pkgs))
	slices.SortFunc(pkgs, func(a, c *ir.Package) int { return strings.Compare(a.Name, c.Name) })
	e := p.Emits[slices.IndexFunc(p.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetGo })]
	held := bindiff.HeldOf(pkgs, p, e)
	for _, name := range unsetSnapValues {
		bv := b.value(t, "game", name)
		text, variant := dataVerdict(t, bv, dir+"/"+name+dataExt, files[name], held)
		if variant != "" {
			return "ERR " + text, variant
		}
	}
	return "OK", ""
}

// unsetSnapIDs are lib's ids when the snapshot's reader is built: axe and bow, as long as each other, let a row's key be written as another member's.
var unsetSnapIDs = []string{"sword", "axe", "bow"}

// CODEGEN.md §5.9, §5.11, BINARY.md §6.2, §6.3, DECISIONS 689: in a snapshot, a key no member of the held id has is refused `unknownValue` at the first ref naming it, in rows read in declaration order: ups' key, one step up the chain from the id, though zones' head holds it; tops' key, two steps up; a map's key in ups; a key field that differs from its head, both members, is `keyField`. Each Reload's verdict is binwire.Verdict's on the first file it refuses, in declaration order.
func TestBinReadUnsetSnapshot(t *testing.T) {
	all := append(slices.Clone(unsetSnapIDs), "zz", "yy")
	b := unsetSnapBuild(t, unsetSnapIDs, unsetUps("sword"), []string{"sword"}, []string{"sword"})
	one := unsetSnapBuild(t, all, unsetUps("zz"), []string{"zz"}, []string{"zz"})
	pair := unsetSnapBuild(t, unsetSnapIDs, unsetUps("axe", "bow"), []string{"axe"}, []string{"axe", "bow"})
	counts := unsetSnapBuild(t, all, []string{"{ key: sword, by: { zz: 1, yy: 2 } }"}, []string{"sword"}, []string{"sword", "zz", "yy"})
	files := func(d *dataBuild) map[string][]byte {
		out := map[string][]byte{}
		for _, name := range unsetSnapValues {
			out[name] = d.value(t, "game", name).file
			if schemaOf(out[name]) != schemaOf(b.value(t, "game", name).file) {
				t.Fatalf("%s: the file's schema is not the reader's", name)
			}
		}
		return out
	}
	twoUp := files(b)
	twoUp["tops"] = files(one)["tops"]
	swapped := files(pair) // ups' row 0 holds bow, its head axe
	h := layoutOf(swapped["ups"]).h
	swapped["ups"] = sealed(swapped["ups"], replaceAt(h+bytes.Index(swapped["ups"][h:], []byte("\x03axe"))+1, "bow"))
	root := t.TempDir()
	var args []string
	var want strings.Builder
	for _, c := range []struct {
		name, refused, text string
		files               map[string][]byte
	}{
		{"good", "", "", files(b)},
		{"one key no member has", unsetUnknown, "/ups.cbin: byte 84: Up.key: unknown value zz; ", files(one)},
		{"two steps up the chain", unsetUnknown, "/tops.cbin: byte 84: Top.key: unknown value zz; ", twoUp},
		{"a map of two keys no member has", unsetUnknown, "/ups.cbin: byte ", files(counts)},
		{"a row other than its head", "keyField", "/ups.cbin: byte ", swapped},
	} {
		dir := filepath.Join(root, strings.ReplaceAll(c.name, " ", "-"))
		for name, file := range c.files { //canon:unordered each file alone
			if err := os.MkdirAll(dir, dataDirPerm); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name+dataExt), file, dataFilePerm); err != nil {
				t.Fatal(err)
			}
		}
		text, variant := unsetSnapWant(t, b, dir, c.files)
		if variant != c.refused {
			t.Errorf("%s: binwire says %q, want %s", c.name, text, c.refused)
		}
		if !strings.Contains(text, c.text) {
			t.Errorf("%s: binwire's first refusal is %q, want %q", c.name, text, c.text)
		}
		args = append(args, dir)
		want.WriteString(text + "\n")
	}
	mod := writeModule(t, mergeData(b.files, map[string][]byte{"drv/main.go": []byte(unsetSnapMain)}), "", "", nil)
	exe := filepath.Join(mod, binReadExe)
	run(t, mod, exec.Command("go", "build", "-o", exe, "./drv"))
	out, err := exec.Command(exe, args...).Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != want.String() {
		t.Errorf("snapshot verdicts:\n%s\nwant\n%s", out, want.String())
	}
}

// unsetOtherSrc is package game, in data mode: zones, keyed by an id of lib, and links, keyed by a ref into zones, a value of the same package whose file a reader of links does not hold; %s are the rows of each.
const unsetOtherSrc = `/// Zones and links.
package game

import lib

/// A zone.
record Zone {
  /// Its item.
  item: ref lib.items
}

/// The zones.
let zones: [Zone] keyed by item = [%s]

/// A link.
record Link {
  /// To.
  to: ref zones
}

/// The links.
let links: [Link] keyed by to = [%s]

emit json { out: "@out/json/game/" }
emit bin { out: "@out/bin/game/" }
emit go { out: "@out/go/game", package: "game", mode: data }
`

// BINARY.md §6.3, DECISIONS 689, owed 121: a ref into another value of the same package, whose chain ends at a closed id the reader holds, naming a key no member has is `unknownValue`: plain binwire.Verdict, holding lib's items only, says so, and the Go reader does.
func TestBinHeldChainOtherValue(t *testing.T) {
	src := func(ids []string, key string) map[string]string {
		return map[string]string{
			"lib/lib.canon":   fmt.Sprintf(unsetLib, unsetItems(ids)),
			"game/game.canon": fmt.Sprintf(unsetOtherSrc, "{ item: "+key+" }", "{ to: "+key+" }"),
		}
	}
	b := buildDataSources(t, src(unsetBuilt, "sword"))
	bv := b.value(t, "game", "links")
	file := buildDataSources(t, src([]string{"sword", "axe", "zz"}, "zz")).value(t, "game", "links").file
	if schemaOf(file) != schemaOf(bv.file) {
		t.Fatal("the file's schema is not the reader's")
	}
	x := newDifferential(t, b, "game")
	if text, _ := dataVerdict(t, bv, "links.cbin", file, x.held); !strings.Contains(text, ": Link.to: unknown value zz; ") {
		t.Errorf("binwire, holding lib's items only, says %s, want Link.to: unknown value zz", text)
	}
	if n := x.compare(t, []diffFile{{"links", "as built", bv.file}, {"links", "zz", file}}); n != 1 {
		t.Errorf("%d files accepted, want the good one", n)
	}
}
