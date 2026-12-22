package benchkit

import "errors"

// ErrSignaled is a command killed by a signal (an OOM kill); errBadReport a helper report that is
// not three numbers; errCommandSet a command whose fields Measured would overwrite; errNoModule a
// working directory under no go.mod.
var (
	// errBound is a shape the lower bound of CM-02 cannot count.
	errBound      = errors.New("the lower bound cannot count this shape")
	ErrSignaled   = errors.New("the command was killed by a signal")
	errBadReport  = errors.New("the RSS helper's report is malformed")
	errCommandSet = errors.New("the command already sets its output, environment, extra files or SysProcAttr")
	errNoModule   = errors.New("no go.mod above the working directory")
)
