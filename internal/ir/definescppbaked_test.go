package ir_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

const (
	// cppDefinesEnum is a public enum a defines emit writes, so it has something to write (no definesEmpty).
	cppDefinesEnum   = "/// Kinds.\nenum Kind @cpp(defines: \"AK_\") {\n  /// One.\n  one\n}\n\n"
	cppNamespaceOpt  = "namespace: \"a\", "
	cppBakedDefsFile = "a/a.canon"
	cppBakedDefsSrc  = "package a\n\n/// The legacy defines.\nlet defs: table Define = load.defines(\"@features/a/legacy.h\", prefix: \"LVL_\")\n\n%semit cpp { out: \"@features/a\", %smode: %s }\n"
)

// TestDefinesTableUnderCppEmit is DECISIONS 655 (D-DEFINESCPPBAKED; CODEGEN.md §4.4; amends 180, 194) and 684: a load.defines table under a baked or a types cpp emit is E8012 at check, so the generator is never handed a value of no record (`malformed IR: value defs of no record`); a defines emit writes no code and accepts it.
func TestDefinesTableUnderCppEmit(t *testing.T) {
	e8012 := []diag.Code{diag.E8012.Def().Code}
	for _, row := range []struct {
		mode, enum, opts string
		want             []diag.Code
	}{
		{"baked", "", cppNamespaceOpt, e8012},
		{"types", "", cppNamespaceOpt, e8012},
		{"defines", cppDefinesEnum, "", []diag.Code{}},
	} {
		t.Run(row.mode, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, cppBakedDefsFile, fmt.Appendf(nil, cppBakedDefsSrc, row.enum, row.opts, row.mode))
			w.calls = w.fixtureCalls
			w.build(t)
			if got := worldCodes(w); !slices.Equal(got, row.want) {
				t.Errorf("mode %s: codes %v, want %v", row.mode, got, row.want)
			}
		})
	}
}

const (
	localDefsSrc = "package a\n\n/// The legacy defines.\nlocal let defs: table Define = load.defines(\"@features/a/legacy.h\", prefix: \"LVL_\")\n\nemit go { out: \"@features/a\", package: \"a\", mode: types }\n"
)

// TestLocalDefinesTableUnderGoTypes is DECISIONS 684: a `local` load.defines table emits nothing, so a types-mode go emit accepts it.
func TestLocalDefinesTableUnderGoTypes(t *testing.T) {
	w := newWorld(t)
	w.add(t, cppBakedDefsFile, []byte(localDefsSrc))
	w.calls = w.fixtureCalls
	w.build(t)
	if got := worldCodes(w); !slices.Equal(got, []diag.Code{}) {
		t.Errorf("codes %v, want none", got)
	}
}
