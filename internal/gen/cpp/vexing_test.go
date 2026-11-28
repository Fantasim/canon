package cppgen_test

import "testing"

const (
	vxSrc  = "testdata/vexing/src"
	vxMain = "#include \"v/v.gen.h\"\n#include <cstdio>\nint main() {\n" +
		"    std::printf(\"failures: %d\\n\", vx::v::conformance::RunVConformance());\n    return 0;\n}\n"
)

// CODEGEN.md §5.10, §9 (-Werror): a String local that is one interpolation is initialised with `=`, never `std::string x(std::string(a));`, which declares a function (-Wvexing-parse); built from Canon source, compiled under -Werror with g++ and clang++, and its vectors pass.
func TestStringLocalsAreNotFunctionDeclarations(t *testing.T) {
	t.Parallel()
	files, err := buildFixture(vxSrc, lkBaked)
	if err != nil {
		t.Fatal(err)
	}
	dir, sources := stLayout(t, files, vxMain)
	for _, got := range buildAndRun(t, dir, sources) {
		if got != f32Failures {
			t.Errorf("conformance run: %s", got)
		}
	}
}
