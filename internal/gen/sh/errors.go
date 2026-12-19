package shgen

import "errors"

// What Generate refuses instead of writing a file: an emit not its own, or what stage E should have refused (SHELL.md SH-13-SH-17, SH-25), a defect as jsongen.ErrValues is.
var (
	// ErrEmit is a nil package or emit, an emit whose target is neither bash nor env, or one without a file name.
	ErrEmit = errors.New("shgen: not a bash or env emit")
	// ErrNames is a name plan holding a problem stage E reports (E8005 shell, E8011 shellName, derived, shellReserved).
	ErrNames = errors.New("shgen: the shell name plan has a problem")
	// ErrForm is a value the plan's shell form cannot hold: a value of another shape than its type, or a collection in an env file.
	ErrForm = errors.New("shgen: a value has no shell form")
	// ErrString is a string stage E refuses: U+0000, an empty bash key, a string rule B refuses or an env line past 65,535 bytes.
	ErrString = errors.New("shgen: a string stage E refuses")
)
