package cgen_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
)

// driverTexts start the names of DriverSource's templates, a test program's text (CODEGEN.md §8a.11 CT-02).
const driverTexts = "driver"

var (
	verbPattern  = regexp.MustCompile(`%(\[[0-9]+\])?[sd]u?|"[^"]*"|\b[0-9][0-9A-Za-z]*|#[a-z]+`)
	identPattern = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
)

// code is a template's C code: its comment and directive lines left out (a directive's names are the plan's, through format verbs).
func code(text string) string {
	var kept []string
	for _, l := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(l); !strings.HasPrefix(t, "//") && !strings.HasPrefix(t, "#") {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "\n")
}

// DECISIONS 748 (6), CODEGEN.md §3.5 CN-08: every word the C templates write, their format verbs aside, is a C keyword or one of cruntime.Identifiers(), which holds every parameter and local word, so a define of none of them can rewrite generated C; the test driver's templates (driverTexts), which no emit writes, are not generated C.
func TestTemplateWords(t *testing.T) {
	known := map[string]bool{}
	for _, list := range [][]string{cruntime.Identifiers(), cruntime.C23Keywords(), cruntime.Cpp20Keywords()} {
		for _, w := range list {
			known[w] = true
		}
	}
	texts, err := filepath.Glob(filepath.Join("text", "*.txt"))
	if err != nil || len(texts) == 0 {
		t.Fatalf("no template: %v", err)
	}
	var unknown []string
	for _, path := range texts {
		if strings.HasPrefix(filepath.Base(path), driverTexts) {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range identPattern.FindAllString(verbPattern.ReplaceAllString(code(string(data)), ""), -1) {
			if !known[w] && !slices.Contains(unknown, w) {
				unknown = append(unknown, w)
			}
		}
	}
	if len(unknown) > 0 {
		t.Errorf("template words outside canon_c.h's identifiers: %v", unknown)
	}
}
