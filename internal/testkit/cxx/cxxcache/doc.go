// Package cxxcache remembers what a successful C or C++ compile wrote, so a test binary whose generated sources did not
// change reuses the object or the program instead of compiling it again.
//
// A result is found by content: the compiler's identity, the arguments, the environment a compiler reads, and the bytes of
// every file the compile read, each named by the compiler and the linker themselves. A failure is never kept, nor a result
// naming its directory; a command with an argument the package does not know runs as if there were no cache. The module's
// root is a token, so two checkouts share results. What lies outside it and the temporary directory is read once per
// process. It serves Linux hosts, whose linkers can name what they read.
package cxxcache
