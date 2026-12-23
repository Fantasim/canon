package each_test

import (
	"fmt"
	"strconv"

	"github.com/fantasim/canonlang/internal/testkit/each"
)

// printed stands for a *testing.T: it prints each subtest's name and runs it at once.
type printed struct{}

func (printed) Helper()   {}
func (printed) Parallel() {}
func (p printed) Run(name string, f func(printed)) bool {
	fmt.Print(name, " ")
	f(p)
	return true
}

// Example shows a table checked row by row, the rows' results read once Row returns.
func Example() {
	doubles := make([]int, 2)
	each.Row(printed{}, []int{2, 3}, strconv.Itoa, func(_ printed, i, n int) { doubles[i] = n + n })
	fmt.Println(doubles)
	// Output: rows 2 3 [4 6]
}
