package tsgen_test

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
	"github.com/fantasim/canonlang/internal/types"
)

const (
	binOrderJS        = "binorder.test.js"
	binOrderModule    = "./o/features/o/o.js"
	binOrderElemsName = "elems"
	binOrderMany      = "many"
	binOrderCount     = "elementCount"
	binOrderFile      = "o/o.canon"
	binOrderPkg       = "o"
	// binOrderElems is one past the reader's count refinement of elems, ..=500; the writer's is ..=600, which the schema leaves out (BINARY.md §2).
	binOrderElems = 501
)

// binOrderSource is the order project; %s is elems' count refinement.
const binOrderSource = `/// The refusal order of a TypeScript binary reader.
package o

/// A discriminant.
enum Kind { a, b }

/// An arm by kind.
type Arm(k: Kind) = match k {
  a => Int
  b => String
}

/// An in-record dependent value, then a later field.
record Dep {
  kind: Kind
  arm: Arm(kind)
  later: Int8
}

/// Four rows.
let deps: table Dep = {
  k0 { kind: a, arm: 1, later: 100 }
  k1 { kind: a, arm: 2, later: 100 }
  k2 { kind: a, arm: 3, later: 100 }
  k3 { kind: a, arm: 4, later: 100 }
}

/// A coded record, its codes two bytes long.
record Badge {
  code: UInt8 @stable
  label: String
}

/// A coded table.
let badges: stable table Badge = {
  one { code: 200, label: "One" }
  two { code: 201, label: "Two" }
  three { code: 202, label: "Three" }
}

/// A keyed element.
record Elem {
  id: Int
  v: Int8
}

/// A holder.
record Holder {
  badge: ref badges
  flags: [Bool]
  next: Int8
  mood: Kind
  text: String
  items: [Elem] keyed by id
}

/// The holders.
let holders: table Holder = {
  h { badge: two, flags: [true, false, true], next: 1, mood: b, text: "%s", items: [{ id: 1, v: 100 }, { id: 2, v: 100 }, { id: 3, v: 100 }] }
}

/// A link: a lookup whose cells are refs into the file's own table.
record Link {
  to: ref links
  export fn pick(self, b: Bool) -> ref links { return to }
}

/// The links.
let links: table Link = {
  l1 { to: l2 }
  l2 { to: l1 }
}

/// Elements by id.
let elems: [Elem](%s) keyed by id = [%s]

/// Two chunks of elements.
let many: [Elem] keyed by id = [%s]

emit ts { out: "@features/o/o.ts", mode: data }
emit json { out: "@features/o/data/" }
emit bin { out: "@features/o/data/" }
`

// binOrderMut is one case of binorder: the value whose file it mutates, the variant binwire.Verdict must give, and the mutation, which locates its items through binwire.Listing's lines.
type binOrderMut struct {
	name, value, variant string
	mutate               func(t *testing.T, file []byte, items binItems) []byte
}

// binItems are a file's items by their listing label, each its first byte, in file order.
type binItems map[string][]int

// at is the first byte of the n-th item labelled label.
func (b binItems) at(t *testing.T, label string, n int) int {
	t.Helper()
	if n >= len(b[label]) {
		t.Fatalf("no item %d labelled %q", n, label)
	}
	return b[label][n]
}

// prefix is the first byte of the first item whose label starts with label, a String's length.
func (b binItems) prefix(t *testing.T, label string) int {
	t.Helper()
	first := -1
	for l, at := range b { //canon:unordered the least offset wins
		if strings.HasPrefix(l, label) && strings.Contains(l, ": s") && (first < 0 || at[0] < first) {
			first = at[0]
		}
	}
	if first < 0 {
		t.Fatalf("no String item labelled %s…", label)
	}
	return first
}

// binListing indexes file's items by label (binwire.Listing).
func binListing(t *testing.T, file []byte, p *ir.Package, v *ir.Value) binItems {
	t.Helper()
	list, err := binwire.Listing(file, p, v)
	if err != nil {
		t.Fatal(err)
	}
	items := binItems{}
	sc := bufio.NewScanner(bytes.NewReader(list))
	for sc.Scan() {
		f := strings.SplitN(sc.Text(), "  ", 3)
		if len(f) < 3 {
			continue
		}
		at, err := strconv.ParseInt(f[0], 16, 64)
		path, _, _ := strings.Cut(f[2], ": ")
		if err == nil {
			items[f[2]] = append(items[f[2]], int(at))
			items[path] = append(items[path], int(at))
		}
	}
	return items
}

