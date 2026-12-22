// Package cxx finds the C++ toolchain a generated-code compile test needs (a compiler, g++ or
// clang++, and nlohmann/json) and names the flags and exception modes every such test compiles
// with. Compilers and Toolchain skip a test whose toolchain is missing, or fail it under
// CANON_REQUIRE_CXX; clang++ gets a second, libc++ row where installed (libcxx.go). MSVC's flags
// (msvc.go) are only constructed, never run. Combined, Output, Compile and Hold bound, with one
// semaphore, how many compiler processes run at once (CANON_CXX_SLOTS overrides its size); Compile
// reuses kept results where CANON_CXX_CACHE names a directory (cxxcache), CompileFresh never does.
// A row that cannot build a trivial C++17 program is dropped (a failure under CANON_REQUIRE_CXX);
// IsClang and SanitizersLink probe a compiler once per process. ExactnessSets names the
// float-exactness flag sets; FMAHost and V3Host probe the CPU for them.
package cxx
