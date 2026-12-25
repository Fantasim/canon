package cgen_test

import (
	"encoding/binary"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// How many mutants of the long table are read, and how far apart its changed bytes are, in its head and in its rows: primes, so that they meet every field.
const (
	shapeMutants = 40
	headStep     = 199
	rowStep      = 3001
)

// vectorsDir holds BINARY.md §11's files, and hostile files of them, as binwire's tests write them.
const vectorsDir = "../../binwire/testdata/vectors"

// refused is a file the readers must judge as want says: a variant, "" for a file they accept.
type refused struct {
	name, value string
	cuts        []change
	want        string
}

// change is one change to a file's rows: the nth item (from 0) of a path, replaced by put.
type change struct {
	path string
	nth  int
	put  []byte
}

// file is the data file of value, `<package>.<value>`.
func (b *dataBuild) file(t *testing.T, value string) asked {
	t.Helper()
	name, v, _ := strings.Cut(value, ".")
	p := b.pkg(t, name)
	return asked{value, p, valueOf(t, p, v), b.bins[value]}
}

// changed is g's file with cuts made.
func changed(t *testing.T, g asked, cuts []change) []byte {
	t.Helper()
	items := rowItems(t, g)
	var out []splice
	for _, c := range cuts {
		n := c.nth
		i := slices.IndexFunc(items, func(it item) bool {
			if it.path == c.path {
				n--
			}
			return n < 0
		})
		if i < 0 {
			t.Fatalf("%s has no item %d at %s", g.name, c.nth, c.path)
		}
		out = append(out, splice{items[i].at, items[i].n, c.put})
	}
	slices.SortFunc(out, func(a, b splice) int { return b.at - a.at })
	return spliced(g.bytes, out...)
}

// judgedAs fails each case whose verdict, the C reader's and binwire's both, is not its want.
func judgedAs(t *testing.T, cases []refused) {
	t.Helper()
	b := dataProject(t)
	asks := make([]asked, 0, len(cases))
	for _, c := range cases {
		g := b.file(t, c.value)
		asks = append(asks, asked{c.name, g.p, g.v, changed(t, g, c.cuts)})
	}
	for i, r := range b.judged(t, sharedProgram(t), asks) {
		if got := variantOf(r); got != cases[i].want {
			t.Errorf("%s: %q, want %q: %s", cases[i].name, got, cases[i].want, r.Text())
		}
	}
}

// variantOf is the variant r is refused with, "" when it is accepted.
func variantOf(r verdict) string {
	if r.refusal == nil {
		return ""
	}
	return r.refusal.Variant
}

// text is a String's bytes on the wire.
func text(s string) []byte { return append([]byte{byte(len(s))}, s...) }

// CODEGEN.md §8a.12 CBR-02, CBR-04, BINARY.md §5.5, §6.1, §6.3, §11 (ADR-0031 §9.2 TestCBinReadCoded): the reader reads Vectors 8 and 9 and a keyed list of coded refs as binwire does, their hostile files too (`noRow`, `codeField`, `keyCode`, `intRange` before `unknownValue`); rows and codes in an order that is not the id's are found by Find, Get, GetId and Key.
func TestCBinReadCoded(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	want := map[string]string{
		"streams.noRow.dropRow": "noRow", "streams.codeField.set": "codeField",
		"awards.keyCode.keyFree": "keyCode", "awards.keyField.set": "keyField", "awards.keyTwice.keyDup": "keyTwice",
	}
	var asks []asked
	for _, value := range []string{"badges", "streams", "awards"} {
		asks = append(asks, codedVectors(t, b.file(t, "coded."+value))...)
	}
	streams := b.file(t, "coded.streams")
	streams.name = "turned"
	streams.bytes = edited(t, "coded/coded.canon", "  main { index: 0 }\n  side { index: 5 }\n", "  side { index: 5 }\n  main { index: 0 }\n").bins["coded.streams"]
	asks = append(asks, streams)
	for i, r := range b.judged(t, sharedProgram(t), asks) {
		name := strings.TrimSuffix(asks[i].name, binExt)
		if variant, ok := want[name]; ok && variantOf(r) != variant {
			t.Errorf("%s is refused %q, want %q", name, variantOf(r), variant)
		}
		delete(want, name)
		if name == streams.name && !r.OK {
			t.Errorf("the entries in another order: %s", r.Text())
		}
	}
	if len(want) > 0 {
		t.Errorf("no hostile file of %v", slices.Sorted(maps.Keys(want)))
	}
	judgedAs(t, []refused{
		{"a coded ref no entry has", "coded.rewards", []change{{"rewards[0].badge", 0, []byte{4}}}, "unknownValue"},
		{"a coded ref past UInt16", "coded.rewards", []change{{"rewards[0].badge", 0, binary.AppendUvarint(nil, 70000)}}, "intRange"},
		{"a coded ref of a retired entry", "coded.rewards", []change{{"rewards[0].badge", 0, []byte{3}}}, ""},
		{"a signed coded ref below its type", "refs.nodes", []change{{"nodes[0].relic", 0, binary.AppendVarint(nil, -40000)}}, "intRange"},
		{"a signed coded ref no entry has", "refs.nodes", []change{{"nodes[0].relic", 0, binary.AppendVarint(nil, 2)}}, "unknownValue"},
	})
}

// codedVectors are the hostile files of g's vector, which g is byte for byte.
func codedVectors(t *testing.T, g asked) []asked {
	t.Helper()
	vector, err := os.ReadFile(filepath.Join(vectorsDir, g.name+binExt))
	if err != nil {
		t.Fatal(err)
	}
	if string(vector) != string(g.bytes) {
		t.Errorf("%s is not its vector", g.name)
	}
	files, err := filepath.Glob(filepath.Join(vectorsDir, "hostile", g.name+".*"+binExt))
	if err != nil {
		t.Fatal(err)
	}
	var out []asked
	for _, f := range files {
		file, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, asked{strings.TrimPrefix(filepath.Base(f), "coded."), g.p, g.v, file})
	}
	return out
}

