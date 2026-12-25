package ppc

import "errors"

// The reasons Load and Run give. Each is wrapped with what and where.
var (
	// ErrProgram is a file Load cannot run: not a static big-endian ELF32 PowerPC executable.
	ErrProgram = errors.New("ppc: not a static big-endian 32-bit PowerPC executable")
	// errUnknown is an instruction, a special register or a system call the interpreter does not know.
	errUnknown = errors.New("ppc: unknown")
	// ErrFault is a load, a store or a fetch outside the program's segments, heap and stack.
	ErrFault = errors.New("ppc: access outside memory")
	// errSteps is a run that passed its step limit.
	errSteps = errors.New("ppc: step limit")
	// errUndefined is an operation whose result the architecture leaves undefined.
	errUndefined = errors.New("ppc: undefined result")
	// errConfig is a Config that cannot hold the program.
	errConfig = errors.New("ppc: memory too small")
)
