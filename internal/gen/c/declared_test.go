package cgen_test

import (
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
)

// The fixture of the three cases where an owner's full layout could move its type blocks (DECISIONS 757).
const declaredDir = "testdata/declared"

// CODEGEN.md §8a.3 CS-04 rules 1 and 2, DECISIONS 756 (1), 757: for every fixture and example with a C emit, every type block an importer writes and hashes from the declared layout is in the package's own header, byte for byte.
func TestDeclaredTypeBlocks(t *testing.T) {
	cases := subjects(t)
	for _, dir := range []string{foreignDir, declaredDir, "testdata/chain", "testdata/selection"} {
		for _, p := range analyzed(t, dir, map[string]string{"out": t.TempDir()}, true) {
			cases = append(cases, subject{p, cEmit(p)})
		}
	}
	for _, o := range copyOuts(t, "testdata/copies") {
		cases = append(cases, subject{o.view, o.e})
	}
	checked := 0
	for _, s := range cases {
		h := fileOf(t, generate(t, s), ".gen.h")
		blocks, err := cgen.DeclaredBlocks(s.p, s.e)
		if err != nil {
			t.Fatalf("%s: %v", s.p.Name, err)
		}
		for _, b := range blocks {
			checked++
			if !strings.Contains(h, b) {
				t.Errorf("%s (%s): a declared type block is not in its own header:\n%s", s.p.Name, s.e.Dir, b)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no type block checked")
	}
}

// CODEGEN.md §8a.3 CS-04 rule 4, §8a.11 CT-01, DECISIONS 757: the owner of a key inside another string, of retired bits equal to a presence bitmap and of a table of a recursive record is read as DumpValue reads it, and its importer redeclares exactly its stamps and links with it.
func TestDeclaredEdges(t *testing.T) {
	foreignChecks(t, copyOuts(t, declaredDir), 1)
	p := packageNamed(t, analyzed(t, declaredDir, map[string]string{"out": t.TempDir()}, true), "edges")
	for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
		e := *cEmit(p)
		e.CHeader = header
		files, err := cgen.Generate(p, &e)
		if err != nil {
			t.Fatal(err)
		}
		values, want := dumped(t, p, &e)
		dir := writeFiles(t, files, map[string]string{"dump.c": newDumper(p, &e, layoutOf(t, p)).source("edges.gen.h", values)})
		for _, row := range hostedC99(t) {
			if got := run(t, dir, row, "dump.c", "edges.gen.c"); got != want {
				t.Errorf("%s%s read:\n%s\nwant:\n%s", row.Name, headerNames[header], got, want)
			}
		}
	}
}
