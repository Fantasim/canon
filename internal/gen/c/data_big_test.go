package cgen_test

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// The packages too long for a golden, which the tests write and build: wide, a record of many fields with long names; deep, records each holding the one below twice; nest, records whose checks are cut, one in another, and chains of short ones; flat, a record of many lists; maps, a record of many maps; arms, values of a dependent type of many define arms; knot, a recursive record of many fields of one dependent type; lists, a list of lists many levels deep.
const (
	wideName, deepName, nestName, armsName = "wide", "deep", "nest", "arms"
	knotName, knotFields                   = "knot", 17
	wideFields, deepLevels                 = 320, 7
	nestLevels, nestTimes                  = 3, 11
	chainLinks, manyArms                   = 17, 36
	listsName, listsLevels                 = "lists", 64
	flatName, flatLists                    = "flat", 95
	mapsName, mapsFields                   = "maps", 300
	// deepLines bounds deep's source, in which each level is written once, and listsLines lists', whose accessors each step over a few levels.
	deepLines, listsLines = 2000, 8000
	// wideField names a field of wide: with these, the texts of its refusals pass the 65,535 bytes an offset of 16 bits reaches.
	wideField = "field%dWithANameSoLongThatTheTextsOfTheRefusalsOfAFewHundredSuchFieldsPassWhatAnOffsetOfSixteenBitsReaches" +
		"AndThenSomeMoreOfItSinceTheFewerFieldsARecordHasTheSoonerItIsCompiledOnEachOfTheRowsThatThisTestCompilesItOn"
	bits16Max = math.MaxUint16
)

// bigNames are those packages, in name order.
var bigNames = []string{deepName, nestName, wideName}

var bigBuilt memo.Memo[*dataBuild]

// bigProject is their build, made once per run.
func bigProject(t *testing.T) *dataBuild {
	t.Helper()
	return bigBuilt.Get(t, "the long packages' build", func() *dataBuild {
		dir := t.TempDir()
		own, err := os.ReadFile(filepath.Join(fixture.Project(t, dataDir), "own", "own.canon"))
		if err != nil {
			t.Fatal(err)
		}
		writeInto(t, dir, map[string][]byte{
			"project.canon": []byte(fmt.Sprintf(oneProject, "big")), "own/own.canon": own,
			"wide/wide.canon": []byte(emitting(wideName, widePackage())), "deep/deep.canon": []byte(emitting(deepName, doubledPackage())),
			"nest/nest.canon": []byte(emitting(nestName, nestPackage())), "flat/flat.canon": []byte(emitting(flatName, flatPackage())),
			"maps/maps.canon": []byte(emitting(mapsName, mapsPackage())),
			"arms/arms.canon": []byte(emitting(armsName, armsPackage())), "arms/codes.h": []byte("#define A_ONE 1\n"),
			"knot/knot.canon": []byte(emitting(knotName, knotPackage())), "lists/lists.canon": []byte(emitting(listsName, listsPackage())),
		})
		return built(t, dir)
	})
}

// declares starts a declaration or a field, which a doc comment goes before; a value's fields are indented further.
var declares = regexp.MustCompile("(?m)^(?:(?:record|enum|type|variant|let) |(?:  |    )\\w+: )")

// emitting is package name, its declarations, each documented, and its data emits.
func emitting(name, body string) string {
	body = declares.ReplaceAllString(body, "/// D.\n$0")
	return "/// D.\n" + fmt.Sprintf("package %[1]s\n\n%[2]s\nemit c { out: \"@out/c/%[1]s\", mode: data }\nemit bin { out: \"@out/bin/%[1]s\" }\n", name, body)
}

// listsPackage is a record of a list of listsLevels levels.
func listsPackage() string {
	return "record Row {\n  ns: " + strings.Repeat("[", listsLevels) + "Int" + strings.Repeat("]", listsLevels) + "\n}\n\nlet row: Row = { ns: [] }\n"
}

// mapsPackage is a record of mapsFields maps, in a list, whose fill is cut into parts, each declaring the count its steps read into once.
func mapsPackage() string {
	var fields strings.Builder
	for i := range mapsFields {
		fmt.Fprintf(&fields, "  m%d: {String: Int}\n", i)
	}
	return holdingMany(fields.String())
}

// holdingMany is record Many of fields, in a list in values of two records unlike each other (gcc folds two equal checks into one), each twice: a class held once would be written inside its caller, and so not measured.
func holdingMany(fields string) string {
	return "record Many {\n" + fields + "}\n\nrecord Lot {\n  all: [Many]\n}\n\nrecord Heap {\n  n: Int\n  all: [Many]\n}\n\nlet lot: Lot = { all: [] }\n\nlet again: Lot = { all: [] }\n\nlet heap: Heap = { n: 1, all: [] }\n\nlet pile: Heap = { n: 2, all: [] }\n"
}

// flatPackage is a record of flatLists lists, itself in a list, whose ReadAt and Next share the fill of its view, which so stays a function.
func flatPackage() string {
	var fields strings.Builder
	for i := range flatLists {
		fmt.Fprintf(&fields, "  l%d: [Int]\n", i)
	}
	return holdingMany(fields.String())
}

