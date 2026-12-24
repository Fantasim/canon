package config

// ShellsSumEnv, TypeScriptSumEnv and CompilersSumEnv hold a sum of bash, dash, busybox and node; of node, the TypeScript
// compilers and their libraries; of the C and C++ compilers. The Makefile's test and goldens-check set them.
const (
	ShellsSumEnv     = "CANON_SHELLS_SUM"
	TypeScriptSumEnv = "CANON_TYPESCRIPT_SUM"
	CompilersSumEnv  = "CANON_COMPILERS_SUM"
)
