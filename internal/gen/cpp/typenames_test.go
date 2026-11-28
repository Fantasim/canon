package cppgen_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

const (
	tnSrc  = "testdata/typenames/src"
	tnMain = "#include \"n/n.gen.h\"\n#include <cstdio>\nint main() {\n" +
		"    std::printf(\"failures: %d\\n\", tn::n::conformance::RunNConformance());\n    return 0;\n}\n"
)

// CODEGEN.md §3.4, §5.10 (a C++ verbatim position is escaped where C++ reserves it): a parameter named like a type generated code writes unqualified (size_t, int64_t, uint8_t, uint32_t, uint64_t) of a lookup or a translated fn builds under -Werror with every compiler and passes its vectors; it was `error: 'size_t' does not name a type`.
func TestParametersNamedLikeCppTypes(t *testing.T) {
	t.Parallel()
	files, err := buildFixtureAccepting(tnSrc, lkBaked, diag.W1003.Def().Code)
	if err != nil {
		t.Fatal(err)
	}
	dir, sources := stLayout(t, files, tnMain)
	for _, got := range buildAndRun(t, dir, sources) {
		if got != f32Failures {
			t.Errorf("conformance run: %s", got)
		}
	}
}
