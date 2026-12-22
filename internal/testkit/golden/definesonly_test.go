package golden

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// definesOnlyUnit includes the one header features.definesonly writes and uses its macros.
const definesOnlyUnit = "#include \"definesonly.defines.gen.h\"\n\n" +
	"static_assert(DO_MAIN == 1 && DO_SETTINGS == 2, \"the enum's defines\");\n" +
	"static_assert(DEFINESONLY_MAX_WINDOW == 2, \"the unprefixed const's define\");\n" +
	"int main() { return DO_MAIN + DEFINESONLY_MAX_WINDOW; }\n"

// CODEGEN.md §2.1, DECISIONS 569: the defines header of features.definesonly compiles in every toolchain and mode.
func TestDefinesOnlyCppCompiles(t *testing.T) {
	t.Parallel()
	header := filepath.Join(examplesDir, "features", "definesonly", "expected", "definesonly", "out", "definesonly.defines.gen.h")
	data, err := os.ReadFile(header)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	unit := filepath.Join(dir, "unit.cpp")
	if err := os.WriteFile(filepath.Join(dir, "definesonly.defines.gen.h"), data, filePerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unit, []byte(definesOnlyUnit), filePerm); err != nil {
		t.Fatal(err)
	}
	compilers, include := cxx.Toolchain(t)
	obj := filepath.Join(dir, "out.o")
	for _, cc := range compilers {
		for _, mode := range cxx.Modes {
			flags := append(append(append([]string(nil), cxx.Flags...), mode...), "-I", include, "-c", "-o", obj)
			compileOne(t, cc, flags, unit)
		}
	}
}
