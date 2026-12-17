package cppgen_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// bdNever is a project of records with an optional Never field, which no byte of a file holds and no member stores (CODEGEN.md §4.4, §7.2), whose presence bit is in the bit area all the same (BINARY.md §4.5): alone in it, beside another field of no value, among optional fields that are not Bool, among Bools, in a nested record, a list's element, a case, a keyed list's row, and a record of another package this package's reader reads; a case and that record are values too, so their bit areas get directed files of their own. It is driven over its good and directed hostile files and its mutants.
var bdNever = bdProject{name: "nv", sources: map[string]string{"nv/nv.canon": bindiff.NeverSource() + bdNeverEmits, "nvlib/nvlib.canon": bindiff.NeverLibSource() + bdNeverLibEmits}, pkg: "nv", values: []string{"r", "o", "p", "h", "ks", "m", "m2", "vc", "f"}}

// bdNeverEmits and bdNeverLibEmits are the emit lines of the packages bindiff.NeverSource and bindiff.NeverLibSource hold.
const (
	bdNeverEmits = `emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/nv", namespace: "nv::nv", mode: data }
`
	bdNeverLibEmits = `emit cpp { out: "@out/cpp/nvlib", namespace: "nv::nvlib", mode: baked }
`
)

// bdNeverCases name the directed hostile files each value's set must hold: a bit past a bit area set, a Never? field's presence bit set.
var bdNeverCases = []string{": bitSet.flipArea", ": neverPresent.flipArea"}

// BINARY.md §4.5, §6.3; CODEGEN.md §4.4, §7.2; DECISIONS 690: a data reader of a record with an optional Never field is generated and builds with each compiler at C++17 with -Werror, whatever else its bit area holds, and still reads that area whole before any field: every value's directed hostile set holds a file with a bit past the area set (`bitSet`) and one with a Never? field's presence bit set (`neverPresent`), m has a file of each tie of that order (bdNeverOrderFiles), and the driver gives binwire.Verdict's verdict on each good, hostile and mutant file, byte for byte, binwire accepting no file but the good ones and its mutants.
func TestBinDriverNeverArea(t *testing.T) {
	t.Parallel()
	b := bdProjectOf(t, bdNever)
	bins, dir := bdBinaries(t, bdNever, nil)
	files := bdFiles(t, b, bdNever.pkg, bdNever.values, bdMutants)
	files = append(files, bdNeverOrderFiles(t, b)...)
	bdCompare(t, bdRun(t, bins, dir, files), files)
	accepted := 0
	for _, f := range files {
		if f.want.OK && !strings.Contains(f.name, bdMutantMark) {
			accepted++
		}
	}
	if accepted != len(bdNever.values) {
		t.Errorf("%d good and directed files accepted, want the %d good ones alone", accepted, len(bdNever.values))
	}
	for _, v := range bdNever.values {
		for _, c := range bdNeverCases {
			if !slices.ContainsFunc(files, func(f bdFile) bool { return f.value == v && strings.Contains(f.name, c) }) {
				t.Errorf("%s: the hostile set holds no file%s", v, c)
			}
		}
	}
}

// bdNeverOrderFiles are m's files of bindiff.NeverFaults (DECISIONS 690), each refused by binwire with the first of its two faults.
func bdNeverOrderFiles(t *testing.T, b *brProject) []bdFile {
	t.Helper()
	p, v := b.value(t, bdNever.pkg, bindiff.NeverOrderValue)
	var out []bdFile
	for _, o := range bindiff.NeverFiles(b.bins[bindiff.NeverOrderValue]) {
		f := o.File
		var r *binwire.RefusalError
		if _, err := binwire.Verdict(p, v, f, binwire.Reader{}); !errors.As(err, &r) || r.Variant != o.Fault.Want {
			t.Errorf("m: %s: binwire gives %v, want %s", o.Fault.Name, err, o.Fault.Want)
		}
		out = append(out, bdFile{bindiff.NeverOrderValue + ": " + o.Fault.Name, bindiff.NeverOrderValue, f, bdWant(t, p, v, f, brHeld(b.pkgs, p, nil))})
	}
	return out
}

// bdMutantMark is in the name of each mutant file, which binwire may accept.
const bdMutantMark = ": mutant "