// binSet writes b at at, then reseals.
func binSet(file []byte, at int, b ...byte) []byte {
	copy(file[at:], b)
	bindiff.Reseal(file)
	return file
}

// binOrderMuts are BINARY.md §6's order where two faults meet (BIN-24, D-BINVERDICT; ADR-0028 §8's binorder): each case pins the first.
var binOrderMuts = []binOrderMut{
	{"schema before kind", "deps", "schema", func(t *testing.T, f []byte, b binItems) []byte {
		l := int(binary.LittleEndian.Uint16(f[binSchemaAt:]))
		at := binFixed + bytes.LastIndexByte(f[binFixed:binFixed+l], '@') + 1
		digit := byte('0')
		if f[at] == digit {
			digit++
		}
		f[binKindAt] = 0
		return binSet(f, at, digit)
	}},
	{"row end before a row", "deps", "rowEnd", func(t *testing.T, f []byte, b binItems) []byte {
		f[b.at(t, "deps[0].kind", 0)] = 5
		return binSet(f, b.at(t, "deps: row end", 3), 0)
	}},
	{"key text before a later key end", "deps", "keyText", func(t *testing.T, f []byte, b binItems) []byte {
		f[b.at(t, "deps: key", 1)] = 0xff
		return binSet(f, b.at(t, "deps: key end", 3), 1)
	}},
	{"order", "deps", "order", func(t *testing.T, f []byte, b binItems) []byte {
		e := b.at(t, "deps: order entry", 0)
		return binSet(f, b.at(t, "deps: order entry", 1), f[e:e+binU32]...)
	}},
	{"arm mismatch after a later field", "deps", "intRange", func(t *testing.T, f []byte, b binItems) []byte {
		f[b.at(t, "deps[0].kind", 0)] = 1
		return binSet(f, b.at(t, "deps[0].later", 0)+1, 0x02)
	}},
	{"key code before the order", "badges", "keyCode", func(t *testing.T, f []byte, b binItems) []byte {
		e := b.at(t, "badges: order entry", 0)
		copy(f[b.at(t, "badges: order entry", 1):], f[e:e+binU32])
		return binSet(f, b.at(t, "badges: key", 0), 9)
	}},
	{"key range before key code", "badges", "keyRange", func(t *testing.T, f []byte, b binItems) []byte {
		return binSet(f, b.at(t, "badges: key", 0)+1, 1)
	}},
	{"a coded ref's range before its code", "holders", "intRange", func(t *testing.T, f []byte, b binItems) []byte {
		return binSet(f, b.at(t, "holders[0].badge", 0)+1, 0x02)
	}},
	{"a non-minimal length past the row", "holders", "varintPadded", func(t *testing.T, f []byte, b binItems) []byte {
		return binSet(f, b.at(t, "holders[0].text", 0), 0xff, 0xff, 0)
	}},
	{"a [Bool]'s spare bit before the next field", "holders", "bitSet", func(t *testing.T, f []byte, b binItems) []byte {
		f[b.at(t, "holders[0].next", 0)] = 0x80
		return binSet(f, b.at(t, "holders[0].flags: bit set of 3", 0), 0x85)
	}},
	{"a keyed element's field before its repeated key", "holders", "intRange", func(t *testing.T, f []byte, b binItems) []byte {
		f[b.at(t, "holders[0].items[2].id", 0)] = 2
		return binSet(f, b.at(t, "holders[0].items[2].v", 0)+1, 0x02)
	}},
	{"an ordinal past 2^53, named exactly (owed 84)", "holders", "member", func(t *testing.T, f []byte, b binItems) []byte {
		return binSet(f, b.at(t, "holders[0].mood", 0), 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01)
	}},
	{"a ref in a lookup cell names a key of the file (owed 81)", "links", "noEntry", func(t *testing.T, f []byte, b binItems) []byte {
		at := b.prefix(t, "links[0].$pick")
		return binSet(f, at+1, 'l', '9')
	}},
	{"tsUnsafe at an integer key", binOrderElemsName, "tsUnsafe", func(t *testing.T, f []byte, b binItems) []byte {
		k := make([]byte, binary.MaxVarintLen64)
		binary.LittleEndian.PutUint64(k, 1<<60)
		return binSet(f, b.at(t, "elems: key", 0), k[:binAlign]...)
	}},
}

