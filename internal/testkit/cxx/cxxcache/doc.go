// Package cxxcache remembers what a successful C or C++ compile wrote, so a test binary whose generated sources did not
// change reuses it. A result is found by content: the arguments, the environment, the bytes of every file read, each name
// looked up again wherever it is searched, and each program the compiler runs with the libraries those load. A failure is
// never kept, nor a result naming its directory; a command the package cannot follow runs untouched. Linux hosts only.
// gcc is made to name a system header by the path it was found by, which __FILE__ in it then is, not a shorter one behind a link.
//
// Not seen: one file under two names, or two of equal bytes, that a #pragma once takes for one; a file that could not be read and now can; the tool of a
// script tool; a tool in a temporary directory changed within one process; the order of the loader's cache, whose digest would empty this one at every
// package update; a __has_include pasted from three parts or more, or whose header another macro renames, from a #define or inside a parenthesis a macro
// opens, or holds "defined" and a blank (asked for under a wrong name); a directive cut in two strings of an asm.
package cxxcache
