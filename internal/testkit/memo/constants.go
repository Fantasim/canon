package memo

// The ways a memoized build ends; the zero value is a build that did not finish.
const (
	failed outcome = iota
	skipped
	built
)

// subtestSep parts a subtest's name from its test's.
const subtestSep = "/"

// The messages a later caller ends with: what was not built, then the test that ran the build.
const (
	skippedFormat = "%s: skipped, as in %s, whose log says why"
	failedFormat  = "%s: did not build, as in %s, which says why"
)
