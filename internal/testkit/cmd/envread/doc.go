// Command envread reads an env file with the Go reference reader of rule B (SHELL.md SH-23,
// internal/testkit/shell.ReadEnv) and prints every name and value, each followed by a NUL. It is
// the reader tools/realdata-compile.sh runs on each env file it builds. Exit 0 on success, 1 when the
// file cannot be read or is not an env file, 2 on a usage error.
//
//	envread FILE
package main
