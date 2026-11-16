package genflag_test

import (
	"flag"
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/benchkit/genflag"
)

// A generator declares the shared flags under their shared names.
func Example() {
	fs := flag.NewFlagSet("gen", flag.ContinueOnError)
	seed := fs.Uint64(genflag.Seed, 1, genflag.SeedUsage)
	out := fs.String(genflag.Out, "", genflag.OutUsage)
	_ = fs.Parse([]string{"-seed", "7", "-out", "bench"})
	fmt.Println(*seed, *out)
	// Output: 7 bench
}
