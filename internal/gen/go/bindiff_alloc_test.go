package gogen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// The allocation bound's requests, and what a refusal's rendering may take beyond n × S: its text and the argument strings it is built from.
const (
	diffMeasure   = "#"
	refusalCopies = 2
	refusalArgs   = 64
)

// BINARY.md §7 (D-BINRESOURCE, adjudication C1; ADR-0028 §7 test 16): opening any file of any value of the differential's project, as built, hostile or a mutant, accepted or refused, allocates at most n × <V>AllocPerByte bytes, plus the rendering of the refusal when it refuses, after a warm-up open of the good file.
func TestBinAllocBound(t *testing.T) {
	t.Parallel()
	d := buildDataDir(t, diffSrc)
	for _, pkg := range diffPackages {
		t.Run(pkg, func(t *testing.T) {
			x, dir := newDifferential(t, d, pkg), t.TempDir()
			var files []diffFile
			var reqs []bindiff.Request
			for _, v := range x.p.Values {
				bv := d.value(t, pkg, v.Name)
				for _, f := range append([]diffFile{{v.Name, "as built, first", bv.file}}, hostileFiles(t, bv, diffMutants)...) {
					path := filepath.Join(dir, fmt.Sprintf("%06d.cbin", len(files)))
					if err := os.WriteFile(path, f.file, dataFilePerm); err != nil {
						t.Fatal(err)
					}
					files, reqs = append(files, f), append(reqs, bindiff.Request{Value: diffMeasure + v.Name, Path: path})
				}
			}
			got, err := bindiff.Run(x.cmd(), reqs)
			if err != nil {
				t.Fatal(err)
			}
			over, warm := 0, map[string]bool{}
			for i, r := range got {
				var n, s, text int
				if _, err := fmt.Sscan(r.Dump, &n, &s, &text); err != nil {
					t.Fatal(err)
				}
				bound := len(files[i].file) * s
				if text > 0 {
					bound += refusalCopies*text + refusalArgs
				}
				if first := !warm[files[i].value]; first {
					warm[files[i].value] = true
					continue
				}
				if n > bound {
					if over++; over <= diffShown {
						t.Errorf("%s %s: %d bytes allocated %d, past n × %d (a text of %d)", files[i].value, files[i].name, len(files[i].file), n, s, text)
					}
				}
			}
			if over > diffShown {
				t.Errorf("%d of %d files past the bound", over, len(files))
			}
		})
	}
}