// CODEGEN.md §8a.12 CBR-02, BINARY.md §4.11 (BIN-12), §6.3 (ADR-0031 §9.2 TestCBinReadDepTag): a tag that is not its discriminant's member is `armMismatch` in the record, one record down and two; behind a ref it is read as it stands; a tag of an arm that holds nothing is `case`'s; the source holds no table from a key to a branch.
func TestCBinReadDepTag(t *testing.T) {
	t.Parallel()
	judgedAs(t, []refused{
		{"another member's tag", "deps.near", []change{{"near[0].v", 0, []byte{1}}, {"near[0].v", 1, text("ab")}}, "armMismatch"},
		{"another member's tag of the same arm type", "deps.near", []change{{"near[0].s", 0, []byte{1}}}, "armMismatch"},
		{"a Bool's other tag", "deps.near", []change{{"near[0].f", 0, []byte{1}}, {"near[0].f", 1, []byte{4}}}, "armMismatch"},
		{"another tag, one record down", "deps.down", []change{{"down[0].v", 0, []byte{1}}, {"down[0].v", 1, text("ab")}}, "armMismatch"},
		{"another tag, two records down", "deps.down", []change{{"down[1].w", 0, []byte{1}}, {"down[1].w", 1, text("ab")}}, "armMismatch"},
		{"another tag, behind a ref", "deps.behind", []change{{"behind[0].v", 0, []byte{1}}, {"behind[0].v", 1, text("ab")}}, ""},
		{"a tag of nothing, behind a ref", "deps.behind", []change{{"behind[0].v", 0, []byte{2}}, {"behind[0].v", 1, nil}}, "arm"},
	})
	b := dataProject(t)
	held := regexp.MustCompile("(?m)^static const (?:struct \\{|[a-z0-9_ ]+ (\\w+)\\[)")
	for _, m := range held.FindAllStringSubmatch(string(b.c["deps/deps.gen.c"]), -1) {
		if m[1] != "" && !strings.Contains(m[1], "_L") { // a type block's array carries its stamp
			t.Errorf("deps.gen.c holds the table %s", m[1])
		}
	}
}

