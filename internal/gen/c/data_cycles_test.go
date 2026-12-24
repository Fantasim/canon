package cgen_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// wrap is a value of a recursive type around another: the bytes before it and after it, how many levels lower the one inside is, and how many values of the types on its cycle it adds.
type wrap struct {
	before, after  string
	levels, values int
}

// tower is where a fixture's file holds a value of a recursive type, its level, the ways its type holds itself, and a value of it that holds none and how many levels below it its fields are; size is the bytes a level of its cycle takes in the scratch.
type tower struct {
	value, path   string
	level, fields int
	size          int
	wraps         []wrap
	inner         string
}

// The ways a tree, a directory, an expression, a part of a machine and a bough hold themselves (BINARY.md §4).
var (
	treeWraps = []wrap{{"\x00\x01", "", 2, 1}}
	dirWraps  = []wrap{
		{"\x00\x01\x00", "\x00\x00\x02", 2, 1},      // by: one key, ""
		{"\x00\x00\x01\x00\x01e", "\x00\x02", 2, 1}, // has: one entry, e
		{"\x00\x00\x00\x01", "\x02", 2, 1},          // of: one element
	}
	exprWraps = []wrap{
		{"\x02\x01", "", 1, 1},         // neg
		{"\x01\x00\x01", "", 2, 1},     // sum: one term
		{"\x03\x02\x02", "\x00", 2, 1}, // some: a pair, the first absent
		{"\x03\x00\x01\x00", "", 2, 1}, // some: one by num
	}
	partWraps = []wrap{
		{"\x01\x00\x00\x01\x01", "\x00\x00\x00\x00\x00\x02\x00\x00", 4, 2}, // made, its parts' first list
		{"\x01\x00\x01\x00", "\x00\x00\x00\x00\x00\x02\x00\x00", 2, 2},     // made, its first
	}
	boughWraps = []wrap{{"\x01\x01", "", 1, 1}, {"\x01\x02", "", 1, 1}}
)

// towers are the fixtures' recursive types, each through every link its cycles have, those of a package whose emit c is baked and of one whose is data in another's rows among them.
var towers = []tower{
	{"trees.trees", "trees[0].kids[1]", 3, 1, 12, treeWraps, "\x00\x00"},
	{"trees.chains", "chains[0].next", 2, 1, 12, []wrap{{"\x01\x02", "", 1, 1}}, "\x00\x02"},
	{"trees.backs", "backs[0].next", 2, 1, 12, []wrap{{"\x01", "\x00\x00", 1, 1}}, "\x02\x00\x00"},
	{"trees.dirs", "dirs[0].of[1]", 3, 1, 28, dirWraps, "\x00\x00\x00\x00\x02"},
	{"trees.teams", "teams[0].under[1]", 3, 1, 24, []wrap{{"\x01", "\x01\x00M\x02", 2, 1}}, "\x00\x00\x02"},
	{"trees.formulas", "formulas[1].spare", 2, 1, 16, exprWraps, "\x00\x02"},
	{"trees.least", "least.expr", 2, 1, 16, exprWraps, "\x00\x02"},
	{"trees.machines", "machines[0].first", 2, 1, 40, partWraps, "\x00\x00\x00"},
	{"trees.holders", "holders[0].tree", 2, 1, 12, treeWraps, "\x00\x00"},
	{"trees.guests", "guests[0].root", 2, 1, 8, []wrap{{"\x01\x02", "\x00", 1, 1}}, "\x00\x02\x00"},
	{"trees.guests", "guests[0].root.limbs[0]", 4, 0, 8, boughWraps, "\x00"},
	{"knots.rafts", "rafts[0].crews[2].raft", 4, 1, 16, []wrap{{"\x00\x01\x01\x00\x00", "", 3, 2}}, "\x00\x00"},
	{"knots.nodes", "nodes[0].next", 2, 1, 8, []wrap{{"\x01\x01", "", 1, 1}}, "\x00\x02"},
	{"groves.groves", "groves[0].tree", 2, 1, 12, treeWraps, "\x00\x00"},
	{"groves.groves", "groves[0].dir", 2, 1, 28, dirWraps, "\x00\x00\x00\x00\x02"},
}

// nested are g's files with w's nest at its place, as deep as the bound lets it be and one value deeper, and how many values of its cycle the first one's holds one in another.
func (w tower) nested(t *testing.T, g asked) (at, past []byte, values int) {
	t.Helper()
	var here []item
	for _, it := range rowItems(t, g) {
		if rest, ok := strings.CutPrefix(it.path, w.path); ok && (rest == "" || strings.ContainsAny(rest[:1], ".[{")) {
			here = append(here, it)
		}
	}
	if len(here) == 0 {
		t.Fatalf("%s holds no %s", g.name, w.path)
	}
	last, open, end := here[len(here)-1], "", ""
	put := func() []byte {
		return spliced(g.bytes, splice{here[0].at, last.at + last.n - here[0].at, []byte(open + w.inner + end)})
	}
	level := w.level + w.fields
	for i := 0; ; i++ {
		x := w.wraps[i%len(w.wraps)]
		if level += x.levels; level > binwire.MaxDepth {
			at = put()
		}
		open, end = open+x.before, x.after+end
		if at != nil {
			return at, put(), values
		}
		values += x.values
	}
}

