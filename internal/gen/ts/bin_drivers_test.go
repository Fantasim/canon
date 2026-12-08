package tsgen_test

import (
	"encoding/binary"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
	"github.com/fantasim/canonlang/internal/types"
)

const (
	binDriversFile    = "p/p.canon"
	binDriversPkg     = "p"
	binDriversModule  = "./p/features/p/p.js"
	binPartialJS      = "binpartial.test.js"
	binTSModeJS       = "bintsmode.test.js"
	binRefineJS       = "binrefine.test.js"
	binPartialRows    = 3*binChunk + 17
	binPartialKeys    = 3000
	binPartialChunk   = 3
	binFetchProbe     = 1 << 16
	binSmallRows      = 12
	binTextPrefix     = "text."
	binUnaligned      = 4
	binFetchHeadLabel = "canonFetchHead"
	binKeyPad         = 48
)

// binPartialSource is the project of binpartial and bintsmode: a keyed list of 3×256+17 rows, one of 3,000 keys of 48 bytes (a head past 65,536 bytes), a short one, a table and a record.
const binPartialSource = `/// A partial reader's project.
package p

/// An element.
record Elem {
  id: Int
  v: Int8
}

/// A key.
record Key {
  id: String
}

/// A record value.
record One {
  n: Int8
  s: String
}

/// A table row.
record Row {
  label: String
}

/// Rows over several chunks.
let rows: [Elem] keyed by id = [%s]

/// Long keys: a head past 65,536 bytes.
let longkeys: [Key] keyed by id = [%s]

/// A short list.
let small: [Key] keyed by id = [%s]

/// A table.
let tbl: table Row = {
  a { label: "A" }
  b { label: "B" }
}

/// A record.
let one: One = { n: 1, s: "x" }

emit ts { out: "@features/p/p.ts", mode: data }
emit json { out: "@features/p/data/" }
emit bin { out: "@features/p/data/" }
`

// binRowsLabel is the label of the rows file.
func binRowsLabel() string { return "rows" + types.BinaryDataExt }

// binJoin is n literals, each format of its index, joined.
func binJoin(n int, format func(int) string) string {
	items := make([]string, n)
	for i := range items {
		items[i] = format(i)
	}
	return strings.Join(items, ", ")
}

// binPartialWorld is the partial project built.
func binPartialWorld(t *testing.T) *world {
	t.Helper()
	rows := binJoin(binPartialRows, func(i int) string { return fmt.Sprintf("{ id: %d, v: 1 }", i) })
	long := binJoin(binPartialKeys, func(i int) string { return fmt.Sprintf("{ id: \"%s%04d\" }", strings.Repeat("k", binKeyPad), i) })
	small := binJoin(binSmallRows, func(i int) string { return fmt.Sprintf("{ id: \"s%02d\" }", i) })
	w := buildWorld(t, []txtar.File{{Name: binDriversFile, Data: []byte(fmt.Sprintf(binPartialSource, rows, long, small))}})
	if all, errs := w.findings(t); errs > 0 {
		t.Fatalf("the partial project does not build: %v", all)
	}
	return w
}

// binChunkAt is the byte range of chunk i of file (BINARY.md §5.4).
func binChunkAt(file []byte, i int) (start, end int) {
	h := int(binary.LittleEndian.Uint32(file[binHeadAt:]))
	l := int(binary.LittleEndian.Uint16(file[binSchemaAt:]))
	dir := (binFixed + l + binAlign - 1) / binAlign * binAlign
	end = int(binary.LittleEndian.Uint32(file[dir+i*binDirEntry:]))
	if i == 0 {
		return h, end
	}
	return int(binary.LittleEndian.Uint32(file[dir+(i-1)*binDirEntry:])), end
}

// binText adds the text a driver expects as a case with no file.
func (b *binCases) text(name, want string) {
	b.cases = append(b.cases, binCase{Name: binTextPrefix + name, At: len(b.blob), Want: want})
}

// binPartialCases adds the files of the partial project's values and returns its package and files.
func binPartialCases(t *testing.T, w *world, cases *binCases) (*ir.Package, map[string][]byte) {
	t.Helper()
	p := binPackage(w.pkgs, binDriversPkg)
	files := binFiles(t, w, p)
	for _, name := range []string{"rows", "longkeys", "small", "tbl", "one"} {
		cases.add(t, binCase{Name: name, Module: binDriversModule, Open: binOpenPrefix + ir.UpperCamel(name)}, binRead{p: p, v: binValueOf(p, name), file: files[name]})
	}
	return p, files
}

// TestBinaryPartial is BINARY.md §6.4, CODEGEN.md §8.3 (R6, A20; binpartial.test.js): a keyed list of 3×256+17 rows is opened from its head, which canonFetchHead reads in one call, or two when it is longer than 65,536 bytes (3,000 long string keys); load with one key issues one more call, for that chunk, with its number; find of another chunk's key is notAttached; attach with a byte too many is attachLength, with a bit flipped chunkChecksum; after load of every chunk at(i), all[i] and find(id) are one row.
func TestBinaryPartial(t *testing.T) {
	tc := tsc.Find(t)
	src := t.TempDir()
	w := binPartialWorld(t)
	cases := &binCases{}
	p, files := binPartialCases(t, w, cases)
	rows := files["rows"]
	start, end := binChunkAt(rows, 0)
	cases.text("notAttached", diag.E8154.TextNotAttached(binRowsLabel(), 0, int64(start), int64(end)))
	cases.text("attachLength", diag.E8154.TextAttachLength(binRowsLabel(), 0, int64(end-start), int64(end-start+1)))
	flipped := slices.Clone(rows)
	at, _ := binChunkAt(flipped, binPartialChunk)
	flipped[at+binU32] ^= 1
	cases.add(t, binCase{Name: "flip3", Module: binDriversModule, Open: "openRows"}, binRead{p: p, v: binValueOf(p, "rows"), file: flipped})
	cases.modules = writeOutputs(t, filepath.Join(src, binDriversPkg), w.generate(t))
	binRun(t, tc, src, cases, binPartialJS)
}

