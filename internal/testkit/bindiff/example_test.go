package bindiff_test

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// A driver's output, parsed and compared with the reference's verdicts: full texts, so a refusal at another offset
// is a disagreement.
func Example() {
	out := "== a.cbin\nOK\nR1\n== b.cbin\nERR b.cbin: byte 13: flags 2, want 0; rebuild the data\n"
	got, _ := bindiff.Parse(strings.NewReader(out))
	want := []bindiff.Result{
		{Path: "a.cbin", OK: true, Dump: "R1\n"},
		{Path: "b.cbin", Err: "b.cbin: byte 14: flags 2, want 0; rebuild the data"},
	}
	d, _ := bindiff.Compare(got, want)
	fmt.Println(len(got), len(d), d[0].Path)
	// Output: 2 1 b.cbin
}

// A mutant is a function of its file, its case seed and its fault count.
func ExampleMutate() {
	file := make([]byte, 64)
	a, b := bindiff.Mutate(file, 1, 2), bindiff.Mutate(file, 1, 2)
	fmt.Println(bytes.Equal(a.File, b.File), len(a.Ops), a.Seed == bindiff.Seed(1, file, 2))
	// Output: true 2 true
}
