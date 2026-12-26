// Package each is the test helper that checks a table's rows in parallel subtests: a loop over
// hundreds of independent rows takes the machine's cores instead of one. Inside a build that tests
// share (testkit/memo), All does it on plain goroutines.
package each
