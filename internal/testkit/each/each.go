package each

// runner is what Row needs of a *testing.T: subtests of its own kind, run in parallel.
type runner[R any] interface {
	Helper()
	Parallel()
	Run(name string, f func(R)) bool
}

// Row runs check on every item in a parallel subtest named by name, and returns once all have ended, so the caller may
// then read what they stored, each at its index i. A row that ends its test early (Fatal) ends itself alone, and fails t.
// check reports to the t it is given, and shares nothing it writes with another row.
func Row[T any, R runner[R]](t R, items []T, name func(T) string, check func(t R, i int, item T)) {
	t.Helper()
	t.Run(group, func(t R) {
		for i, item := range items {
			t.Run(name(item), func(t R) {
				t.Parallel()
				check(t, i, item)
			})
		}
	})
}