// widePackage is a record of refined fields of four forms, in a value, and in one where it is absent.
func widePackage() string {
	types := []string{"Int(0..=%d)", "String(..=%d)", "UInt8(..=%d)?", "Float(0.0..=%d.0)"}
	values := []string{"%d", "\"%d\"", "%d", "%d.0"}
	var fields, row strings.Builder
	for i := range wideFields {
		form := i * len(types) / wideFields // each form's fields together: a long run of one width
		fmt.Fprintf(&fields, "  "+wideField+": "+types[form]+"\n", i, len(types)+i%len(types))
		fmt.Fprintf(&row, "      "+wideField+": "+values[form]+"\n", i, i%len(types))
	}
	return "record Big {\n" + fields.String() + "}\n\nrecord Holder {\n  n: Int\n  big: Big?\n  last: Int\n}\n\nlet big: Big = {\n" + row.String() + "}\n\nlet gone: Holder = { n: 1, last: 2 }\n"
}

// doubledPackage is a record of deepLevels levels, each holding the one below twice, one of them there.
func doubledPackage() string {
	var b strings.Builder
	b.WriteString("record D0 {\n  n: Int(1..=9)\n  s: String(..=3)?\n}\n")
	value := "{ n: 1 }"
	for i := 1; i <= deepLevels; i++ {
		fmt.Fprintf(&b, "\nrecord D%[1]d {\n  n: Int(1..=9)\n  l: D%[2]d?\n  m: D%[2]d?\n}\n", i, i-1)
		value = fmt.Sprintf("{ n: %d, m: %s }", i, value)
	}
	return b.String() + fmt.Sprintf("\nlet there: D%[1]d = %[2]s\n\nlet gone: D%[1]d = { n: 1 }\n", deepLevels, value)
}

// armsPackage is a record of a value, maybe, of a dependent type whose manyArms arms are define refs, each with its define's value beside it: that many zeros before the arm that holds, and when the value is absent.
func armsPackage() string {
	var members, arms strings.Builder
	for i := range manyArms {
		fmt.Fprintf(&members, " m%d,", i)
		fmt.Fprintf(&arms, "  m%d => ref codes\n", i)
	}
	return "local let codes = load.defines(\"codes.h\", prefix: \"A_\")\n\nenum Kind {" + strings.TrimSuffix(members.String(), ",") + " }\n\ntype Many(k: Kind) = match k {\n" + arms.String() +
		"}\n\nrecord Row {\n  k: Kind\n  maybe: Many(k)?\n}\n\nlet row: Row = { k: m0, maybe: A_ONE }\n"
}

// knotPackage is a record that holds itself and knotFields values of a dependent type, each of whose checks keeps words in the level for its note.
func knotPackage() string {
	var fields strings.Builder
	for i := range knotFields {
		fmt.Fprintf(&fields, "  of%d: Pick(kind)?\n", i)
	}
	return "enum Kind { num, text }\n\ntype Pick(k: Kind) = match k {\n  num => Int(0..=9)\n  text => String(..=5)\n}\n\nrecord Row {\n  kind: Kind\n" + fields.String() + "  next: Row?\n}\n\nlet row: Row = { kind: num }\n"
}

// The texts of nest: the types under its levels; the fields of one level, one of every construct whose checks take stack and none that keeps a word for a note, the dependent ones' discriminants behind a ref; those of one whose dependents keep words and look into records; and a value of each.
const (
	nestTypes = `import own

enum Kind { num, text }

type Pick(k: Kind) = match k {
  num => Int(0..=9)
  text => String(..=5)
}

type Plain(k: Kind) = Int(..=900)

record At {
  kind: Kind
  other: Kind?
}

let ats: table At = { a { kind: num } }

variant Act {
  idle
  hit {
    power: Int(1..=99)
    how: Kind
    of: Pick(how)?
  }
}
`
	levelFields = `  to%[1]d: ref ats
  n%[1]d: UInt16(..900)?
  f%[1]d: Float(0.0..=1.0)?
  part%[1]d: Float32(..0.5)?
  s%[1]d: String(2..=4)?
  lit%[1]d: (String | "none")?
  any%[1]d: (Kind | "any")?
  beast%[1]d: ref own.beasts?
  one%[1]d: (ref own.beasts | "one")?
  relic%[1]d: ref own.relics?
  of%[1]d: Pick(to%[1]d.kind)?
`
	notedFields = `  kind%[1]d: Kind
  opt%[1]d: Kind?
  of%[1]d: Pick(kind%[1]d)?
  plain%[1]d: Plain(opt%[1]d)?
  at%[1]d: At
  v%[1]d: Pick(at%[1]d.kind)?
  w%[1]d: Plain(at%[1]d.other)?
  act%[1]d: Act?
`
	linkFields = `  kind: Kind
  s: String(2..=4)?
  of: Pick(kind)?
  lit: (String | "none")?
  beast: (ref own.beasts | "one")?
  relic: ref own.relics?
`
	levelValue = "      to%[1]d: a\n"
)

