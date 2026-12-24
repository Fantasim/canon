// Package fixture builds project fixtures on disk for tests: a temporary copy of the renames
// example, with what it imports, that a rename test may rewrite freely, and Project, a temporary
// copy of any project directory of the module, for a test that builds it from disk. BuildInputs,
// TestInputs and FileInput are for a test that starts a child process: they make what it reads an
// input of the test's cached result, which go test would otherwise keep when it changes. AskMake is what a makefile
// expands a text to, for a test that holds the Makefile and Go code together.
package fixture
