package each

import "github.com/fantasim/canonlang/internal/testkit/memo"

// runner is what Row needs of a *testing.T: subtests of its own kind, run in parallel.
type runner[R any] interface {
	Helper()
	Name() string
	Fatalf(format string, args ...any)
	Parallel()
	Run(name string, f func(R)) bool
}

// Row runs check on every item in a parallel subtest named by name, and returns once all have ended: the caller then reads
// what each stored at its index i. A row that ends its test (Fatal) ends itself alone. check reports to the t it is given
// and shares nothing it writes with another row. In a memo build it fails t at once: All serves there.
func Row[T any, R runner[R]](t R, items []T, name func(T) string, check func(t R, i int, item T)) {
	t.Helper()
	if what, ok := memo.Building(t.Name()); ok {
		t.Fatalf(inBuildFormat, what)
	}
	t.Run(group, func(t R) {
		for i, item := range items {
			t.Run(name(item), func(t R) {
				t.Parallel()
				check(t, i, item)
			})
		}
	})
}
