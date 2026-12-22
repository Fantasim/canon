package cgen_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// CODEGEN.md §8a.11 CT-01, §8a.5 CS-10, CS-17, §8a.7 CS-24, DECISIONS 764: an optional record, variant, list or map value and fn result, of a recursive class or not, present or none, read through C in both header modes, is DumpValue's; a none one is acquired as NULL.
func TestOptionalValuesRead(t *testing.T) {
	p := packageNamed(t, analyzed(t, "testdata/optrec", map[string]string{"out": t.TempDir()}, true), "optrec")
	for _, header := range bothHeaders {
		t.Run(headerNames[header][1:], func(t *testing.T) {
			t.Parallel()
			e := *cEmit(p)
			e.CHeader = header
			files := generate(t, subject{p, &e})
			src, want := dumpSource(t, p, &e, "optrec.gen.h")
			dir := writeFiles(t, append(files, ir.File{Path: "dump.c", Content: []byte(src)}), nil)
			for _, row := range hostedC99(t) {
				if got := run(t, dir, row, "dump.c", "optrec.gen.c"); got != want {
					t.Errorf("%s read:\n%s\nwant:\n%s", row.Name, got, want)
				}
			}
		})
	}
}
