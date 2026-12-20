// Package shell is the test harness of the bash and env emit targets (spec/SHELL.md). Find locates
// bash (4.2 or later), dash, busybox and node (with util.parseEnv), logs each version, and skips a
// test whose tool is missing, or fails it under CANON_REQUIRE_SHELL (busybox is an optional row). On windows bash, dash and busybox are refused as not found
// (DECISIONS 718).
// ReadEnv is the Go reference reader of rule B (SH-23). Source runs a file in a real shell under an
// empty environment and returns the variables it defined and removed, by the difference of two
// runs: a variable reset to its own default value, and the ignore list's dynamic names (RANDOM,
// SECONDS, LINENO), are invisible to it; SH-17's reserved names (stage E) cover them. ParseEnv
// reads env files with node's util.parseEnv.
package shell
