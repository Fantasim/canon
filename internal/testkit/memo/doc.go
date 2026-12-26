// Package memo is the test helper that builds a value once per test binary and remembers how the
// build ended, a skip or a failure included, so no test package keeps its own copy (DECISIONS 718).
// A build makes its parts on plain goroutines (testkit/each.All), never as parallel subtests, which wait for a slot that
// the tests waiting for the build may all hold (DECISIONS 801). each.Row in a build fails at once; a parallel t.Run
// written by hand in one, or a Row in a build that is not this package's, is not caught: the author's rule.
package memo
