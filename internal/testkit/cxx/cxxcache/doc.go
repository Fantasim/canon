// Package cxxcache remembers what a successful C or C++ compile wrote, so a test binary whose generated sources did not
// change reuses the object or the program instead of compiling it again.
//
// A result is found by content: the compiler's identity, the arguments, the environment a compiler reads, and the bytes of
// every file the compile read, each named by the compiler and the linker themselves. The identity holds each program the
// driver runs and each shared library those load, not the time of a directory: a package update that touches none of them
// keeps every result. A file that appears where a search would now find it first misses: the names read are looked up again
// in every directory searched. A failure is never kept, nor a result naming its directory; a command with an argument the
// package does not know, or whose programs it cannot follow, runs as if there were no cache. The module's root is a token,
// so two checkouts share results. It serves Linux hosts, whose linkers can name what they read.
package cxxcache
