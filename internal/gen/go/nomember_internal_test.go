package gogen

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/ir"
)

// TestE8304Message: ir.NoMemberFailure, the one renderer every target's match default shares, renders testdata/findings/E8304_1.txtar's findings.txt exactly (CODEGEN.md §5.10; ERRORS.md §1.6).
func TestE8304Message(t *testing.T) {
	paths, err := filepath.Glob("testdata/findings/E8304_*.txtar")
	if err != nil || len(paths) == 0 {
		t.Fatalf("glob testdata/findings/E8304_*.txtar: %v", err)
	}
	for _, p := range paths {
		a, err := txtar.ParseFile(p)
		if err != nil {
			t.Fatal(err)
		}
		want := findingsOf(a)
		code, msg := ir.NoMemberFailure("a.Tone", "a.level")
		got := "panic: " + code + ": " + msg + "\n"
		if got != want {
			t.Errorf("%s: ir.NoMemberFailure = %q, want %q", p, got, want)
		}
	}
}
