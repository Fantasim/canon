package cppgen_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

var lmWant = "failures: 0\noutside=0 [" + string(diag.E8304.Def().Code) + "]\n"

const (
	lmSrc = "testdata/listmatch/src"
	// lmMain runs the conformance vectors (the evaluator's answers), then reaches E8304's default through a value that is no member of T under a handler that returns: the match yields the empty list.
	lmMain = "#include \"m/m.gen.h\"\n#include <cstdio>\n#include <string>\n#include <vector>\n" +
		"namespace { std::string g_codes; void Record(std::string_view code, std::string_view) { g_codes += std::string(code); } }\n" +
		"int main() {\n    std::printf(\"failures: %d\\n\", lm::m::conformance::RunMConformance());\n" +
		"    canon::SetEvalErrorHandler(&Record);\n    const std::vector<int64_t> xs{1, 2}, ys{5};\n" +
		"    const int64_t got = lm::m::ViaMatch(static_cast<lm::m::T>(7), xs, ys);\n" +
		"    std::printf(\"outside=%lld [%s]\\n\", static_cast<long long>(got), g_codes.c_str());\n    return 0;\n}\n"
)

// CODEGEN.md §5.10, §9, CONFORMANCE.md §2.4 (DECISIONS 19): a match expression whose arms are lists returns `const std::vector<T>&`, so its E8304 default returns a reference to a function-local static empty vector, never to a temporary: from Canon source, in baked and data mode, it compiles under -Werror on g++ and clang++ (it was -Wreturn-local-addr / -Wreturn-stack-address), every vector the evaluator computed passes, and a value that is no member of the enum, under a handler that returns, signals E8304 once and gives the empty list.
func TestListValuedMatchDefaultIsNoTemporary(t *testing.T) {
	for _, mode := range stModes {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			files, err := buildFixture(lmSrc, mode)
			if err != nil {
				t.Fatal(err)
			}
			dir, sources := stLayout(t, files, lmMain)
			compilers, include := cxx.Toolchain(t)
			var mu sync.Mutex
			var wg sync.WaitGroup
			for _, cc := range compilers {
				for i, set := range cxx.RunSets(cc) {
					units, plain := splitDecoders(sources)
					b := build{cc: cc, include: include, bin: filepath.Join(dir, exe(fmt.Sprintf("%s-%d", filepath.Base(cc), i))), dir: dir, mode: set, sources: units, plain: plain}
					wg.Go(func() {
						out, err := buildOne(b, nil)
						mu.Lock()
						defer mu.Unlock()
						if err != nil {
							t.Error(err)
						} else if out != lmWant {
							t.Errorf("%s %s: %q, want %q", filepath.Base(cc), strings.Join(set, " "), out, lmWant)
						}
					})
				}
			}
			wg.Wait()
		})
	}
}
