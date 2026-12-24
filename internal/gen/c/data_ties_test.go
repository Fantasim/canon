package cgen_test

import (
	"bytes"
	"encoding/binary"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// collTies are pairs of faults a collection can hold both of, in BINARY.md §4.8's and §6.3's order, with what each second fault is alone.
var collTies = []refused{
	{"a map's key again", "sorts.maps", []change{{"maps[0].byName{key}", 1, text("b")}}, "keyRepeat"},
	{"a later key of no UTF-8", "sorts.maps", []change{{"maps[0].byName{key}", 2, []byte{1, 0xff}}}, "utf8"},
	{"a map's key again, a later key of no UTF-8", "sorts.maps", []change{{"maps[0].byName{key}", 1, text("b")}, {"maps[0].byName{key}", 2, []byte{1, 0xff}}}, "keyRepeat"},
	{"a map's key again, a value past its bound", "sorts.maps", []change{{"maps[0].byName{key}", 3, text("a")}, {"maps[0].byName[0]", 0, binary.AppendVarint(nil, 100)}}, "keyRepeat"},
	{"a map's key past its bound, twice", "sorts.maps", []change{{"maps[0].byShort{key}", 0, text("yyyy")}, {"maps[0].byShort{key}", 1, text("yyyy")}}, "byteLength"},
	{"a list's third element at fault", "sorts.lists", []change{{"lists[0].steps[2].names[0]", 0, []byte{1, 0xff}}}, "utf8"},
	{"a list's key again, a later element at fault", "sorts.lists", []change{{"lists[0].steps[1].size", 0, []byte{10}}, {"lists[0].steps[2].names[0]", 0, []byte{1, 0xff}}}, "keyRepeat"},
	{"a list's key again, a later key past its bound", "sorts.lists", []change{{"lists[0].steps[1].size", 0, []byte{10}}, {"lists[0].steps[2].size", 0, binary.AppendVarint(nil, 101)}}, "keyRepeat"},
	{"a list's key past its bound, twice", "sorts.lists", []change{{"lists[0].steps[0].size", 0, binary.AppendVarint(nil, 101)}, {"lists[0].steps[1].size", 0, binary.AppendVarint(nil, 101)}}, "value"},
	{"a list of too many", "sorts.lists", []change{{"lists[0].steps", 0, []byte{4}}, {"lists[0].steps[2].names[0]", 0, []byte{1, 'y', 12, 0}}}, "elementCount"},
	{"a list of too many, a key again", "sorts.lists", []change{{"lists[0].steps", 0, []byte{4}}, {"lists[0].steps[2].names[0]", 0, []byte{1, 'y', 10, 0}}}, "keyRepeat"},
	{"a literal again", "sorts.maps", []change{{"maps[0].byWord{key}", 3, []byte{1}}}, "keyRepeat"},
	{"a literal union's text again", "sorts.maps", []change{{"maps[0].byWord{key}", 5, text("c")}}, "keyRepeat"},
	{"a literal union's member again", "sorts.maps", []change{{"maps[0].byKind{key}", 4, []byte{1}}}, "keyRepeat"},
	{"a union's text that is a literal", "sorts.maps", []change{{"maps[0].byWord{key}", 5, text("a")}}, "literal"},
	{"a key of a set of 600", "sorts.bigs", []change{{"bigs.by{key}", 2, binary.AppendUvarint(nil, 599)}}, "keyRepeat"},
	{"a team's kind again", "trees.teams", []change{{"teams[0].under[1].kind", 0, []byte{0}}}, "keyRepeat"},
	{"a fault two levels below a later team", "trees.teams", []change{{"teams[0].under[2].under[0].staff[0].kind", 0, []byte{9}}}, "member"},
	{"a team's kind again, a fault two levels below a later one", "trees.teams", []change{{"teams[0].under[1].kind", 0, []byte{0}}, {"teams[0].under[2].under[0].staff[0].kind", 0, []byte{9}}}, "keyRepeat"},
	{"a team's kind again, another's again below a later one", "trees.teams", []change{{"teams[0].under[1].kind", 0, []byte{0}}, {"teams[0].under[2].under[0].staff", 0, []byte{2}}, {"teams[0].under[2].under[0].staff[0].n", 0, []byte{4, 1, 4}}}, "keyRepeat"},
	{"a team's kind again after what is below it", "trees.teams", []change{{"teams[0].under[2].kind", 0, []byte{2}}}, "keyRepeat"},
	{"a key of 40 again, past the 32nd", "knots.sets", []change{{"sets[0].by40{key}", 3, []byte{39}}}, "keyRepeat"},
	{"a key of a list of 40 again, past the 32nd", "knots.sets", []change{{"sets[0].list40[2].grade", 0, []byte{33}}}, "keyRepeat"},
	{"the last key of 512 again", "knots.sets", []change{{"sets[0].by512{key}", 3, binary.AppendUvarint(nil, 511)}}, "keyRepeat"},
	{"the last key of 513 again", "knots.sets", []change{{"sets[0].by513{key}", 0, binary.AppendUvarint(nil, 512)}}, "keyRepeat"},
	{"a key again, and no scratch", "knots.fews", []change{{"fews[0].by40{key}", 0, []byte{34}}}, "keyRepeat"},
	{"a listed key again, and no scratch", "knots.fews", []change{{"fews[0].list40[1].grade", 0, []byte{3}}}, "keyRepeat"},
	{"a crew too many", "knots.rafts", []change{{"rafts[0].crews", 0, []byte{4}}, {"rafts[0].crews[0].name", 0, append(text("a"), 0, 0, 1, 'z')}}, "elementCount"},
	{"a crew too many, a name again", "knots.rafts", []change{{"rafts[0].crews", 0, []byte{4}}, {"rafts[0].crews[0].name", 0, append(text("a"), 0, 0, 1, 'a')}}, "keyRepeat"},
	{"a kind read for a crew's raft again", "knots.rafts", []change{{"rafts[1].plain", 0, binary.AppendVarint(nil, 901)}}, "value"},
	{"a directory's number again, a fault below a later one", "trees.dirs", []change{{"dirs[0].of[0].of[1].no", 0, []byte{10}}, {"dirs[0].of[1].by", 0, []byte{0x80, 0}}}, "keyRepeat"},
}

// CODEGEN.md §8a.12 CBR-02, CBR-08, BINARY.md §4.8, §6.3 (ADR-0031 GEN-C-BINCOLL; rulings L5, N3): of two faults of a collection the reader gives the one binwire does, at its offset: a repeat among the keys read before one that fails, a key's own rules before its repeat, the repeats before the count's refinement; literals of a union by their wire text, a set of 600 members as integers; and in a recursive type, a repeat at an outer level after the levels below it were read.
func TestCBinReadTies(t *testing.T) {
	t.Parallel()
	judgedAs(t, collTies)
}

// CODEGEN.md §8a.12 CBR-08: what a file needs of the scratch is 4 bytes for each key held at once: a map's until its repeats are judged, a keyed list's while its elements are read, none of an enum of at most 512 members or of a file of no repeated key.
func TestCBinReadNeeds(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	want := map[string]int{
		"sorts.bigs":  3 * wordBytes, // by's three keys, then sized's two
		"vec.misc":    2 * wordBytes, // sub's two; weights' are an enum's
		"sorts.maps":  4 * wordBytes, // byName's and byWord's four
		"trees.trees": 3 * levelStated(t, b, b.file(t, "trees.trees")),
		"knots.sets":  2 * wordBytes, // by513's two: 512 members are a set on the stack
		"knots.fews":  0,
	}
	var asks []asked
	for name := range want { //canon:unordered each file checked alone
		asks = append(asks, b.file(t, name))
	}
	for i, need := range needs(t, asks) {
		if name := asks[i].name; need != want[name] {
			t.Errorf("%s needs %d bytes of scratch, want %d", name, need, want[name])
		}
	}
}

// charge is a charge of the scratch: the item it is made at, and the levels and the keys then held with it.
type charge struct {
	path         string
	levels, keys int
}

// scratchCharges are the first charges of a file's scratch up to its peak, in the order they are made: a keyed list's keys once each element is read, a map's once each key is, a level at the first byte of its value.
var scratchCharges = map[string][]charge{
	"sorts.lists": {{"lists[0].parts[0]", 0, 1}, {"lists[0].parts[1]", 0, 2}, {"lists[0].steps[2]", 0, 3}},
	"knots.sets":  {{"sets[0].by513{key}", 0, 1}, {"sets[0].by513{key} 1", 0, 2}},
	"knots.rafts": {
		{"rafts[0]", 1, 0}, {"rafts[0].crews[0]", 2, 0}, {"rafts[0].crews[1]", 2, 1}, {"rafts[0].crews[2]", 2, 2}, {"rafts[0].crews[2].raft", 3, 2}, {"rafts[0].crews[2].raft.crews[0]", 4, 2},
	},
}

// CODEGEN.md §8a.12 CBR-08: a charge the scratch cannot hold is `scratch` at the key, at a keyed list's element, not its key, or at the first byte of the value that opens a level: at every size below a file's need, where the first charge past it is made.
func TestCBinReadShort(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	var asks []asked
	for _, name := range slices.Sorted(maps.Keys(scratchCharges)) {
		asks = append(asks, b.file(t, name))
	}
	for i, line := range scratchLines(t, asks, "short") {
		g := asks[i]
		level := levelStated(t, b, g)
		var want []int
		for _, c := range scratchCharges[g.name] {
			for held := c.levels*level + c.keys*wordBytes; len(want)*wordBytes < held; {
				want = append(want, firstOf(t, g, c.path))
			}
		}
		if line[0] != len(want)*wordBytes || !slices.Equal(line[1:], want) {
			t.Errorf("%s needs %d bytes of scratch and is refused at %v with less, want %d and %v", g.name, line[0], line[1:], len(want)*wordBytes, want)
		}
	}
}

// firstOf is the first byte of what path names in g's rows, of the second one so named when " 1" ends it.
func firstOf(t *testing.T, g asked, path string) int {
	t.Helper()
	path, again := strings.CutSuffix(path, " 1")
	for _, it := range rowItems(t, g) {
		rest, ok := strings.CutPrefix(it.path, path)
		if ok && (rest == "" || strings.ContainsAny(rest[:1], ".[{ ")) {
			if !again {
				return it.at
			}
			again = false
		}
	}
	t.Fatalf("%s holds no %s", g.name, path)
	return 0
}

// BINARY.md §11 (ADR-0031 GEN-C-BINCOLL): canon build writes Vector 6 for the fixture vec, which the C reader reads as canon decode does (TestCBinReadGood), a map, a literal union, a table field and an optional Duration.
func TestCBinReadVector6(t *testing.T) {
	t.Parallel()
	want, err := os.ReadFile(filepath.Join(vectorsDir, "vec.misc"+binExt))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dataProject(t).bins["vec.misc"], want) {
		t.Error("vec.misc is not Vector 6")
	}
}

