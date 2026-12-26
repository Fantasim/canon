package each_test

import (
	"fmt"
	"strconv"

	"github.com/fantasim/canonlang/internal/testkit/each"
)

// printed stands for a *testing.T: it prints each subtest's name and runs it at once.
type printed struct{}

func (printed) Helper()               {}
func (printed) Name() string          { return "Example" }
func (printed) Fatalf(string, ...any) {}
func (printed) Parallel()             {}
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

// loud stands for a *testing.T: it prints each failure.
type loud struct{}

func (loud) Helper()                           {}
func (loud) Errorf(format string, args ...any) { fmt.Printf(format+"\n", args...) }

// ExampleAll shows the parts of a shared build made at once, a failure named and reported once all have ended.
func ExampleAll() {
	doubles := []int{0, 0}
	each.All(loud{}, []int{0, 1}, strconv.Itoa, func(i int) error {
		if i == 1 {
			return strconv.ErrRange
		}
		doubles[i] = i + 1
		return nil
	})
	fmt.Println(doubles)
	// Output:
	// 1: value out of range
	// [1 0]
}
