package shell

import "errors"

// ErrNoNewline is ReadEnv's error for a file whose last line has no \n.
var ErrNoNewline = errors.New("shell: env line without a newline")

// ErrNoSeparator is ReadEnv's error for a line without an =.
var ErrNoSeparator = errors.New("shell: env line without =")

// ErrEmptyName is ReadEnv's error for a line whose name is empty.
var ErrEmptyName = errors.New("shell: env line with an empty name")

var (
	errSetOutput = errors.New("shell: malformed set output")
	errDump      = errors.New("shell: malformed variable dump")

	errParseEnvOutput = errors.New("shell: malformed util.parseEnv output")
	errNotOnPath      = errors.New("shell: tool not on PATH")
	errOldBash        = errors.New("shell: bash older than 4.2")
	errNotBusybox     = errors.New("shell: not BusyBox")
)
