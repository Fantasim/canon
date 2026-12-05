package cppgen

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// formatMinMax is an unparenthesised qualified min or max call in a generator source (CODEGEN.md §7.4).
var formatMinMax = regexp.MustCompile(`::(min|max)\s*\(`)

// TestGeneratorMinMaxParenthesised proves CODEGEN.md §7.4: no gen/cpp format string emits a bare ::min( or ::max(.
func TestGeneratorMinMaxParenthesised(t *testing.T) {
	files := []string{}
	for _, pattern := range []string{"*.go", "text/*.txt", "text/input/*.txt"} {
		found, err := filepath.Glob(pattern)
		if err != nil || len(found) == 0 {
			t.Fatalf("no sources for %s: %v", pattern, err)
		}
		files = append(files, found...)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if formatMinMax.MatchString(line) {
				t.Errorf("%s:%d: unparenthesised min/max: %s", f, i+1, strings.TrimSpace(line))
			}
		}
	}
}