// binOrderWorld is the order project with elems' count refinement bound and n elements.
func binOrderWorld(t *testing.T, bound string, n int) *world {
	t.Helper()
	elems := make([]string, n)
	for i := range elems {
		elems[i] = fmt.Sprintf("{ id: %d, v: 0 }", i)
	}
	many := make([]string, binChunk+binChunk/2)
	for i := range many {
		many[i] = fmt.Sprintf("{ id: %d, v: 1 }", i)
	}
	src := fmt.Sprintf(binOrderSource, strings.Repeat("x", binChunk/2), bound, strings.Join(elems, ", "), strings.Join(many, ", "))
	w := buildWorld(t, []txtar.File{{Name: binOrderFile, Data: []byte(src)}})
	if all, errs := w.findings(t); errs > 0 {
		t.Fatalf("the order project does not build: %v", all)
	}
	return w
}

// TestBinaryOrder is BINARY.md §6's total order as a TypeScript reader meets it (BIN-24, D-BINVERDICT; binorder.test.js): each mutant pins, through binwire.Verdict in TypeScript mode, which of its two faults is first, and the reader gives that text; a keyed list whose head says 501 rows against its reader's ..=500 is elementCount at open, given its head alone, before any chunk; a prefix past 2^30 bytes is length before notData; a two-chunk file opened from its head loads one chunk per call, refuses a chunk not held and bytes of another length, and keeps its rows (CODEGEN.md §8.3, D-TSBINROWS).
func TestBinaryOrder(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	src := t.TempDir()
	reader := binOrderWorld(t, "..=500", 1)
	writer := binOrderWorld(t, "..=600", binOrderElems)
	p, wp := binPackage(reader.pkgs, binOrderPkg), binPackage(writer.pkgs, binOrderPkg)
	files := binFiles(t, writer, wp)
	cases := &binCases{}
	add := func(name, value string, file []byte) {
		cases.add(t, binCase{Name: name, Module: binOrderModule, Open: binOpenPrefix + ir.UpperCamel(value)}, binRead{p: p, v: binValueOf(p, value), file: file})
	}
	for _, m := range binOrderMuts {
		file := m.mutate(t, slices.Clone(files[m.value]), binListing(t, files[m.value], wp, binValueOf(wp, m.value)))
		binPin(t, m.name, binRead{p: p, v: binValueOf(p, m.value), file: file}, m.variant)
		add(m.name, m.value, file)
	}
	head := files[binOrderElemsName][:binary.LittleEndian.Uint32(files[binOrderElemsName][binHeadAt:])]
	binPin(t, binOrderCount, binRead{p: p, v: binValueOf(p, binOrderElemsName), file: head}, binOrderCount)
	add(binOrderCount, binOrderElemsName, head)
	add(binOrderMany, binOrderMany, files[binOrderMany])
	cases.modules = writeOutputs(t, filepath.Join(src, binOrderPkg), reader.generate(t))
	binRun(t, tc, src, cases, binOrderJS)
}

// binPackage is package name of pkgs.
func binPackage(pkgs []*ir.Package, name string) *ir.Package {
	return pkgs[slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == name })]
}

// binValueOf is value name of p.
func binValueOf(p *ir.Package, name string) *ir.Value {
	return p.Values[slices.IndexFunc(p.Values, func(v *ir.Value) bool { return v.Name == name })]
}

// binPin fails unless binwire.Verdict, in TypeScript mode, refuses r's file with variant.
func binPin(t *testing.T, name string, r binRead, variant string) {
	t.Helper()
	_, err := binwire.Verdict(r.p, r.v, r.file, binwire.Reader{Label: r.v.Name + types.BinaryDataExt, Mode: binwire.TypeScript})
	var refusal *binwire.RefusalError
	if !errors.As(err, &refusal) || refusal.Variant != variant {
		t.Errorf("%s: %v, want %s", name, err, variant)
	}
}
