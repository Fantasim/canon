package shell

import "errors"

// ErrNoNewline is ReadEnv's error for a file whose last line has no \n.
var ErrNoNewline = errors.New("shell: env line without a newline")

// ErrNoSeparator is ReadEnv's error for a line without an =.
var ErrNoSeparator = errors.New("shell: env line without =")

// ErrNoMarker is ReadEnv's error for a file whose line 1 is not SH-05's marker line.
var ErrNoMarker = errors.New("shell: env file without its marker line")

// ErrEmptyName is ReadEnv's error for a line whose name is empty.
var ErrEmptyName = errors.New("shell: env line with an empty name")

var (
	errSetOutput = errors.New("shell: malformed set output")
	errDump      = errors.New("shell: malformed variable dump")

	errParseEnvOutput = errors.New("shell: malformed util.parseEnv output")
	errNoParseEnv     = errors.New("shell: node without util.parseEnv")
	errRemoved        = errors.New("shell: the file removed variables")
	errWaitDelay      = errors.New("shell: a process outlived the shell holding its output")
	errNotOnPath      = errors.New("shell: tool not on PATH")
	errOldBash        = errors.New("shell: bash older than 4.2")
	errNotBusybox     = errors.New("shell: not BusyBox")
	errNotPOSIXHost   = errors.New("shell: on windows Git for Windows' MSYS shells are not POSIX hosts (SH-26)")
)