// TestBinaryTSMode is BINARY.md §6.4 (bintsmode.test.js): open given a prefix shorter than H is headShort; a prefix not a multiple of 8 is length; a record file given without its chunk is wholeFile; a stub fetchRange that returns the whole file for [0, 65,536) of a longer file makes canonFetchHead throw fetchLength; a whole file read row by row, and every resealed mutant and prefix of the short files, gives binwire.Verdict's TypeScript-mode verdict.
func TestBinaryTSMode(t *testing.T) {
	tc := tsc.Find(t)
	src := t.TempDir()
	w := binPartialWorld(t)
	cases := &binCases{}
	p, files := binPartialCases(t, w, cases)
	long, rows, one := files["longkeys"], files["rows"], files["one"]
	open := func(name, value string, file []byte, variant string) {
		r := binRead{p: p, v: binValueOf(p, value), file: file}
		binPin(t, name, r, variant)
		cases.add(t, binCase{Name: name, Module: binDriversModule, Open: binOpenPrefix + ir.UpperCamel(value)}, r)
	}
	open("headShort", "longkeys", long[:binFetchProbe], "headShort")
	open("length", "rows", rows[:len(rows)-binUnaligned], "length")
	open("wholeFile", "one", one[:binary.LittleEndian.Uint32(one[binHeadAt:])], "wholeFile")
	cases.text("fetchLength", diag.E8154.TextFetchLength(binFetchHeadLabel, 0, binFetchProbe, int64(len(long))))
	for _, name := range []string{"small", "tbl", "one"} {
		base := binCase{Name: "hostile " + name, Module: binDriversModule, Open: binOpenPrefix + ir.UpperCamel(name)}
		binMutants(t, cases, base, binRead{p: p, v: binValueOf(p, name), file: files[name]})
	}
	cases.modules = writeOutputs(t, filepath.Join(src, binDriversPkg), w.generate(t))
	binRun(t, tc, src, cases, binTSModeJS)
}

// binRefineSource is the project of binrefine with the bounds of its refinements and its rows; the writer's are wider than the reader's, and no schema holds a refinement (BINARY.md §2).
const binRefineSource = `/// A refinement narrowed after the data was built.
package p

/// An item.
record Item {
  name: String(%s)
  level: Int(%s)
}

/// A good record.
let ok: Item = { name: "abc", level: 1 }

/// A level outside its refinement.
let low: Item = { name: "abc", level: %d }

/// A name past its byte length.
let long: Item = { name: "%s", level: 1 }

/// Items by name, their count refined.
let many: [Item](..=%s) keyed by name = [%s]

emit ts { out: "@features/p/p.ts", mode: data }
emit json { out: "@features/p/data/" }
emit bin { out: "@features/p/data/" }
`

// binRefineWorld is the refine project of one state: wide is the state the data was built in, narrow the one a reader is generated from.
func binRefineWorld(t *testing.T, wide bool) *world {
	t.Helper()
	name, level, bound, lowLevel, longName, n := "1..=3", "1..=10", "2", 1, "abc", 2
	if wide {
		name, level, bound, lowLevel, longName, n = "1..=9", "1..=99", "9", 11, "abcd", 3
	}
	items := binJoin(n, func(i int) string { return fmt.Sprintf("{ name: \"n%d\", level: 1 }", i) })
	src := fmt.Sprintf(binRefineSource, name, level, lowLevel, longName, bound, items)
	w := buildWorld(t, []txtar.File{{Name: binDriversFile, Data: []byte(src)}})
	if all, errs := w.findings(t); errs > 0 {
		t.Fatalf("the refine project does not build: %v", all)
	}
	return w
}

// TestBinaryRefine is CODEGEN.md §5.15 (binrefine.test.js): a binary file built before a refinement narrowed, from the same schema, is refused by the reader generated after it: a level outside it is `value`, a name past its bytes `byteLength`, a count past its bound `elementCount`, each text binwire.Verdict's in TypeScript mode, the first `<v>.cbin: byte <n>: Item.level: expected a value in 1..=10; rebuild the data`.
func TestBinaryRefine(t *testing.T) {
	tc := tsc.Find(t)
	src := t.TempDir()
	reader, writer := binRefineWorld(t, false), binRefineWorld(t, true)
	p, wp := binPackage(reader.pkgs, binDriversPkg), binPackage(writer.pkgs, binDriversPkg)
	files := binFiles(t, writer, wp)
	cases := &binCases{}
	for _, c := range []struct{ value, variant string }{{"ok", ""}, {"low", "value"}, {"long", "byteLength"}, {"many", "elementCount"}} {
		r := binRead{p: p, v: binValueOf(p, c.value), file: files[c.value]}
		if c.variant != "" {
			binPin(t, c.value, r, c.variant)
		}
		cases.add(t, binCase{Name: c.value, Module: binDriversModule, Open: binOpenPrefix + ir.UpperCamel(c.value)}, r)
	}
	cases.modules = writeOutputs(t, filepath.Join(src, binDriversPkg), reader.generate(t))
	binRun(t, tc, src, cases, binRefineJS)
}
