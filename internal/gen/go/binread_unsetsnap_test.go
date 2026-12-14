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
	pl, held := ir.PlanGoNames(p, e), bindiff.HeldOf(pkgs, p, e)
	for _, name := range unsetSnapValues {
		bv := b.value(t, "game", name)
		text, variant := dataVerdict(t, bv, dir+"/"+name+dataExt, files[name], chainHeld(p, pkgs, pl, held, bv.v))
		if variant != "" {
			return "ERR " + text, variant
		}
	}
	return "OK", ""
}

// CODEGEN.md §5.9, §5.11, BINARY.md §6.2, §6.3 (GO-BIN-READ round 4): in a snapshot a list keyed by a ref into another, whose one key no member of the held id has, equals its own head and passes, one step up the chain (ups) and two (tops), and refs to two such keys repeat nothing in a map; the list that holds the keys itself, read last, is refused (`unknownValue`, zones.cbin's byte 84 for the one key); a key field that does differ from its head is `keyField`, its member known or not. Each Reload's verdict is binwire.Verdict's on the first file it refuses, in declaration order.
func TestBinReadUnsetSnapshot(t *testing.T) {
	b := unsetSnapBuild(t, unsetBuilt, unsetUps("sword"), []string{"sword"}, []string{"sword"})
	one := unsetSnapBuild(t, unsetAll, unsetUps("zz"), []string{"zz"}, []string{"zz"})
	pair := unsetSnapBuild(t, unsetAll, unsetUps("zz", "yy"), []string{"zz"}, []string{"zz", "yy"})
	counts := unsetSnapBuild(t, unsetAll, []string{"{ key: zz, by: { zz: 1, yy: 2 } }"}, []string{"zz"}, []string{"zz", "yy"})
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
	swapped := files(pair) // ups' row 0 holds yy, its head zz
	h := layoutOf(swapped["ups"]).h
	swapped["ups"] = sealed(swapped["ups"], replaceAt(h+bytes.Index(swapped["ups"][h:], []byte("\x02zz"))+1, "yy"))
	root := t.TempDir()
	var args []string
	var want strings.Builder
	for _, c := range []struct {
		name    string
		files   map[string][]byte
		refused string
	}{
		{"good", files(b), ""},
		{"one key no member has", files(one), unsetUnknown},
		{"a map of two keys no member has", files(counts), unsetUnknown},
		{"a row other than its head", swapped, "keyField"},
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
		if c.refused == unsetUnknown && !strings.Contains(text, "/zones.cbin: byte ") || c.name == "one key no member has" && !strings.Contains(text, "/zones.cbin: byte 84: Zone.item: unknown value zz; ") {
			t.Errorf("%s: binwire's first refusal is %q, want zones.cbin's byte 84 (ups.cbin and tops.cbin accepted)", c.name, text)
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

// BINARY.md §6.3, DECISIONS 689, owed 121 (the 12-13 round-3 ruling, upheld 12-14): a ref into another value of the same package, whose chain ends at a closed id the reader holds, naming a key no member has is `unknownValue` in Go, where binwire, judging the ref's own target only, accepts the file until BIN-HELDCHAIN, which flips this pin. The differential sees it: chainHeld holds that value under the id's keys, so its oracle says what Go says.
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
	if text, _ := dataVerdict(t, bv, "links.cbin", file, x.held); text != okVerdict {
		t.Errorf("binwire, holding lib's items only, says %s, want ok until BIN-HELDCHAIN", text)
	}
	want, _ := x.expected(t, diffFile{"links", "zz", file})
	if !strings.Contains(want.Err, ": Link.to: unknown value zz; ") {
		t.Errorf("the oracle holding zones says %q, want Link.to: unknown value zz", want.Text())
	}
	if n := x.compare(t, []diffFile{{"links", "as built", bv.file}, {"links", "zz", file}}); n != 1 {
		t.Errorf("%d files accepted, want the good one", n)
	}
}