// CODEGEN.md §8a.12 CBR-02, CBR-04 (ADR-0031 §9.2 TestCBinReadDefines): a key its define table lacks is `unknownValue` in a field's own ref, an optional one, a nested record's and a dependent arm; in a literal union it is accepted, and the view holds the key alone. Each `<f>Value` and `<arm>Value` the driver reads is the define table's, 0 beside an absent ref and beside another arm.
func TestCBinReadDefines(t *testing.T) {
	t.Parallel()
	other := text("C_OTHER")
	judgedAs(t, []refused{
		{"a field's own", "refs.nodes", []change{{"nodes[0].code", 0, other}}, "unknownValue"},
		{"an optional field's", "refs.nodes", []change{{"nodes[0].spare", 0, other}}, "unknownValue"},
		{"a nested record's", "refs.nodes", []change{{"nodes[0].link.code", 0, other}}, "unknownValue"},
		{"an arm's", "refs.nodes", []change{{"nodes[0].arm", 1, other}}, "unknownValue"},
		{"a literal union's", "refs.nodes", []change{{"nodes[0].link.word", 1, other}}, ""},
		{"another key of the table", "refs.nodes", []change{{"nodes[0].code", 0, text("C_NEG")}, {"nodes[0].arm", 1, text("C_BIG")}, {"nodes[0].spare", 0, text("C_TWO")}}, ""},
	})
}

// CODEGEN.md §5.8, §8a.12 CBR-13, DECISIONS 781 (3): a reader holds the define tables the refs of the values its emit selects reach, each once: none, and nothing that searches one, when they reach none of its package's, one of the two when they reach that one. Each compiles without a warning on every reference row.
func TestCBinDefineTables(t *testing.T) {
	t.Parallel()
	const (
		emit  = "emit c { out: \"@out/c/refs\", mode: data }"
		aside = "local let few = load.defines(\"codes.h\", prefix: \"C_T\")\n\n/// A ref into another define table.\nrecord Aside {\n  /// A define.\n  code: ref few\n}\n\n/// One.\nlet aside: Aside = { code: C_TWO }\n\n"
	)
	table := regexp.MustCompile(`(?m)^\} \w+Defines = \{$`)
	for _, c := range []struct {
		values string
		tables int
	}{{"posts", 0}, {"nodes", 1}, {"aside", 1}, {"nodes, aside", 2}} {
		t.Run(c.values, func(t *testing.T) {
			t.Parallel()
			b, dir := edited(t, "refs/refs.canon", emit, aside+strings.Replace(emit, "mode", "values: ["+c.values+"], mode", 1)), t.TempDir()
			src := string(b.c["refs/refs.gen.c"])
			if n := len(table.FindAllString(src, -1)); n != c.tables || strings.Contains(src, "refs_d_define(") != (c.tables > 0) {
				t.Errorf("an emit of %s writes %d define tables, want %d with their search and none without one", c.values, n, c.tables)
			}
			writeInto(t, dir, b.c)
			for i, row := range cc.ReaderRows(t) {
				unit := fmt.Sprintf("refs/%d.c", i)
				writeInto(t, dir, map[string][]byte{unit: []byte("#include \"refs.gen.c\"\n")})
				cc.Object(t, dir, row, unit, "-O2")
			}
		})
	}
}

