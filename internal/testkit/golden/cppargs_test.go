package golden

import (
	"slices"
	"testing"
)

// IMPLEMENTATION-PLAN §7.8 (nlohmann/json among the CI toolchains), DECISIONS 718 (the require gate): every driver build passes the nlohmann/json directory the testkit found (CANON_NLOHMANN_INCLUDE on macOS), which the generated runtime includes.
func TestCppDriverArgsHoldTheNlohmannInclude(t *testing.T) {
	cb := cppBuild{cc: "g++", dir: argsDir, sources: []string{argsSource}, include: argsInclude}
	args := cb.args(argsBin)
	i := slices.Index(args, argsInclude)
	if i < 1 || args[i-1] != "-I" {
		t.Errorf("args %v lack -I %s", args, argsInclude)
	}
}

const (
	argsDir     = "/work/cpp"
	argsSource  = "a/a.gen.cpp"
	argsBin     = "/work/cpp/a.bin"
	argsInclude = "/opt/homebrew/include"
)
