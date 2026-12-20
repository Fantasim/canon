package cppruntime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The open DECISIONS 716 allows and the files it is looked for in; a Windows child's line break.
const (
	jsonHeaderFile = "canon_runtime_json.h"
	crlf           = "\r\n"
	linuxOS        = "linux"
	anyOpen        = "fopen("
	msvcOpenBlock  = "#ifdef _MSC_VER\n    if (fopen_s(&f, path.c_str(), \"rb\") != 0) f = nullptr;\n#else\n    f = std::fopen(path.c_str(), \"rb\");\n#endif\n"
	cppGlob        = "*.cpp"
)

// TestReadFileOpensUnderMSVC proves DECISIONS 716 (CODEGEN.md §7.5a, §9) for the runtime texts and the drivers of testdata: every fopen is the std::fopen of DECISIONS 716's block, which opens the same path with fopen_s where _MSC_VER is defined, and canon_runtime_bin.h's ReadFile holds that block.
func TestReadFileOpensUnderMSVC(t *testing.T) {
	t.Parallel()
	if n := strings.Count(binText, msvcOpenBlock); n != 1 {
		t.Errorf("canon_runtime_bin.h.txt holds DECISIONS 716's open %d times, want once (ReadFile)", n)
	}
	texts := []struct{ name, text string }{{headerFile, headerText}, {jsonHeaderFile, jsonText}, {binHeaderFile, binText}}
	drivers, err := filepath.Glob(filepath.Join(sourceDir, cppGlob))
	if err != nil || len(drivers) == 0 {
		t.Fatalf("no driver under %s: %v", sourceDir, err)
	}
	for _, path := range drivers {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		texts = append(texts, struct{ name, text string }{path, string(data)})
	}
	for _, c := range texts {
		if opens, guarded := strings.Count(c.text, anyOpen), strings.Count(c.text, msvcOpenBlock); opens != guarded {
			t.Errorf("%s: %d fopen, %d of them in DECISIONS 716's #else", c.name, opens, guarded)
		}
	}
}

// TestUnixLines pins the reading of a child's output: on Windows, whose C runtime writes text-mode stdout's "\n" as "\r\n", each "\r\n" is read back as "\n" and a lone "\r" is the child's own; on any other host the output is kept as written.
func TestUnixLines(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ goos, in, want string }{
		{windowsOS, "0" + crlf + "-5e-324" + crlf, "0" + newline + "-5e-324" + newline},
		{windowsOS, "0 x" + crlf + "0 -" + newline, "0 x" + newline + "0 -" + newline},
		{windowsOS, "a\rb" + newline, "a\rb" + newline},
		{windowsOS, crlf + crlf, newline + newline},
		{windowsOS, "", ""},
		{linuxOS, "0" + crlf + "a\rb" + newline, "0" + crlf + "a\rb" + newline},
	} {
		if got := unixLines(c.in, c.goos); got != c.want {
			t.Errorf("unixLines(%q, %s) = %q, want %q", c.in, c.goos, got, c.want)
		}
	}
}
