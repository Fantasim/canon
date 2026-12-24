package rng_test

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/testkit/rng"
)

// Example draws the same numbers and picks from the same seed, on every machine.
func Example() {
	r := rng.New(1)
	fmt.Println(r.Intn(100), r.Intn(100), r.OneIn(2), rng.Pick(r, []string{"a", "b", "c"}))
	fmt.Println(r.Intn(1), rng.Pick(r, []string(nil)) == "")
	// Output:
	// 61 47 true b
	// 0 true
}
