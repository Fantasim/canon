package tsgen_test

import (
	"encoding/binary"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// binRefineSource is the project of binrefine; each $NAME is a bound or a literal of its state. The writer's bounds are wider than the reader's, and no schema holds a refinement (BINARY.md §2).
const binRefineSource = `/// A refinement narrowed after the data was built.
package p

/// A tone.
enum Tone { lo, hi }

/// An item.
record Item {
  name: String($NAME)
  level: Int($LEVEL)
}

/// An element.
record Elem {
  id: Int
  w: Int($LEVEL)
}

/// A holder of elements.
record Holder {
  items: [Elem] keyed by id
}

/// A stored result.
record Score {
  raw: Int
  export fn score(self) -> Int($SCORE) { return self.raw }
}

/// A lookup.
record Rank {
  raw: Int
  export fn rank(self, t: Tone) -> Int($RANK) { return match t { lo => self.raw, hi => 5 } }
}

/// A good record.
let ok: Item = { name: "abc", level: 1 }

/// A level outside its refinement.
let low: Item = { name: "abc", level: $LOW }

/// A name past its byte length.
let long: Item = { name: "$LONG", level: 1 }

/// Items by name, their count refined.
let many: [Item](..=$COUNT) keyed by name = [$ITEMS]

/// A stored result above, then below its bounds.
let scoreHi: Score = { raw: $HI }
let scoreLo: Score = { raw: $LO }

/// A lookup cell above, then below its bounds.
let rankHi: Rank = { raw: $HI }
let rankLo: Rank = { raw: $LO }

/// An element that fails its refinement and repeats a key.
let holder: Holder = { items: [{ id: 1, w: 1 }, { id: 2, w: 1 }, { id: 3, w: $LOW }] }

emit ts { out: "@features/p/p.ts", mode: data }
emit json { out: "@features/p/data/" }
emit bin { out: "@features/p/data/" }
`

// binRefineState is one state of the refine project: the bounds and literals that differ between the writer and the reader.
type binRefineState struct {
	name, level, count, score, rank, long string
	low, hi, lo, items                    int
}

// binRefineStates are the reader's state, then the wider state the data was built in.
var binRefineStates = [...]binRefineState{
	{name: "1..=3", level: "1..=10", count: "2", score: "0..=9", rank: "1..=6", long: "abc", low: 1, hi: 1, lo: 1, items: 2},
	{name: "1..=9", level: "1..=99", count: "9", score: "-5..=99", rank: "-5..=99", long: "abcd", low: 11, hi: 50, lo: -1, items: 3},
}

// binRefineWorld is the refine project of one state: writer is the state the data was built in, else the one a reader is generated from.
func binRefineWorld(t *testing.T, writer bool) *world {
	t.Helper()
	st := binRefineStates[0]
	if writer {
		st = binRefineStates[1]
	}
	items := binJoin(st.items, func(i int) string { return fmt.Sprintf("{ name: \"n%d\", level: 1 }", i) })
	src := strings.NewReplacer("$NAME", st.name, "$LEVEL", st.level, "$COUNT", st.count, "$SCORE", st.score, "$RANK", st.rank,
		"$LONG", st.long, "$LOW", fmt.Sprint(st.low), "$HI", fmt.Sprint(st.hi), "$LO", fmt.Sprint(st.lo), "$ITEMS", items).Replace(binRefineSource)
	w := buildWorld(t, []txtar.File{{Name: binDriversFile, Data: []byte(src)}})
	if all, errs := w.findings(t); errs > 0 {
		t.Fatalf("the refine project does not build: %v", all)
	}
	return w
}

// binRefineCase is a value of the refine project and the variant the reader refuses its wide file with, "" for a file it accepts.
type binRefineCase struct{ value, variant string }

// binRefineCases are the values binrefine reads.
var binRefineCases = []binRefineCase{
	{"ok", ""}, {"low", "value"}, {"long", "byteLength"}, {"many", "elementCount"},
	{"scoreHi", "value"}, {"scoreLo", "value"}, {"rankHi", "value"}, {"rankLo", "value"}, {"holder", "value"},
}

// binSchemaOf is the schema identifier bytes of a binary data file's head (BINARY.md §5.3).
func binSchemaOf(file []byte) []byte {
	l := int(binary.LittleEndian.Uint16(file[binSchemaAt:]))
	return file[binFixed : binFixed+l]
}

// TestBinaryRefine is CODEGEN.md §5.15 (binrefine.test.js), BINARY.md §6.3: a binary file built before a refinement narrowed, from the same schema, is refused by the reader generated after it: a level outside it is `value`, a name past its bytes `byteLength`, a count past its bound `elementCount`, a stored result and a lookup cell outside theirs, below and above, `value`; the first reads `<v>.cbin: byte <n>: Item.level: expected a value in 1..=10; rebuild the data`. An element that fails its refinement and repeats a key of its list is refused for the refinement first, as binorder's field before its repeated key.
func TestBinaryRefine(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	src := t.TempDir()
	reader, writer := binRefineWorld(t, false), binRefineWorld(t, true)
	p, wp := binPackage(reader.pkgs, binDriversPkg), binPackage(writer.pkgs, binDriversPkg)
	files, own := binFiles(t, writer, wp), binFiles(t, reader, p)
	cases := &binCases{}
	for _, c := range binRefineCases {
		if !slices.Equal(binSchemaOf(files[c.value]), binSchemaOf(own[c.value])) {
			t.Errorf("%s: the schema of the wide state differs from the narrow state's", c.value)
		}
		file := files[c.value]
		if c.value == "holder" {
			file = binRepeatKey(t, file, binListing(t, file, wp, binValueOf(wp, c.value)))
		}
		r := binRead{p: p, v: binValueOf(p, c.value), file: file}
		if c.variant != "" {
			binPin(t, c.value, r, c.variant)
		}
		cases.add(t, binCase{Name: c.value, Module: binDriversModule, Open: binOpenPrefix + ir.UpperCamel(c.value)}, r)
	}
	cases.modules = writeOutputs(t, filepath.Join(src, binDriversPkg), reader.generate(t))
	binRun(t, tc, src, cases, binRefineJS)
}

// binRepeatKey is file with its third element's key made the first's, then resealed: the element fails its refinement and repeats a key (BINARY.md §6.3).
func binRepeatKey(t *testing.T, file []byte, items binItems) []byte {
	t.Helper()
	return binSet(slices.Clone(file), items.at(t, "holder.items[2].id", 0), binRepeatID)
}

// binRepeatID is the first element's key as a zigzag byte: 1.
const binRepeatID = 2