// What a header declares: a function of the .gen.c, an inline one with its first parameter's type, its other parameters and its body, and the stamped name a body calls.
var (
	declared  = regexp.MustCompile(`(?m)^[a-z][\w ]*?\*?(\w+)\(.*\);$`)
	inlined   = regexp.MustCompile(`(?m)^static inline [\w ]+?\*?(\w+)\((?:const )?(\w+)(?: \*v)?(?:, ([^\n]*))?\) \{(?: (.*) \}$|\n((?s:.*?))^\})`)
	stampName = regexp.MustCompile(`(\w+)_(L[0-9a-f]{16})\(`)
	opened    = regexp.MustCompile(`static inline bool (\w+)_Open\(`)
)

// CODEGEN.md §8a.12 CBR-01 rules 1 and 4 (ADR-0031 GEN-C-BINCOLL): every function a data emit's header declares out of line carries a stamp, all of one value's the same; of a container's functions only Len and At of its rows and Len of a collection, which reads the handle alone, name none.
func TestCBinStamped(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	for _, name := range readNames {
		header := string(b.c[name+"/"+name+".gen.h"])
		for _, m := range declared.FindAllStringSubmatch(header, -1) {
			if !stampName.MatchString(m[1] + "(") {
				t.Errorf("%s declares %s, which carries no stamp", name, m[1])
			}
		}
		stamps := map[string]string{}
		for _, m := range opened.FindAllStringSubmatch(header, -1) {
			stamps[m[1]] = ""
		}
		if len(stamps) == 0 {
			t.Fatalf("%s opens no value", name)
		}
		for _, m := range inlined.FindAllStringSubmatch(header, -1) {
			if was, ok := stamps[m[2]]; ok {
				stamps[m[2]] = stamped(t, was, m)
			}
		}
	}
}

// stamped is the stamp of inline function m of a container whose functions met before carry was, "" for none: its own, or was for one that may name none.
func stamped(t *testing.T, was string, m []string) string {
	t.Helper()
	call := stampName.FindStringSubmatch(m[4] + m[5])
	if call == nil {
		word := strings.TrimPrefix(m[1], m[2])
		if plain := word == "_Len" && m[3] == "" || word == "_At" && m[3] == "uint32_t i" || strings.HasSuffix(word, "_Len") && (m[3] == "canon_list l" || m[3] == "canon_map m"); !plain {
			t.Errorf("%s names no stamp", m[1])
		}
		return was
	}
	if was != "" && was != call[2] {
		t.Errorf("%s carries %s, the value's others %s", m[1], call[2], was)
	}
	if want := strings.Replace(m[1], "_", "_d_", 1); call[1] != want {
		t.Errorf("%s calls %s, want %s", m[1], call[1], want)
	}
	return call[2]
}
