package config

// RequireShellEnv, when set, fails testkit/shell's tool gate (bash, dash, node) instead of
// skipping the test; busybox stays an optional row whatever its value.
const RequireShellEnv = "CANON_REQUIRE_SHELL"
