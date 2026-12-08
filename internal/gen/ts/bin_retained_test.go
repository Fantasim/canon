package tsgen_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const retainedSource = `/// Bits lists, many.
package rb

/// Seven flags, one bit each.
enum Flag @codes(UInt8) { a = 1, b = 2, c = 4, d = 8, e = 16, f = 32, g = 64 }

/// A bits list.
record R {
  /// Its flags.
  fs: [Flag] where it.isUnique() = [] @json(bits)
}

/// Many bits lists.
record H {
  /// The lists.
  xs: [R]
}

/// The holder.
let h: H = { xs: [] }

emit ts { out: "@features/rb/rb.ts", mode: data }
emit json { out: "@features/rb/data/" }
emit bin { out: "@features/rb/data/" }
`

const (
	retainedDriver = "binretained.js"
	retainedFile   = "h.cbin"
	retainedModule = "features/rb/rb.js"
	// retainedRows is the lists the value holds, each of all seven flags: a mask of 0x7f, one byte.
	retainedRows   = 20000
	retainedMask   = 0x7f
	retainedFields = 3
)

// BINARY.md §7, CODEGEN.md §8.3 (retained ≤ n × S), the reviewer's probe: a value of 20,000 @json(bits) lists, each all seven members in its one mask byte, opened by its data-mode reader, retains at most n × hAllocPerByte bytes once the reader returns (heapUsed after gc(), per-file costs within the bound's slack). Opt-in with CANON_TS_HEAP=1, as TestTSHeapBounds.
func TestTSRetainedBound(t *testing.T) {
	if os.Getenv(heapEnv) == "" {
		t.Skip(heapEnv + " is not set")
	}
	tc := tsc.Find(t)
	w := buildWorld(t, []txtar.File{{Name: "rb/rb.canon", Data: []byte(retainedSource)}})
	src := t.TempDir()
	out := compile(t, tc, src, writeOutputs(t, src, w.generate(t))...)
	p := w.pkgs[slices.IndexFunc(w.pkgs, func(p *ir.Package) bool { return p.Name == "rb" })]
	v := binValueOf(p, "h")
	row := binary.AppendUvarint(nil, retainedRows)
	for range retainedRows {
		row = append(row, retainedMask)
	}
	writeFile(t, filepath.Join(out, retainedFile), binValueFile(v.Schema, row))
	body, err := os.ReadFile(filepath.Join(binDrivers, retainedDriver))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(out, retainedDriver), body)
	got, err := run(tc, []string{"--expose-gc", retainedDriver, retainedModule, binOpenPrefix + ir.UpperCamel(v.Name), retainedFile, v.Name + "AllocPerByte"}, out)
	if err != nil {
		t.Fatalf("%v\n%s", err, got)
	}
	fields := strings.Fields(got)
	if len(fields) != retainedFields {
		t.Fatalf("driver printed %q", got)
	}
	retained, errR := strconv.Atoi(fields[0])
	n, errN := strconv.Atoi(fields[1])
	s, errS := strconv.Atoi(fields[2])
	if errR != nil || errN != nil || errS != nil {
		t.Fatalf("driver printed %q", got)
	}
	t.Logf("retained %d B for a file of %d B, S = %d: %.3f of n × S", retained, n, s, float64(retained)/float64(n*s))
	if retained > n*s {
		t.Errorf("retained %d B > n × S = %d × %d = %d", retained, n, s, n*s)
	}
}
