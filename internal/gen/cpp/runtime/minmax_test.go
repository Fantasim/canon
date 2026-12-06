package cppruntime

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// bareMinMax is a call of a qualified min or max whose name is not itself parenthesised: `(std::min)(a, b)` and `(std::numeric_limits<T>::max)()` pass, `std::min(a, b)` and `T::max()` do not (CODEGEN.md §7.4: a TU defining function-like min/max macros compiles).
var bareMinMax = regexp.MustCompile(`::(min|max)\s*\(`)

const (
	textGlob   = "*.h.txt"
	libcxxName = "libcxx"
	macroLines = "#define min(a, b) (a)\n#define max(a, b) (b)\n"
)

// TestRuntimeMinMaxParenthesised proves CODEGEN.md §7.4: no runtime text calls a qualified min or max unparenthesised.
func TestRuntimeMinMaxParenthesised(t *testing.T) {
	files, err := filepath.Glob(textGlob)
	if err != nil || len(files) == 0 {
		t.Fatalf("no runtime texts: %v", err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), newline) {
			if bareMinMax.MatchString(line) {
				t.Errorf("%s:%d: unparenthesised min/max: %s", f, i+1, strings.TrimSpace(line))
			}
		}
	}
}

// TestRuntimeUnderMinMaxMacros proves CODEGEN.md §7.4: a TU defining function-like min/max macros before each runtime header compiles on every toolchain row.
func TestRuntimeUnderMinMaxMacros(t *testing.T) {
	rows, include := cxx.Toolchain(t)
	if !slices.ContainsFunc(rows, func(row string) bool { return strings.Contains(name(row), libcxxName) }) {
		t.Log("no clang++ -stdlib=libc++ row on this host: the failing-first row was missing")
	}
	for _, header := range []string{headerFile, "canon_runtime_json.h", binHeaderFile} {
		for _, compiler := range rows {
			t.Run(name(compiler)+"/"+header, func(t *testing.T) {
				dir := binScratch(t)
				if err := os.WriteFile(filepath.Join(dir, "canon_runtime_json.h"), []byte(JSON), filePerm); err != nil {
					t.Fatal(err)
				}
				src := macroLines + "#include \"" + header + "\"\nint main() { return 0; }\n"
				if err := os.WriteFile(filepath.Join(dir, "macro_main.cpp"), []byte(src), filePerm); err != nil {
					t.Fatal(err)
				}
				build(t, dir, compiler, "macro_main.cpp", std17, "-I"+include)
			})
		}
	}
}
