package cppgen

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// formatMinMax is an unparenthesised qualified min or max call in a generator source (CODEGEN.md §7.4).
var formatMinMax = regexp.MustCompile(`::(min|max)\(`)

// TestGeneratorMinMaxParenthesised proves CODEGEN.md §7.4: no gen/cpp format string emits a bare ::min( or ::max(.
func TestGeneratorMinMaxParenthesised(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no sources: %v", err)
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
