// Package shell is the test harness of the bash and env emit targets (spec/SHELL.md). Find locates
// bash (4.2 or later), dash, busybox and node on PATH, logs each version, and skips the test when
// one is missing, or fails it under CANON_REQUIRE_SHELL (busybox is an optional row: absent, its
// row alone skips, under the switch too). ReadEnv is the Go reference reader of rule B (SH-23).
// Source runs a bash file in a real shell under an empty environment and returns the variables it
// defined; ParseEnv reads env files with node's util.parseEnv. The package imports nothing of the
// compiler.
package shell