// CODEGEN.md §8a.12 CBR-07, CBR-08, BINARY.md §6.3, §7 (ADR-0031 GEN-C-BINCOLL): each recursive type nested 512 levels, through a list, a keyed list, a map, a table field, an optional field and a variant's cases, is read whole, its levels in the scratch, each of the size its header states, and every level through ReadRec, ReadAt and Next as binwire dumps it; one more is `depth` at that value's first byte. An open's functions call none in a cycle, so its stack is the figure stated (TestCBinStack).
func TestCBinReadLevels(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	var asks []asked
	var least, most []int
	for _, w := range towers {
		g := b.file(t, w.value)
		at, past, values := w.nested(t, g)
		asks = append(asks, asked{w.path + " at 512 levels", g.p, g.v, at}, asked{w.path + " one deeper", g.p, g.v, past})
		n := levelStated(t, b, g)
		if n < w.size {
			t.Errorf("%s states %d bytes a level, one of %s takes %d", w.value, n, w.path, w.size)
		}
		least, most = append(least, values*w.size, values*w.size), append(most, binwire.MaxDepth*n+wordBytes*len(at), binwire.MaxDepth*n+wordBytes*len(past))
	}
	for i, r := range b.judged(t, sharedProgram(t), asks) {
		if want := []string{"", "depth"}[i%2]; variantOf(r) != want {
			t.Errorf("%s: refused %q, want %q: %s", asks[i].name, variantOf(r), want, r.Text())
		}
	}
	for i, need := range needs(t, asks) {
		if need < least[i] || need > most[i] {
			t.Errorf("%s needs %d bytes of scratch, want %d for its levels and at most %d", asks[i].name, need, least[i], most[i])
		}
	}
}

// CODEGEN.md §8a.12 CBR-08, BINARY.md §6.3: a level too many below a keyed list's later element, in a recursive type, is met after the elements before it were read: a repeat among those is `keyRepeat`, in place of `depth`, as it is where the levels fit.
func TestCBinRepeatDepth(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	i := slices.IndexFunc(towers, func(w tower) bool { return w.value == "knots.rafts" })
	g := b.file(t, towers[i].value)
	at, past, _ := towers[i].nested(t, g)
	name := firstOf(t, g, "rafts[0].crews[1].name") // before the nest, so at the same place in each file
	var asks []asked
	for _, file := range [][]byte{at, past} {
		again := bytes.Clone(file)
		again[name+1] = 'a'
		asks = append(asks, asked{"a name again", g.p, g.v, bindiff.Reseal(again)}, asked{"no name again", g.p, g.v, file})
	}
	for i, r := range b.judged(t, sharedProgram(t), asks) {
		if want := []string{"keyRepeat", "", "keyRepeat", "depth"}[i]; variantOf(r) != want {
			t.Errorf("file %d, %s: refused %q, want %q", i, asks[i].name, variantOf(r), want)
		}
	}
}

// scratchStated is the bytes of a level a value's open says its scratch holds (CBR-08).
var scratchStated = regexp.MustCompile(`: (\w+)_ScratchSize says how many a file needs, never more than 4 for each of its bytes and (\d+) for each of the 512 levels`)

// levelStated is what the header of a's value says a level takes, 0 when it says none does.
func levelStated(t *testing.T, b *dataBuild, a asked) int {
	t.Helper()
	name := a.p.Name + "_" + strings.ToUpper(a.v.Name[:1]) + a.v.Name[1:]
	for _, m := range scratchStated.FindAllStringSubmatch(string(b.c[a.p.Name+"/"+a.p.Name+".gen.h"]), -1) {
		if m[1] == name {
			n, err := strconv.Atoi(m[2])
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
	}
	return 0
}

// needs are the bytes of scratch the open of each of asks needs, as ScratchSize says, which the program checks (testdata/drivers/data_scratch.c.txt).
func needs(t *testing.T, asks []asked) []int {
	t.Helper()
	out := make([]int, 0, len(asks))
	for _, line := range scratchLines(t, asks, "needs") {
		out = append(out, line[0])
	}
	return out
}

// scratchLines are the numbers the program prints of each of asks, given mode.
func scratchLines(t *testing.T, asks []asked, mode string) [][]int {
	t.Helper()
	var pack, in bytes.Buffer
	path := filepath.Join(t.TempDir(), "pack"+binExt)
	for _, a := range asks {
		in.WriteString(a.p.Name + "." + a.v.Name + " " + path + "#" + strconv.Itoa(pack.Len()) + "," + strconv.Itoa(len(a.bytes)) + "\n")
		pack.Write(a.bytes)
	}
	if err := os.WriteFile(path, pack.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(sharedProgram(t), mode)
	cmd.Stdin = &in
	text, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	var out [][]int
	for l := range strings.Lines(string(text)) {
		var line []int
		for _, f := range strings.Fields(l) {
			n, err := strconv.Atoi(f)
			if err != nil {
				t.Fatal(err)
			}
			line = append(line, n)
		}
		out = append(out, line)
	}
	if len(out) != len(asks) {
		t.Fatalf("%d lines of %d files", len(out), len(asks))
	}
	return out
}
