package tsgen_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

// CODEGEN.md §8, CONFORMANCE.md §2.2: a double Float negation is not a decrement and a converted conditional keeps its parentheses; the module type-checks strict and its conformance run (against the evaluator's vectors) passes under node.
func TestUnaryParenthesized(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	src := t.TempDir()
	paths := writeOutputs(t, src, rangeWorld(t, "unary_paren").generate(t))
	for _, p := range paths {
		if !strings.HasSuffix(filepath.ToSlash(p), "/up/up.ts") {
			continue
		}
		if text := readFile(t, p); strings.Contains(text, "--a") || !strings.Contains(text, "-(-") {
			t.Errorf("%s: the double negation is not written -(-a)", p)
		}
	}
	strictCheck(t, tc, paths)
	runTests(t, tc, compile(t, tc, src, paths...))
}

const nestDepth = 40

// CODEGEN.md §8: the printer is linear in nesting depth; a Float(...) operand is printed once (nested conversions of conditionals, depth 40, generate in well under ten seconds where a doubling per level takes hours).
func TestNestedConversionsGenerateLinearly(t *testing.T) {
	var b strings.Builder
	b.WriteString("/// Deep.\npackage dp\n\n/// Nested.\nexport fn deep(a: Float) -> Int {\n  return ")
	for i := 0; i < nestDepth; i++ {
		b.WriteString("if Float(")
	}
	b.WriteString("1")
	for i := 0; i < nestDepth; i++ {
		b.WriteString(") > a { 1 } else { 2 }")
	}
	b.WriteString("\n}\n\nemit ts { out: \"@features/dp/dp.ts\", mode: baked }\n")
	files := []txtar.File{{Name: "dp/dp.canon", Data: []byte(b.String())}}
	start := time.Now()
	w := buildWorld(t, files)
	if _, errs := w.findings(t); errs > 0 {
		t.Fatal(fmt.Sprint(errs, " errors"))
	}
	w.generate(t)
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("depth %d took %v", nestDepth, d)
	}
}
