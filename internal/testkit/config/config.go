package config

import "os"

// Shells is the sum of the shells and node; a test that runs one reads it, so that another one runs the test again.
func Shells() string { return os.Getenv(ShellsSumEnv) }

// TypeScript is Shells for node and the TypeScript compilers.
func TypeScript() string { return os.Getenv(TypeScriptSumEnv) }

// Compilers is Shells for the C and C++ compilers.
func Compilers() string { return os.Getenv(CompilersSumEnv) }
