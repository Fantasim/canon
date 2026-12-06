package cppruntime

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Where the data goldens lie, relative to this package.
const (
	examplesDir  = "../../../../examples"
	cppGoldenDir = "../testdata"
	genCppSuffix = ".gen.cpp"
)

// byteOrderFaults are the reads BINARY.md §6.6 forbids: a pointer cast to an integer, a dereferenced integer cast, and a branch on the host's byte order.
var byteOrderFaults = []*regexp.Regexp{
	regexp.MustCompile(`reinterpret_cast<\s*(?:const\s+)?(?:std::)?u?int`),
	regexp.MustCompile(`\*\s*\(\s*(?:const\s+)?(?:std::)?u?int`),
	regexp.MustCompile(`__BYTE_ORDER|(?i:endian)`),
}

// memcpyCall is a memcpy's destination and source.
var memcpyCall = regexp.MustCompile(`memcpy\s*\(\s*([^,]+?)\s*,\s*([^,]+?)\s*,`)

// localAddress is the address of a named local.
var localAddress = regexp.MustCompile(`^&([A-Za-z_][A-Za-z0-9_]*)$`)

// byteOrderProblems lists the forbidden reads of C++ text, comments aside: each fault, and each memcpy whose source is not the address of a local integer (BINARY.md §6.6: a float is its integer copied into the float).
func byteOrderProblems(text string) []string {
	code := Code(text)
	var out []string
	for _, re := range byteOrderFaults {
		out = append(out, re.FindAllString(code, -1)...)
	}
	for _, m := range memcpyCall.FindAllStringSubmatch(code, -1) {
		src := localAddress.FindStringSubmatch(m[2])
		if src == nil || !regexp.MustCompile(`\bu?int(?:8|16|32|64)_t\s+`+src[1]+`\b`).MatchString(code) {
			out = append(out, m[0])
		}
	}
	return out
}

// scanFindsFaults holds the scan to what it must find, and to what it must let pass.
func scanFindsFaults(t *testing.T) {
	t.Helper()
	for _, bad := range []string{
		"x = *reinterpret_cast<const uint32_t*>(p);", "x = *(uint64_t*)p;", "std::memcpy(&x, p + 4, 4);",
		"#if __BYTE_ORDER == 1", "if constexpr (std::endian::native == std::endian::big) {}",
		"double d; std::memcpy(&d, &f, 8); float f;",
	} {
		if len(byteOrderProblems(bad)) == 0 {
			t.Errorf("%q passes the scan", bad)
		}
	}
	good := "uint64_t u = Le64(p); double v; std::memcpy(&v, &u, sizeof v); // endian *(uint32_t*)"
	if got := byteOrderProblems(good); len(got) != 0 {
		t.Errorf("%q fails the scan: %v", good, got)
	}
}

// TestBinRuntimeByteOrder proves BINARY.md §6.6 (A21) for canon_runtime_bin.h.txt and every generated .gen.cpp golden: no pointer cast to an integer, no memcpy from file bytes, no host byte-order branch.
func TestBinRuntimeByteOrder(t *testing.T) {
	t.Parallel()
	scanFindsFaults(t)
	if binText == "" {
		t.Fatal("canon_runtime_bin.h.txt is empty")
	}
	for _, p := range byteOrderProblems(binText) {
		t.Errorf("canon_runtime_bin.h.txt: %s", p)
	}
	for _, root := range []string{examplesDir, cppGoldenDir} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, genCppSuffix) {
				return err
			}
			data, err := os.ReadFile(path)
			for _, p := range byteOrderProblems(string(data)) {
				t.Errorf("%s: %s", path, p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
