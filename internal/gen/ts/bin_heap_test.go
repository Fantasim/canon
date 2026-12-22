package tsgen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	// heapEnv opts in to TestTSHeapBounds: it runs node some seventy times and depends on the V8 it finds.
	heapEnv    = "CANON_TS_HEAP"
	heapDriver = "binheap.js"
	// heapBudget is the bytes each run builds in all, and heapMaxReps the most copies, so that the heap's own jitter (up to some 400 KB) is some 2 B per copy of a small shape and below 0.2 % of a large one.
	heapBudget  = 256 << 20
	heapMinReps = 20
	heapMaxReps = 200000
	heapFields  = 3
	// heapTextByte is the most a String costs per UTF-8 byte: 2 B, a two-byte string's code unit for a byte of ASCII beside a non-Latin-1 character.
	heapTextByte = 2
)

// heapShape is a shape a binary reader keeps, the sizes measured and the model's charge for one of n elements, entries, properties or fields.
type heapShape struct {
	name   string
	sizes  []int
	charge func(n int) int
}

// heapShapes are the shapes ADR-0028 §8 D4's model charges, at the sizes where V8 changes layout (a map's or an array's capacity, a literal's in-object limit, a dictionary's start) and beyond.
var heapShapes = []heapShape{
	{"array", []int{0, 1, 2, 17, 18, 1000, 100000}, func(n int) int { return tsgen.TSArrayBytes + n*tsgen.TSSlotBytes }},
	{"map", []int{0, 1, 4, 5, 8, 9, 16, 17, 33, 65, 1025, 16385}, func(n int) int { return tsgen.TSMapBytes + n*tsgen.TSMapEntrySlots*tsgen.TSSlotBytes }},
	{"literal", []int{0, 1, 2, 3, 4, 5, 8, 16, 17, 64, 100, 127, 128, 200, 1021}, tsgen.TSLiteralBytes},
	{"fromEntries", []int{0, 1, 2, 4, 5, 8, 16, 17, 32, 64, 128, 200, 1000, 1020, 1021, 4096, 8192}, tsgen.TSAddedBytes},
	{"spread", []int{0, 2, 8, 16, 100, 127, 128, 200}, func(n int) int { return tsgen.TSAddedBytes(n + tsgen.TSRowProps) }},
	{"floats", []int{1, 2, 17, 1000}, func(n int) int { return tsgen.TSArrayBytes + n*(tsgen.TSSlotBytes+tsgen.TSNumberBytes) }},
	{"ints", []int{1, 2, 17, 1000}, func(n int) int { return tsgen.TSArrayBytes + n*(tsgen.TSSlotBytes+tsgen.TSNumberBytes) }},
	{"bigints", []int{1, 2, 17, 1000}, func(n int) int { return tsgen.TSArrayBytes + n*(tsgen.TSSlotBytes+tsgen.TSBigIntBytes) }},
	{"intField", []int{0, 1 << 20}, func(int) int { return tsgen.TSLiteralBytes(1) + tsgen.TSNumberBytes }},
	{"floatField", []int{0, 1 << 20}, func(int) int { return tsgen.TSLiteralBytes(1) + tsgen.TSNumberBytes }},
	{"ascii", []int{1, 2, 8, 9, 32, 33, 100, 1000}, heapText},
	{"twoByte", []int{3, 8, 9, 33, 100, 1000}, heapText},
	{"threeByte", []int{3, 9, 33, 99, 999}, heapText},
}

// heapText is a record holding a String of n UTF-8 bytes: its literal, the string's tsStringBytes and heapTextByte per byte, the most a two-byte string costs.
func heapText(n int) int {
	return tsgen.TSLiteralBytes(1) + tsgen.TSStringBytes + n*heapTextByte
}

// ADR-0028 §8 D4, BINARY.md §7, CODEGEN.md §8.3 (retained ≤ n × S): every number of the heap model is an upper bound in V8. For each shape a reader keeps (binArray's exact array, a CanonMap, a record's frozen literal, binLookup's Object.fromEntries object, a copied row's spread, boxed floats, integers and bigints, a String) and each size, testdata/bindrivers/binheap.js builds it many times after a warm-up under `node --expose-gc` and divides the heapUsed growth after gc() by the copies; that is at most the model's charge. Opt-in (CANON_TS_HEAP=1): it depends on the V8 found.
func TestTSHeapBounds(t *testing.T) {
	if os.Getenv(heapEnv) == "" {
		t.Skip(heapEnv + " is not set")
	}
	tc := tsc.Find(t)
	driver := fixture.FileInput(t, filepath.Join(binDrivers, heapDriver))
	for _, s := range heapShapes {
		for _, n := range s.sizes {
			charge := s.charge(n)
			reps := min(heapMaxReps, max(heapMinReps, heapBudget/charge))
			out, err := run(tc, []string{"--expose-gc", driver, s.name, strconv.Itoa(n), strconv.Itoa(reps)}, t.TempDir())
			if err != nil {
				t.Fatalf("%s %d: %v\n%s", s.name, n, err, out)
			}
			got := heapBytes(t, out)
			t.Logf("%-12s %6d: measured %11.1f, charged %9d", s.name, n, got, charge)
			if got > float64(charge) {
				t.Errorf("%s of %d: V8 keeps %.1f B, the model charges %d", s.name, n, got, charge)
			}
		}
	}
}

// heapBytes is the bytes the driver printed.
func heapBytes(t *testing.T, out string) float64 {
	t.Helper()
	fields := strings.Fields(out)
	if len(fields) != heapFields {
		t.Fatalf("driver printed %q", out)
	}
	v, err := strconv.ParseFloat(fields[heapFields-1], 64)
	if err != nil {
		t.Fatal(fmt.Errorf("driver printed %q: %w", out, err))
	}
	return v
}
