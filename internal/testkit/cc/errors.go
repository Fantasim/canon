package cc

import "errors"

// ErrBuild is NoAlloc's error for a link that fails or prints anything.
var ErrBuild = errors.New("cc: build failed")

// noToolMsg is the gate text of a missing compiler or binutil: the tool's name follows it.
const noToolMsg = "not on PATH: "
