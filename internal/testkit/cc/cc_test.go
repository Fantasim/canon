package cc_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

const (
	trivialC   = "int canon_trivial(void);\nint canon_trivial(void) { return 0; }\n"
	trivialCXX = "extern \"C\" int canon_trivial();\nextern \"C\" int canon_trivial() { return 0; }\n"
	srcName    = "t.c"
	cxxName    = "t.cpp"
	filePerm   = 0o600
	optO2      = "-O2"
	optOs      = "-Os"
)

// write puts text at dir/name, failing t on error.
func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), filePerm); err != nil {
		t.Fatal(err)
	}
}

// CODEGEN.md §8a.11 CT-07: both compilers and the binutils are found on this machine.
func TestFind(t *testing.T) {
	tc := cc.Find(t)
	for name, path := range map[string]string{"gcc": tc.GCC, "clang": tc.Clang, "size": tc.Size, "nm": tc.NM, "readelf": tc.Readelf} {
		if path == "" {
			t.Errorf("%s not found", name)
		}
	}
}

// CODEGEN.md §8a.8 CS-34 and §8a.11 CT-07: every reference row, at -O2 and -Os, compiles a trivial C file warning-free.
func TestRowsCompile(t *testing.T) {
	rows := cc.Rows(t)
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		names = append(names, r.Name)
	}
	for _, want := range []string{"hosted gcc x86-64", "hosted clang x86-64", "freestanding clang x86-64", "freestanding clang i386",
		"freestanding clang powerpc", "freestanding clang cortex-m4", "freestanding gcc x86-64", "freestanding clang aarch64"} {
		if !slices.Contains(names, want) {
			t.Errorf("row %q missing from %v", want, names)
		}
	}
	for _, r := range rows {
		for _, opt := range []string{optO2, optOs} {
			t.Run(r.Name+opt, func(t *testing.T) {
				dir := t.TempDir()
				write(t, dir, srcName, trivialC)
				if obj := cc.Object(t, dir, r, srcName, opt); obj == "" {
					t.Error("no object")
				}
			})
		}
	}
}

// CODEGEN.md §8a.11 CT-07: hosted gcc and clang compile at C99, C11, C17 and C23; a header compiles as C++17 and C++20.
func TestStandardRows(t *testing.T) {
	std := cc.StandardRows(t)
	if want := 8; len(std) != want {
		t.Errorf("%d standard rows, want %d", len(std), want)
	}
	for _, r := range std {
		t.Run(r.Name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, srcName, trivialC)
			cc.Object(t, dir, r, srcName, optO2)
		})
	}
	for _, r := range cc.CXXRows(t) {
		t.Run(r.Name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, cxxName, trivialCXX)
			cc.Object(t, dir, r, cxxName, optO2)
		})
	}
}