// ties are pairs of faults one item or one row can hold both of, in BINARY.md §6.3's order: the file of both, refused with the first.
var ties = []refused{
	{"a bit past the area, a value without its presence", "plain.full", []change{{"full", 0, []byte{0x01, 0x80}}}, "bitSet"},
	{"a value without its presence, a later bad string", "plain.full", []change{{"full", 0, []byte{0xfe, 0x1f}}, {"full.s", 0, []byte{1, 0xff}}}, "absentBit"},
	{"a value without its presence, a Never's presence", "forms.items", []change{{"items[0]", 0, []byte{0xbf, 0x02}}}, "absentBit"},
	{"a base past its bound that is a literal", "forms.unions", []change{{"unions[1].ur", 1, text("none")}}, "byteLength"},
	{"a padded integer past its bound", "plain.bounds", []change{{"bounds[0].above", 0, []byte{0x96, 0}}}, "varintPadded"},
	{"an eleventh byte, padded", "plain.kinds", []change{{"kinds[0].i", 0, []byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0}}}, "varintLong"},
	{"past its type, past its bound", "plain.bounds", []change{{"bounds[0].mid", 0, binary.AppendVarint(nil, 40000)}}, "intRange"},
	{"past its bound", "plain.bounds", []change{{"bounds[0].mid", 0, binary.AppendVarint(nil, 300)}}, "value"},
	{"past its bound, a later type's range", "plain.bounds", []change{{"bounds[0].above", 0, binary.AppendVarint(nil, 11)}, {"bounds[0].small", 0, binary.AppendUvarint(nil, 256)}}, "value"},
	{"no UTF-8, too long", "plain.bounds", []change{{"bounds[0].short", 0, text("12345678\xff")}}, "utf8"},
	{"too long", "plain.bounds", []change{{"bounds[0].short", 0, text("123456789")}}, "byteLength"},
	{"no number, past its bound", "plain.bounds", []change{{"bounds[0].unit", 0, binary.LittleEndian.AppendUint64(nil, 0x7ff8000000000001)}}, "float"},
	{"the key's own bound before the head's key", "plain.bounds", []change{{"bounds[0].both", 0, binary.AppendVarint(nil, 121)}}, "value"},
	{"a field that is not the head's key, a later row's end", "plain.bounds", []change{{"bounds[0].both", 0, binary.AppendVarint(nil, 2)}, {"bounds[1].some", 0, []byte{9, 'y', 'z'}}}, "keyField"},
	{"a row past its end, its key not the head's", "plain.bounds", []change{{"bounds[0].both", 0, binary.AppendVarint(nil, 2)}, {"bounds[0].some", 0, []byte{1, 'x', 0}}}, "rowLength"},
	{"a tag past its discriminant's type, a bad arm", "deps.near", []change{{"near[0].v", 0, []byte{3}}, {"near[0].v", 1, []byte{0x80, 0}}}, "arm"},
	{"another member's tag, a later field's range", "deps.near", []change{{"near[0].s", 0, []byte{1}}, {"near[0].d", 1, []byte{3}}}, "member"},
	{"two arms of other members", "deps.near", []change{{"near[0].s", 0, []byte{1}}, {"near[0].f", 0, []byte{1}}, {"near[0].f", 1, []byte{4}}}, "armMismatch"},
	{"another member's tag, a byte past the row", "deps.near", []change{{"near[1].d", 0, []byte{0}}, {"near[1].d", 1, []byte{1, 0}}}, "armMismatch"},
	{"a ref of no entry, a later one", "refs.nodes", []change{{"nodes[0].next", 0, text("z")}, {"nodes[0].beast", 0, text("wulf")}}, "noEntry"},
	{"a code field that is not its key's, a later row", "refs.posts", []change{{"posts[0].code", 0, binary.AppendVarint(nil, 5)}, {"posts[1].name", 0, []byte{1, 0xff}}}, "codeField"},
}

