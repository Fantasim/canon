package cppgen

import (
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestIntLitLongLong proves DECISIONS 717: an Int value v with -2^63 < v < -2^31 + 1 is its decimal text and LL; every other value as before, the int64 limits the runtime's constants (CONFORMANCE.md §7.2).
func TestIntLitLongLong(t *testing.T) {
	for _, c := range []struct {
		v    int64
		want string
	}{
		{0, "0"},
		{-1, "-1"},
		{math.MaxInt32, "2147483647"},
		{math.MaxInt32 + 1, "2147483648"},
		{math.MaxUint32 + 1, "4294967296"},
		{math.MinInt32 + 1, "-2147483647"},
		{math.MinInt32, "-2147483648LL"},
		{math.MinInt32 - 1, "-2147483649LL"},
		{-(math.MaxUint32 + 1), "-4294967296LL"},
		{math.MinInt64 + 1, "-9223372036854775807LL"},
		{math.MinInt64, "canon::kIntMin"},
		{math.MaxInt64, "canon::kIntMax"},
	} {
		if got := intLit(c.v); got != c.want {
			t.Errorf("intLit(%d) = %q, want %q", c.v, got, c.want)
		}
	}
}

// TestDefineIntLongLong proves DECISIONS 717 in a defines header (CODEGEN.md §7.9): a value below -2^31 + 1 carries LL, the smallest int64 stays an expression, since that header includes no runtime.
func TestDefineIntLongLong(t *testing.T) {
	for _, c := range []struct {
		v    int64
		want string
	}{
		{math.MinInt32 + 1, "-2147483647"},
		{math.MinInt32, "-2147483648LL"},
		{math.MinInt64 + 1, "-9223372036854775807LL"},
		{math.MinInt64, "(-9223372036854775807 - 1)"},
		{math.MaxInt64, "9223372036854775807"},
		{math.MaxInt32 + 1, "2147483648"},
	} {
		if got := defineInt(c.v); got != c.want {
			t.Errorf("defineInt(%d) = %q, want %q", c.v, got, c.want)
		}
	}
}

// msvcOpen is DECISIONS 716's open: fopen_s where _MSC_VER is defined, std::fopen on the same path elsewhere.
var (
	plainOpen = regexp.MustCompile(`std::fopen\(`)
	msvcOpen  = regexp.MustCompile(`#ifdef _MSC_VER\n[^\n]*\bfopen_s\(&f, ([^,]+), "rb"\)[^\n]*\n#else\n[^\n]*= std::fopen\(([^,]+), "rb"\);\n#endif\n`)
)

// TestFileOpensUnderMSVC proves DECISIONS 716 for the C++ this package writes or tests with outside its runtime: the binary driver and every harness open a file through fopen_s under _MSC_VER and std::fopen elsewhere, on the same path.
func TestFileOpensUnderMSVC(t *testing.T) {
	if !msvcOpen.MatchString(binDriverText) || !strings.Contains(binDriverText, `fopen_s(&f, path.c_str(), "rb")`) {
		t.Errorf("text/bin_driver.txt opens its file without fopen_s under _MSC_VER")
	}
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"text", "testdata"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && path == filepath.Join("testdata", "golden"): // the generated outputs: their runtime is internal/gen/cpp/runtime's
				return filepath.SkipDir
			case !d.IsDir():
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	opens := 0
	for _, name := range files {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		plain := len(plainOpen.FindAllStringIndex(text, -1))
		guarded := msvcOpen.FindAllStringSubmatch(text, -1)
		for _, m := range guarded {
			if m[1] != m[2] {
				t.Errorf("%s: fopen_s opens %s, std::fopen %s", name, m[1], m[2])
			}
		}
		if plain != len(guarded) {
			t.Errorf("%s: %d std::fopen, %d of them in DECISIONS 716's #else", name, plain, len(guarded))
		}
		opens += plain
	}
	if opens == 0 {
		t.Fatal("no file of the package opens a file: the scan reads nothing")
	}
}
