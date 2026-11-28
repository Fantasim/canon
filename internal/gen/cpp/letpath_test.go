package cppgen_test

import (
	"strings"
	"testing"
)

const (
	// lpSrc is the let-path fixture: a baked package whose table field and keyed list a let path reaches, and a data and a types package holding refs into them.
	lpSrc  = "testdata/letpath/src"
	lpMain = "#include \"lib/lib.gen.h\"\n#include \"dat/dat.gen.h\"\n#include \"typ/typ.gen.h\"\n#include <cstdio>\nint main() {\n" +
		"    std::printf(\"failures: %d\\n\", lp::lib::conformance::RunLibConformance());\n    return 0;\n}\n"
)

// CODEGEN.md §5.8 (a collection a `let` path reaches, in any mode: no resolved getter, the key alone; the ruling of log-2026-11-22, DECISIONS 315, 481, 567): a ref through a let path into a table field is held as its String key, in the owner's baked emit and in a data and a types emit of another package; it was ::lp::lib::QId, which lib's baked header never declares. The three packages compile under -Werror with every compiler and the owner's conformance passes.
func TestLetPathRefsAreStringKeys(t *testing.T) {
	t.Parallel()
	files, err := buildFixture(lpSrc, lkBaked)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"lib/lib.gen.h", "dat/dat.gen.h", "typ/typ.gen.h"} {
		if h := string(files[p]); strings.Contains(h, "QId") {
			t.Errorf("%s names QId, which no header declares", p)
		}
	}
	dir, sources := stLayout(t, files, lpMain)
	for _, got := range buildAndRun(t, dir, sources) {
		if got != f32Failures {
			t.Errorf("conformance run: %s", got)
		}
	}
}