// CODEGEN.md §8a.12 CBR-02, BINARY.md §6.3 (ADR-0031 §9.2 TestCBinReadOrder): of two faults of a row, or of two rows, the one the order meets first is the refusal: the ties, then every pair of refusals two items of one value can hold, each judged as binwire judges it and with one of its two variants, the earlier one's unless it is a rule of the row's end.
func TestCBinReadOrder(t *testing.T) {
	t.Parallel()
	judgedAs(t, ties)
	b := dataProject(t)
	var asks []asked
	var both [][2]string
	for _, g := range b.good(t, dataNames...) {
		files, variants := faultPairs(g, rowFaults(t, b, g))
		asks, both = append(asks, files...), append(both, variants...)
	}
	met := map[[2]string]bool{}
	for i, r := range b.judged(t, sharedProgram(t), asks) {
		got := variantOf(r)
		if got == both[i][0] && got != both[i][1] {
			met[both[i]] = true
		}
	}
	t.Logf("%d files of two faults, %d pairs of variants the earlier of which is the refusal", len(asks), len(met))
	for _, p := range [][2]string{{"absentBit", "utf8"}, {"value", "intRange"}, {"keyField", "truncated"}, {"utf8", "armMismatch"}, {"codeField", "utf8"}, {"unknownValue", "noEntry"}} {
		if !met[p] {
			t.Errorf("no file ties %s before %s", p[0], p[1])
		}
	}
}

// rowFault is one item replaced, and what binwire refuses the file with.
type rowFault struct {
	splice
	variant string
}

// faultPairs are the files of g with two of faults at two places, and the variants of the two, the earlier place's first.
func faultPairs(g asked, faults []rowFault) (files []asked, variants [][2]string) {
	for i, x := range faults {
		for _, y := range faults[i+1:] {
			if x.at == y.at {
				continue
			}
			files = append(files, asked{fmt.Sprintf("%s: %s at %#x, %s at %#x", g.name, x.variant, x.at, y.variant, y.at), g.p, g.v, spliced(g.bytes, y.splice, x.splice)})
			variants = append(variants, [2]string{x.variant, y.variant})
		}
	}
	return files, variants
}