// nestPackage is a value of nestLevels records, each of levelFields nestTimes over and holding the one below twice, first among its fields and last, the lowest of notedFields; and one of chainLinks records of linkFields, each holding the one below, and held by one more record beside it, so that no compiler writes one's checks inside another's.
func nestPackage() string {
	var b, fields, value, beside strings.Builder
	b.WriteString(nestTypes + "\nrecord N0 {\n")
	for i := range nestTimes {
		fmt.Fprintf(&b, notedFields, i)
		fmt.Fprintf(&fields, levelFields, i)
		fmt.Fprintf(&value, levelValue, i)
	}
	b.WriteString("}\n\nrecord C0 {\n" + linkFields + "}\n")
	for i := 1; i <= nestLevels; i++ {
		fmt.Fprintf(&b, "\nrecord N%[1]d {\n  first: N%[2]d?\n%[3]s  last: N%[2]d?\n}\n", i, i-1, fields.String())
	}
	for i := 1; i <= chainLinks; i++ {
		fmt.Fprintf(&b, "\nrecord C%d {\n%s  link: C%d?\n}\n", i, linkFields, i-1)
		fmt.Fprintf(&beside, "  c%[1]d: C%[1]d?\n", i-1)
	}
	fmt.Fprintf(&b, "\nrecord Beside {\n%s}\n", beside.String())
	return b.String() + fmt.Sprintf("\nlet nested: N%d = {\n%s}\n\nlet chained: C%d = { kind: num }\n\nlet beside: Beside = {}\n", nestLevels, value.String(), chainLinks)
}

// CODEGEN.md §2.11 (DECISIONS 435), §8a.6 CS-21, §8a.12 CBR-02, CBR-04: a record of hundreds of fields whose refusals' texts pass 65,535 bytes, and one of doubled levels, are read as binwire reads them and refused as it refuses them, at every item, a record that is absent all zero; no function of either's source is longer than the bound, and the zero of a record is written once; the accessors to a list of many levels each write the steps over a few.
func TestCBinReadLong(t *testing.T) {
	t.Parallel()
	b := bigProject(t)
	names := []string{deepName, wideName}
	files, sources := b.driver(t, names)
	sources = slices.DeleteFunc(sources, func(s string) bool { // nest and arms are no part of the program, and take longer to compile than the rest of it
		dir, _, in := strings.Cut(s, "/")
		return in && !slices.Contains(names, dir)
	})
	prog := cProgram{t.TempDir(), sanitized, files, sources}.linked(t)
	var asks []asked
	for _, g := range b.good(t, names...) {
		asks = append(append(asks, g), outsides(t, g)...)
	}
	refused := map[string]int{}
	for _, r := range b.judged(t, prog, asks) {
		refused[variantOf(r)]++
	}
	t.Log(refused)
	if n := refused["value"] + refused["byteLength"] + refused["intRange"]; n < wideFields {
		t.Errorf("refused %v, want every field of wide", refused)
	}
	for _, name := range names {
		src := string(b.c[name+"/"+name+".gen.c"])
		longest(t, src, ir.PartLines)
		t.Logf("%s: %d lines", name, strings.Count(src, "\n"))
		if n := strings.Count(src, " void "+name+"_d_zero_"+zeroed[name]+"("); n != 1 {
			t.Errorf("%s writes the zero of its record %d times, want once", name, n)
		}
	}
	if n := len(texts(string(b.c["wide/wide.gen.c"]))); n <= bits16Max {
		t.Errorf("wide's texts are %d bytes, want more than %d", n, bits16Max)
	}
	for i, name := range []string{deepName, listsName} {
		if n, most := strings.Count(string(b.c[name+"/"+name+".gen.c"]), "\n"), []int{deepLines, listsLines}[i]; n > most {
			t.Errorf("%s is %d lines, want at most %d: a level written once", name, n, most)
		}
	}
}

// zeroed are the records of the long packages that may be absent, whose zero is written once.
var zeroed = map[string]string{deepName: "deep_D0", wideName: "wide_Big"}

// texts are the strings of a source's text object.
func texts(src string) string {
	_, held, _ := strings.Cut(src, "_d_texts = {")
	held, _, _ = strings.Cut(held, "\n};")
	return held
}

// outsides are g's files with one item of its rows past what its field takes: a number, a text or a Float each form's bound refuses.
func outsides(t *testing.T, g asked) []asked {
	t.Helper()
	var out []asked
	for _, it := range rowItems(t, g) {
		put := binary.AppendVarint(nil, bits16Max)
		switch it.what[0] {
		case 's':
			put = append([]byte{wordAlign}, "12345678"...)
		case 'f':
			put = binary.LittleEndian.AppendUint64(nil, math.Float64bits(bits16Max))
		case 'b':
			continue
		}
		out = append(out, asked{g.name + " " + it.path, g.p, g.v, spliced(g.bytes, splice{it.at, it.n, put})})
	}
	return out
}
