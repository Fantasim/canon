package tsgen_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// neverSources are records with an optional Never field, which no byte of a file holds and no property stores (CODEGEN.md §4.4), whose presence bit is in the bit area all the same (BINARY.md §4.5): alone in it, beside another field of no value, among optional fields that are not Bool, among Bools, in a nested record, a list's element, a case, a keyed list's row, and a record of another package; a case and that record are values too, so their bit areas get directed files of their own. They are driven over their good and directed hostile files and their mutants.
var neverSources = []txtar.File{{Name: "nv/nv.canon", Data: []byte(bindiff.NeverSource() + neverEmits)}, {Name: "nvlib/nvlib.canon", Data: []byte(bindiff.NeverLibSource() + neverLibEmits)}}

// neverEmits and neverLibEmits are the emit lines of the packages bindiff.NeverSource and bindiff.NeverLibSource hold.
const (
	neverEmits = `emit ts { out: "@features/nv/nv.ts", mode: data }
emit json { out: "@features/nv/data/" }
emit bin { out: "@features/nv/data/" }
`
	neverLibEmits = `emit ts { out: "@features/nvlib/nvlib.ts" }
`
)

// neverCases name the directed hostile files each value's set must hold: a bit past a bit area set, a Never? field's presence bit set.
var neverCases = []string{".bitSet.flipArea", ".neverPresent.flipArea"}

// neverMutantMark is in the name of each mutant driverSubject.corpus writes, which binwire may accept.
const neverMutantMark = ".mutant"

// TestBinDriverNeverArea is BINARY.md §4.5, §6.3, CODEGEN.md §4.4 and DECISIONS 690 through the driver: a data module of records with an optional Never field, whatever else their bit area holds, compiles, and its reader still reads that area whole before any field: every value's directed hostile set holds a file with a bit past the area set (`bitSet`) and one with a Never? field's presence bit set (`neverPresent`), m has a file of each tie of that order (neverOrderFiles), and the driver gives binwire.Verdict's verdict in TypeScript mode on each good, hostile and mutant file, byte for byte, binwire accepting no file but the good ones and its mutants.
func TestBinDriverNeverArea(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	w := buildWorld(t, neverSources)
	if _, errs := w.findings(t); errs > 0 {
		t.Fatalf("the sources do not check: %d errors", errs)
	}
	subs, left := worldSubjects(t, tc, []namedWorld{{"nv", w}})
	if len(subs) != 1 || len(left) > 0 {
		t.Fatalf("%d drivers, left out %v: want the one of nv", len(subs), left)
	}
	s := subs[0]
	files := append(s.corpus(t), neverOrderFiles(t, s)...)
	for _, v := range s.values(t) {
		for _, c := range neverCases {
			if !slices.ContainsFunc(files, func(f driverFile) bool { return f.v == v && strings.HasSuffix(f.name, c) }) {
				t.Errorf("%s: the hostile set holds no file%s", v.Name, c)
			}
		}
	}
	reqs, want := s.write(t, files)
	got, err := s.drive(reqs)
	if err != nil {
		t.Fatalf("%s: %v", s.p.Name, err)
	}
	s.report(t, files, disagreements(t, got, want))
	accepted := 0
	for i, r := range want {
		if r.OK && !strings.Contains(files[i].name, neverMutantMark) {
			accepted++
		}
	}
	if values := len(s.values(t)); accepted != values {
		t.Errorf("%d good and directed files accepted, want the %d good ones alone", accepted, values)
	}
}

// neverOrderFiles are m's files of bindiff.NeverFaults (DECISIONS 690), each refused by binwire with the first of its two faults.
func neverOrderFiles(t *testing.T, s *driverSubject) []driverFile {
	t.Helper()
	i := slices.IndexFunc(s.values(t), func(v *ir.Value) bool { return v.Name == bindiff.NeverOrderValue })
	if i < 0 {
		t.Fatalf("no value %s", bindiff.NeverOrderValue)
	}
	v := s.values(t)[i]
	var out []driverFile
	for _, o := range bindiff.NeverFiles(s.files[bindiff.NeverOrderValue]) {
		var r *binwire.RefusalError
		if _, err := binwire.Verdict(s.p, v, o.File, binwire.Reader{Mode: binwire.TypeScript}); !errors.As(err, &r) || r.Variant != o.Fault.Want {
			t.Errorf("m: %s: binwire gives %v, want %s", o.Fault.Name, err, o.Fault.Want)
		}
		out = append(out, driverFile{bindiff.NeverOrderValue + "." + o.Fault.Name, v, o.File})
	}
	return out
}
