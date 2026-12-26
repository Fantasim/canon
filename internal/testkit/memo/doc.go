// Package memo is the test helper that builds a value once per test binary and remembers how the
// build ended, a skip or a failure included, so no test package keeps its own copy (DECISIONS 718).
// A build waits for no parallel test slot: Building says which tests are running one.
package memo