// rowFaults are one replaced item per variant and field of g's rows, in the order of their places.
func rowFaults(t *testing.T, b *dataBuild, g asked) []rowFault {
	t.Helper()
	held, seen := heldBy(b.pkgs, g.p), map[string]bool{}
	var out []rowFault
	for _, it := range rowItems(t, g) {
		for _, put := range swapsOf(it) {
			cut := splice{it.at, it.n, put}
			r := refusalOf(asked{g.name, g.p, g.v, spliced(g.bytes, cut)}, held)
			if r == nil {
				continue
			}
			row := strings.Count(it.path[:strings.IndexAny(it.path+"]", "]")], "0") // row 0, or another
			if key := fmt.Sprint(r.Variant, row); !seen[key] {
				seen[key] = true
				out = append(out, rowFault{cut, r.Variant})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b rowFault) int { return a.at - b.at })
	return out
}

// laterFaults are g's files, a table of three chunks, with a row end of the second or the third one below the one before it, the last one short of the chunk, or a byte of padding set there, and the variant each is refused with.
func laterFaults(t *testing.T, g asked) (files []asked, variants []string) {
	t.Helper()
	dir := align8(schemaText + int(binary.LittleEndian.Uint16(g.bytes[schemaAt:])))
	second, third := word32(g.bytes, dir), word32(g.bytes, dir+keyBytes)
	add := func(name, variant string, at int, put ...byte) {
		file := slices.Clone(g.bytes)
		copy(file[at:], put)
		files, variants = append(files, asked{name, g.p, g.v, bindiff.Reseal(file)}), append(variants, variant)
	}
	for c, chunk := range []struct{ at, rows, end int }{{second, binwire.ChunkRows, third}, {third, rowCount(g.bytes) - 2*binwire.ChunkRows, len(g.bytes)}} {
		end := func(row int) int { return chunk.at + wordBytes*row }
		word := func(x int) []byte { return binary.LittleEndian.AppendUint32(nil, uint32(x)) }
		name, last := fmt.Sprintf(" in chunk %d", c+1), end(chunk.rows-1)
		add("a row end below one before"+name, "rowEnd", end(5), word(word32(g.bytes, end(3)))...)
		add("a row end of 0"+name, "rowEnd", end(4), word(0)...)
		add("the last row end two words low"+name, "chunkLength", last, word(word32(g.bytes, last)-wordAlign)...)
		if end(chunk.rows)+word32(g.bytes, last) == chunk.end {
			t.Fatalf("no padding%s", name)
		}
		add("a byte of padding set"+name, "padding", chunk.end-1, 1)
	}
	return files, variants
}

// CODEGEN.md §8a.12 CBR-02, CBR-04, §2.11, BINARY.md §5.4, §6.2 (DECISIONS 435; ADR-0031 §9.2 TestCBinReadShape): a table of a hundred fields and three chunks reads as binwire dumps it, each key found at its row; mutants of it, files with a byte changed all along its head and chunks, and those whose second or third chunk lies about its rows, are refused as binwire refuses them; its checks are cut into parts no longer than the bound.
func TestCBinReadShape(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	g := b.file(t, shapeName+".items")
	asks := []asked{g}
	for i, m := range bindiff.Mutants(g.bytes, shapeMutants) {
		asks = append(asks, asked{fmt.Sprintf("mutant %d", i), g.p, g.v, m.File})
	}
	head := word32(g.bytes, headSizeAt)
	step := headStep
	for at := 0; at < len(g.bytes); at += step {
		if at >= head {
			step = rowStep
		}
		file := slices.Clone(g.bytes)
		file[at]++
		asks = append(asks, asked{fmt.Sprintf("byte %d and one", at), g.p, g.v, bindiff.Reseal(file)})
	}
	later, variants := laterFaults(t, g)
	for i, a := range later {
		if r := refusalOf(a, heldBy(b.pkgs, g.p)); r == nil || r.Variant != variants[i] {
			t.Errorf("binwire says %v of %s, want %s", r, a.name, variants[i])
		}
	}
	got := b.judged(t, sharedProgram(t), append(asks, later...))
	if !got[0].OK {
		t.Fatalf("the table is refused: %s", got[0].Text())
	}
	longest(t, string(b.c[shapeName+"/"+shapeName+".gen.c"]), ir.PartLines)
	if !strings.Contains(string(b.c[shapeName+"/"+shapeName+".gen.c"]), "judge_shape_Item_2(") {
		t.Error("the row's checks are in one part")
	}
}

// longest fails each function of src longer than most lines.
func longest(t *testing.T, src string, most int) {
	t.Helper()
	for _, m := range cFunction.FindAllStringSubmatch(src, -1) {
		if n := strings.Count(m[2]+m[3], "\n"); n > most {
			t.Errorf("%s holds %d lines, past %d", m[1], n, most)
		}
	}
}

var cutProgram memo.Memo[string]

// CODEGEN.md §2.11, DECISIONS 435: every reader of the fixtures cut into the shortest parts reads what the uncut ones read and refuses what they refuse, the words, places and first bytes its parts share included.
func TestCBinParts(t *testing.T) {
	t.Parallel()
	const shortest = 12
	b := dataProject(t)
	prog := cutProgram.Get(t, "the data program in parts", func() string {
		cut := &dataBuild{pkgs: b.pkgs, c: maps.Clone(b.c)}
		for _, s := range dataSubjects(t) {
			files, err := cgen.GenerateCut(s.p, s.e, shortest)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range files {
				cut.c[s.p.Name+"/"+f.Path] = f.Content
			}
		}
		if n := strings.Count(string(cut.c["deps/deps.gen.c"]), "judge_deps_Near_"); n < 2*3 {
			t.Errorf("deps.Near's checks are called and written %d times, want three parts and more", n)
		}
		files, sources := cut.driver(t, dataNames)
		return cProgram{filepath.Join(kept, "cut"), sanitized, files, sources}.linked(t)
	})
	goods := b.good(t, dataNames...)
	b.judged(t, prog, slices.Concat(goods, turns(t, goods), swaps(t, goods, 0)))
}
