package cppgen_test

import (
	"fmt"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// The named pin of the label (log-2026-12-15 "CPP-VALUELABEL"); it fails when a value is opened by a reader that labels its refusals with another value's file. BINARY.md §6 (BIN-24) and §6.5, CODEGEN.md §5.9 R4, ERRORS.md E8154 `{file}`: two data values of one record type, o.wnone and o.wdefault (one `$schema`), each read from bytes by the C++ reader the driver opens it with: every refusal of a value's file names that value's file, `<value>.cbin`, as binwire.Verdict does for the value opened, on its good file, its directed hostile set and its mutants, the dump included.
func TestBinDriverValueLabel(t *testing.T) {
	t.Parallel()
	pr := bdProjectNamed(t, "o")
	b := bdProjectOf(t, pr)
	bins, dir := bdBinaries(t, pr, nil)
	p := bdPackage(t, b, pr.pkg)
	held := brHeld(b.pkgs, p, nil)
	var files []bdFile
	for _, name := range []string{"wnone", "wdefault"} {
		v := bvValue(t, p, name)
		good := b.bins[name]
		want := func(f []byte) bindiff.Result {
			r, err := bindiff.Reference(p, v, f, binwire.Strict, held)
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
		files = append(files, bdFile{name + ": good", name, good, want(good)})
		cases, err := bindiff.Hostile(good, p, v, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			if c.Mode == binwire.Strict {
				files = append(files, bdFile{name + ": " + c.Name, name, c.File, want(c.File)})
			}
		}
		for i, m := range bindiff.Mutants(good, bdMutants) {
			files = append(files, bdFile{fmt.Sprintf("%s: mutant %d %v", name, i, m.Ops), name, m.File, want(m.File)})
		}
	}
	if accepted, refused := bdCompare(t, bdRun(t, bins, dir, files), files); accepted < 2 || refused == 0 {
		t.Errorf("%d files accepted, %d refused: the set reaches no refusal of either value", accepted, refused)
	}
}
