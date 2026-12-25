// Package ppc is a small interpreter of 32-bit big-endian PowerPC, for tests alone: it runs a static ELF file that
// clang builds for powerpc without floating-point registers, on any host, with the standard streams, the files, the
// memory and the number of steps the caller gives it. It knows what those programs use and nothing else: an instruction,
// a special register or a system call it does not know stops the run with an error that names it and its address, and
// so does a load or a store outside the program's segments, heap and stack. A Toolchain builds such a program with
// testkit/cc's compile and a freestanding C library of its own.
package ppc
