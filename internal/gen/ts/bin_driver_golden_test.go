package tsgen_test

import (
	"bytes"
	"fmt"
	"path"
	"testing"

	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

// driverTS names the archive file that holds a case's expected drivers.
const driverTS = "driver.out"

// TestBinDriverGolden is ADR-0028 §9.6 Decision 1: the driver of each data emit of a case builds from its sources, the same twice, and is the case's golden, written by -update.
func TestBinDriverGolden(t *testing.T) {
	golden.Run(t, "testdata/bindriver/*.txtar", func(t *testing.T, c golden.Case) []byte {
		t.Helper()
		w := buildWorld(t, c.Archive.Files)
		if all, errors := w.findings(t); errors > 0 {
			t.Fatalf("%s does not build: %v", c.Path, all)
		}
		var b bytes.Buffer
		for _, p := range w.pkgs {
			for _, e := range p.Emits {
				if e.Target == ir.TargetTS && e.Mode == ir.ModeData {
					b.Write(driverOut(t, ir.CopyOf(w.proj, p, e), e))
				}
			}
		}
		return b.Bytes()
	}, golden.Expected(driverTS))
}

// driverOut is the driver of e, its path then its text, generated twice.
func driverOut(t *testing.T, p *ir.Package, e *ir.Emit) []byte {
	t.Helper()
	files, err := tsgen.DriverSource(p, e)
	if err != nil {
		t.Fatalf("%s: %v", p.Name, err)
	}
	again, err := tsgen.DriverSource(p, e)
	if err != nil || len(again) != len(files) || !bytes.Equal(again[0].Content, files[0].Content) {
		t.Fatalf("%s: the driver differs between two runs: %v", p.Name, err)
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, fileHeader, path.Join(e.Dir, files[0].Path))
	b.Write(files[0].Content)
	return b.Bytes()
}
