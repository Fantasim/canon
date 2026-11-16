// Command vectorgen writes the conformance scale probe: one translated function with -n captured
// test calls, as a free function (-recv 0) or as a method over -recv receivers, emitting Go, C++
// and TypeScript. The same flags always write the same bytes. -out must be absent or empty.
//
//	go run ./internal/testkit/cmd/vectorgen -n 5000 -recv 0 -out probe/
package main
