//go:build linux

package cmem_test

import (
	"flag"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/benchkit/cmem"
)

var flagScales = flag.String("cmem.scales", "", "run TestBenchCMem at these multiples of the bench table's rows, space-separated (make bench-c-mem: 1 10)")

// IMPLEMENTATION-PLAN.md §7.6 CM-01 to CM-07 (DECISIONS 729, 776), CODEGEN.md §8a.12 CBR-13: any miss or unseen plant fails.
func TestBenchCMem(t *testing.T) {
	var scales []int
	for _, w := range strings.Fields(*flagScales) {
		s, err := strconv.Atoi(w)
		if err != nil || s <= 0 {
			t.Fatalf("-cmem.scales: %q is no scale", w)
		}
		scales = append(scales, s)
	}
	if len(scales) == 0 {
		t.Skip("guarded by -cmem.scales: run with `make bench-c-mem`")
	}
	t.Run("planted", cmem.PlantedReader)
	cmem.Run(t, scales)
}
