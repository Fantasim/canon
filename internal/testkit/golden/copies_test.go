package golden

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// copiesCppSources are the C++ sources of the copies of features.copies and features.copies.base
// under examples/features/copies/expected/, two per owning root.
var copiesCppSources = []string{
	"copies/out/cpp/base/base.gen.cpp", "copies/out/cpp/copies/copies.gen.cpp",
	"sovcommon/copies/cpp/base/base.gen.cpp", "sovcommon/copies/cpp/copies/copies.gen.cpp",
}

// CODEGEN.md §2.8, DECISIONS 229: each C++ copy compiles where it lies, including its sibling copy.
func TestCopiesCppCompiles(t *testing.T) {
	t.Parallel()
	expected := filepath.Join(examplesDir, "features", "copies", "expected")
	compilers, include := cxx.Toolchain(t)
	dir := t.TempDir()
	var wg sync.WaitGroup
	for n, src := range copiesCppSources {
		for _, cc := range compilers {
			for i, mode := range cxx.Modes {
				obj := filepath.Join(dir, fmt.Sprintf("%s-%d-%d.o", filepath.Base(cc), n, i))
				flags := slices.Concat(cxx.Flags, mode, []string{"-I", include, "-c", "-o", obj})
				wg.Go(func() { compileOne(t, cc, flags, filepath.Join(expected, filepath.FromSlash(src))) })
			}
		}
	}
	wg.Wait()
}

// compileOne compiles src with cc and flags, -Werror included.
func compileOne(t *testing.T, cc string, flags []string, src string) {
	t.Helper()
	args := append(flags, src)
	if out, err := cxx.Compile(exec.Command(cc, args...)); err != nil {
		t.Errorf("%s %s: %v\n%s", filepath.Base(cc), src, err, out)
	}
}
