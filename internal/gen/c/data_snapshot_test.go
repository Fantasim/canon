package cgen_test

import (
	"bytes"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// For one file of a snapshot, snapMutants seeded mutants of it are read, and, each chosen by a seed, pokedBytes of its bytes changed to each value pokesAt gives, snapSwaps of its items replaced, at most snapTurns bits turned; bothBroken is how many snapshots of a package have two of their files damaged.
const (
	snapMutants = 60
	pokedBytes  = 60
	snapSwaps   = 700
	snapTurns   = 500
	bothBroken  = 1500
)

// CODEGEN.md §8a.12 CBR-14, CBS-07, BINARY.md §4: every container of a snapshot of the files canon build writes reads as binwire dumps its file, by the accessors any data value has, and each ref into another value of it is found by that value's Find, or its Get.
func TestCBinSnapshotGood(t *testing.T) {
	t.Parallel()
	b := snapsProject(t)
	var asks []opening
	for _, name := range snapNames {
		asks = append(asks, b.opening(t, name))
	}
	for i, r := range b.opened(t, asks) {
		if !r.OK {
			t.Errorf("%s is refused: %s", asks[i].name, r.Err)
		}
	}
}

// The files of paths, and those of snaps the tests change, by their place in the snapshot's order.
const (
	zonesFile, roadsFile                        = 0, 1
	treesFile, placesFile, homesFile, startFile = 0, 1, 7, 8
	tripsFile                                   = 10
)

// ordered is a snapshot and the refusal it gets: want, or, where that is "", what binwire says of file by itself; allowed for one it does not refuse.
type ordered struct {
	opening
	file int
	want string
}

const allowed = "allowed"

// CODEGEN.md §5.9 R7, §5.11, §8a.12 CBR-14, CBR-09, BINARY.md §6.1 (ADR-0031 §9.1 TestCBinSnapshotOrder): the head of every file is checked, its row count's refinement included, before a row of any, in the order of the values; then the rows of each in that order, a ref to a key another file does not hold `noEntry` where it is read, so after a fault before it and before one behind it; err->value names the refused file, and the texts are those of the C++ snapshot on the same bytes.
func TestCBinSnapshotOrder(t *testing.T) {
	t.Parallel()
	b := snapsProject(t)
	good := b.opening(t, pathsName)
	const zones, roads = "zones" + binExt, "roads" + binExt
	noTo := func(o opening) string {
		return diag.E8154.TextNoEntry(roads, int64(firstOf(t, o.file(roadsFile), "roads[0].to")), "Road.to", "b")
	}
	noVia := diag.E8154.TextNoEntry(zones, int64(firstOf(t, good.file(zonesFile), "zones[0].via")), "Zone.via", "-3")
	noFrom := diag.E8154.TextNoEntry(roads, int64(firstOf(t, good.file(roadsFile), "roads[0].from")), "Road.from", "q")

	rowFault := change{"zones[1].name", 0, []byte("\x01b\x00")}
	roadFault := change{"roads[1].from", 0, []byte("\x01b\x00")}
	noRoad, noZone := change{"zones[0].via", 0, []byte{5}}, change{"roads[0].from", 0, text("q")}
	magic := func(i int) []byte {
		file := bytes.Clone(good.files[i])
		file[0] ^= 1
		return bindiff.Reseal(file)
	}
	five := snapsEdited(t, "paths/paths.canon", [2]string{"let roads: [Road](..=4) keyed by n = [", "let roads: [Road] keyed by n = [{ n: 5, from: \"a\" }, { n: 6, from: \"a\" }, { n: 7, from: \"a\" }, "})
	many := renamed(t, five.bins["paths.roads"], good.file(roadsFile).v.Schema)
	other := snapsEdited(t, "paths/paths.canon", [2]string{"{ name: \"b\" }", "{ name: \"c\" }"}, [2]string{"to: \"b\" }", "to: \"c\" }"}, [2]string{"{ n: 2, from: \"b\" }", "{ n: 2, from: \"a\" }"}).opening(t, pathsName)

	broken := good.changed(t, "a zone's fault", zonesFile, rowFault)
	cases := []ordered{
		{broken.with("the roads' magic", roadsFile, magic(roadsFile)), roadsFile, diag.E8154.TextNotData(roads)},
		{broken.with("too many roads", roadsFile, many), roadsFile, ""},
		{good.with("the zones' magic", zonesFile, magic(zonesFile)).with("the roads' magic", roadsFile, magic(roadsFile)), zonesFile, diag.E8154.TextNotData(zones)},
		{good.changed(t, "no such zone, then a fault", roadsFile, noZone, roadFault), roadsFile, noFrom},
		{good.changed(t, "a fault, then no such zone", roadsFile, change{"roads[0].from", 0, []byte{1, 0xff}}, change{"roads[1].from", 0, text("q")}), roadsFile, ""},
		{good.changed(t, "no such road, then a fault", zonesFile, noRoad, rowFault).changed(t, "no such zone", roadsFile, noZone), zonesFile, noVia},
		{broken.changed(t, "no such zone", roadsFile, noZone), zonesFile, ""},
		{good.with("other zones", zonesFile, other.files[zonesFile]), roadsFile, noTo(good)},
		{good.with("other zones", zonesFile, other.files[zonesFile]).with("their roads", roadsFile, other.files[roadsFile]), 0, allowed},
	}
	asks := make([]opening, len(cases))
	for i, c := range cases {
		asks[i] = c.opening
	}
	for i, r := range b.opened(t, asks) {
		c := cases[i]
		if c.want == "" {
			alone, err := bindiff.Reference(c.p, c.opening.file(c.file).v, c.files[c.file], binwire.Strict, nil)
			if err != nil || alone.OK {
				t.Fatalf("%s: binwire says %v %s", c.name, err, alone.Text())
			}
			c.want = alone.Err
		}
		if c.want == allowed {
			c.want = ""
		}
		if r.Err != c.want {
			t.Errorf("%s: refused %q, want %q", c.name, r.Err, c.want)
		}
	}
}

// CODEGEN.md §5.11, §8a.12 CBR-14: a snapshot given a value's file in another's place, one file twice, one of no byte or a NULL one is refused as the C++ one is, the file named, and leaves every container empty.
func TestCBinSnapshotGiven(t *testing.T) {
	t.Parallel()
	b := snapsProject(t)
	var asks []opening
	for _, name := range snapNames {
		good := b.opening(t, name)
		for i := range good.files {
			asks = append(asks, good.with(fmt.Sprintf("a NULL for file %d", i), i, nil), good.with(fmt.Sprintf("no byte of file %d", i), i, []byte{}))
			for j := range i {
				asks = append(asks,
					good.with(fmt.Sprintf("file %d given as %d", i, j), j, good.files[i]).with("and the other way", i, good.files[j]),
					good.with(fmt.Sprintf("file %d given twice, as %d too", i, j), j, good.files[i]), good.with(fmt.Sprintf("file %d given twice, as %d too", j, i), i, good.files[j]))
			}
		}
	}
	for i, r := range b.opened(t, asks) {
		if r.OK {
			t.Errorf("%s is accepted", asks[i].name)
		}
	}
	t.Log(len(asks))
}

// CODEGEN.md §8a.12 CBR-14, CBR-02, CBR-09, BINARY.md §6 (ADR-0031 §9.1): each file of a snapshot damaged as TestCBinReadHostile damages a value's, the others good, and two of them at once, read under -fsanitize=address,undefined, get the C++ snapshot's text, its file and offset, or binwire's dump of every file; every ref into another value of a snapshot is refused `noEntry` for some of them.
func TestCBinSnapshotHostile(t *testing.T) {
	t.Parallel()
	b := snapsProject(t)
	files, refused, met := 0, 0, map[string]bool{}
	for _, name := range snapNames {
		good := b.opening(t, name)
		sites := missable(t, good)
		read := func(asks []opening) {
			files += len(asks)
			for _, r := range b.opened(t, asks) {
				if r.OK {
					continue
				}
				refused++
				for site, mark := range sites { //canon:unordered fills a set
					if strings.Contains(r.Err, mark) {
						met[site] = true
					}
				}
			}
		}
		rng, broken := rand.New(rand.NewPCG(uint64(len(name)), 1)), make([][]asked, len(good.files))
		for i := range good.files {
			broken[i] = brokenFiles(t, good.file(i), rng)
			asks := make([]opening, len(broken[i]))
			for k, a := range broken[i] {
				asks[k] = good.with(a.name, i, a.bytes)
			}
			read(asks)
		}
		if name == snapsName { // a town the reader holds, which no home is of, and a way of no turn, each beside a literal too
			read([]opening{
				good.changed(t, "no such home", homesFile, change{"homes[0].next", 0, text("ash")}), good.changed(t, "no such home", startFile, change{"start.homes[0]", 0, text("ash")}),
				good.changed(t, "no such turn", tripsFile, change{"trips[0].turn", 0, []byte{0, 2}}),
				good.changed(t, "no such home beside none", tripsFile, change{"trips[0].home", 0, append([]byte{0}, text("ash")...)}),
			})
		}
		if len(broken) > 1 {
			read(brokenPairs(good, broken, rng))
		}
		for _, site := range slices.Sorted(maps.Keys(sites)) {
			if !met[site] {
				t.Errorf("no file of %s is refused for a key at %s", name, site)
			}
		}
	}
	t.Log(files, "snapshots,", refused, "refused")
}

// brokenFiles are g's damaged files: the directed ones, mutants, those of a changed key, and those rng chooses with a byte, an item or a bit changed.
func brokenFiles(t *testing.T, g asked, rng *rand.Rand) []asked {
	t.Helper()
	one := []asked{g}
	out := slices.Concat(hostile(t, one, snapMutants), keySwaps(t, one))
	for range pokedBytes {
		out = append(out, pokesAt(g, rng.IntN(len(g.bytes)))...)
	}
	if cuts := swapCuts(t, g); len(cuts) > 0 {
		for range snapSwaps {
			c := cuts[rng.IntN(len(cuts))]
			out = append(out, asked{g.name + ": " + c.name, g.p, g.v, spliced(g.bytes, c.splice)})
		}
	}
	bits := turns(t, one)
	rng.Shuffle(len(bits), func(i, j int) { bits[i], bits[j] = bits[j], bits[i] })
	return append(out, bits[:min(snapTurns, len(bits))]...)
}

// brokenPairs are snapshots of good with two files damaged, each one of its broken ones, chosen by rng.
func brokenPairs(good opening, broken [][]asked, rng *rand.Rand) []opening {
	out := make([]opening, bothBroken)
	for k := range out {
		i := rng.IntN(len(broken))
		j := (i + 1 + rng.IntN(len(broken)-1)) % len(broken)
		x, y := broken[i][rng.IntN(len(broken[i]))], broken[j][rng.IntN(len(broken[j]))]
		out[k] = good.with(x.name, i, x.bytes).with(y.name, j, y.bytes)
	}
	return out
}

// missable are the sites at which o's readers refuse a key no row has, with what each such text holds.
func missable(t *testing.T, o opening) map[string]string {
	t.Helper()
	all, err := cgen.DataRefusals(o.p, cEmit(o.p))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, v := range o.values {
		for _, x := range all[v.Name] {
			if x.Variant != "noEntry" {
				continue
			}
			_, mark, _ := strings.Cut(diag.E8154.TextNoEntry("", 0, x.Site, "\x00"), "0")
			out[x.Site], _, _ = strings.Cut(mark, "\x00")
		}
	}
	return out
}
