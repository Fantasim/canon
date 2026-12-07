package ir_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

const (
	cppBakedDefsFile = "a/a.canon"
	cppBakedDefsSrc  = "package a\n\n/// The legacy defines.\nlet defs: table Define = load.defines(\"@features/a/legacy.h\", prefix: \"LVL_\")\n\nemit cpp { out: \"@features/a\", namespace: \"a\", mode: %s }\n"
)

// TestDefinesTableUnderCppEmit is DECISIONS 655 (D-DEFINESCPPBAKED; CODEGEN.md §4.4; amends 180, 194): a load.defines table under a baked cpp emit is E8012 at check, so the generator is never handed a value of no record (`malformed IR: value defs of no record`); a types emit writes no values and accepts it.
func TestDefinesTableUnderCppEmit(t *testing.T) {
	e8012 := []diag.Code{diag.E8012.Def().Code}
	for _, row := range []struct {
		mode string
		want []diag.Code
	}{
		{"baked", e8012},
		{"types", []diag.Code{}},
	} {
		t.Run(row.mode, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, cppBakedDefsFile, fmt.Appendf(nil, cppBakedDefsSrc, row.mode))
			w.calls = w.fixtureCalls
			w.build(t)
			if got := worldCodes(w); !slices.Equal(got, row.want) {
				t.Errorf("mode %s: codes %v, want %v", row.mode, got, row.want)
			}
		})
	}
}
