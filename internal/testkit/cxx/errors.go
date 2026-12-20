package cxx

import "errors"

// errOutputSet is Compile's error for a command whose Stdout or Stderr is already set.
var errOutputSet = errors.New("cxx: Stdout or Stderr already set")

// droppedFmt is the text of a row dropped for failing the trivial C++17 build: compiler, then its output.
const droppedFmt = "%s: cannot build a trivial C++17 program with the package's flags; row dropped:\n%s"

// noteFmt is the text of a kept row's probe output: compiler, then what it printed (a failed cleanup, say).
const noteFmt = "%s: probe output:\n%s"

// cleanupFmt is the line a probe's output gains when its directory cannot be removed.
const cleanupFmt = "\nprobe directory not removed: %v"
