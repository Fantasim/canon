package gogen_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// bdNeverSources are records with an optional Never field, which no byte of a file holds and no getter reads (CODEGEN.md §4.4), whose presence bit is in the bit area all the same (BINARY.md §4.5): alone in it, beside another field of no value, among optional fields that are not Bool, among Bools, in a nested record, a list's element, a case, a keyed list's row, and a record of another package this package's reader reads; a case and that record are values too, so their bit areas get directed files of their own.
var bdNeverSources = map[string]string{"nv/nv.canon": bindiff.NeverSource() + bdNeverEmits, "nvlib/nvlib.canon": bindiff.NeverLibSource() + bdNeverLibEmits}

// bdNeverEmits and bdNeverLibEmits are the emit lines of the packages bindiff.NeverSource and bindiff.NeverLibSource hold.
const (
	bdNeverEmits = `emit json { out: "@out/json/nv/" }
emit bin { out: "@out/bin/nv/" }
emit go { out: "@out/go/nv", package: "nv", mode: data }
`
	bdNeverLibEmits = `emit go { out: "@out/go/nvlib", package: "nvlib" }
`
)

// BINARY.md §4.5, §6.3; CODEGEN.md §4.4; DECISIONS 690: a reader of a record whose bit area holds an optional Never field's presence bit, with or without a bit a field reads, compiles and vets, and still reads that area whole before any field: every value's directed hostile set holds a file with a bit past the area set (`bitSet`) and one with a Never? field's presence bit set (`neverPresent`), m has a file of each tie of that order (bdNeverOrderFiles), and the driver refuses each of those files as binwire.Verdict does, its good file accepted as binwire accepts it. TestBinDriverVerdicts drives the same project over its mutants too.
func TestBinDriverNeverArea(t *testing.T) {
	t.Parallel()
	b := bdBuild(t, bdProjectNamed(t, bdNeverProject))
	x := bdDifferential(t, b, bdNeverProject)
	for _, v := range bdEmitted(b.d.pkgs[bdNeverProject]) {
		bv := bdValue(t, b.d, bdNeverProject, v.Name)
		cases, err := bindiff.Hostile(bv.file, bv.p, bv.v, nil)
		if err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		files := []diffFile{{v.Name, "as built", bv.file}}
		for _, prefix := range bdNeverCases {
			named := bdCasesNamed(v.Name, cases, prefix)
			if len(named) == 0 {
				t.Errorf("%s: the hostile set holds no file %s", v.Name, prefix)
			}
			files = append(files, named...)
		}
		if v.Name == bindiff.NeverOrderValue {
			files = append(files, bdNeverOrderFiles(t, bv)...)
		}
		if n := x.compare(t, files); n != 1 {
			t.Errorf("%s: %d of %d files accepted, want the good one alone", v.Name, n, len(files))
		}
	}
}

// bdCasesNamed are the cases of value's hostile set whose name starts with prefix.
func bdCasesNamed(value string, cases []bindiff.Case, prefix string) []diffFile {
	var out []diffFile
	for _, c := range cases {
		if strings.HasPrefix(c.Name, prefix) {
			out = append(out, diffFile{value, c.Name, c.File})
		}
	}
	return out
}

// bdNeverOrderFiles are m's files of two faults each (DECISIONS 690: bitSet, absentBit, neverPresent, before any field), each refused by binwire with the first: its bit area (a 0, n 1, o 2 and 3, x 4, n2 5; 0x15 as built) set to area and, when cut, x's varint left without its last byte.
func bdNeverOrderFiles(t *testing.T, bv binValue) []diffFile {
	t.Helper()
	area, x := bv.itemAt(t, "m: bit area of 6"), bv.itemAt(t, "m.x")
	var out []diffFile
	for _, o := range bindiff.NeverFaults {
		edits := []edit{setByte(area, o.Area)}
		if o.Cut {
			edits = append(edits, setByte(x, bindiff.NeverVarintMore))
		}
		f := sealed(bv.file, edits...)
		if _, got := bv.verdict(t, f); got != o.Want {
			t.Errorf("m: %s: binwire gives %q, want %q", o.Name, got, o.Want)
		}
		out = append(out, diffFile{bv.v.Name, o.Name, f})
	}
	return out
}

const bdNeverProject = "nv"

// bdNeverCases name the directed hostile files TestBinDriverNeverArea drives: a bit past a bit area set, a Never? field's presence bit set.
var bdNeverCases = []string{"bitSet.flipArea", "neverPresent.flipArea"}
