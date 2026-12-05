package cppgen_test

import (
	"strings"
	"testing"
)

// armOnceLines are lines the structured fixture's header holds for a translated `match` on a Bool or a Bool? that writes each arm once, by the rule that writes them, each in the function named.
var armOnceLines = []struct{ rule, fn, line string }{
	{"CODEGEN.md §5.10 (DECISIONS 653): none and false share an arm, the presence test joined to the value", "JoinedAnd", "    if (o && *o) {\n"},
	{"CODEGEN.md §5.10 (DECISIONS 653): none and true share an arm, the presence test joined to the value", "JoinedOr", "    if (!o || *o) {\n"},
	{"CODEGEN.md §5.10 (DECISIONS 653): a scrutinee bound for its faults alone is marked read, then the one arm", "WholeFault", "    static_cast<void>(opt1);\n    return canon::AddInt(x, 1);\n"},
	{"CODEGEN.md §5.10 (DECISIONS 653): inside an expression too", "WholeFaultInner", "    static_cast<void>(opt1);\n    return canon::AddInt(1, x);\n"},
}

// CODEGEN.md §5.10 (DECISIONS 653): in every mode, the fixture's optional-Bool matches whose none shares an arm write one `if` joining the presence test to the value, as §5.10 writes it (not `(!(!o.has_value())) && (*o)`), and a Bool match whose one arm covers both values of a scrutinee no leaf holds binds it first, for its faults, marking the unread name read (CODEGEN.md §5.10's `static_cast<void>(x);`), so the header compiles under -Werror -Wall -Wextra -Wpedantic (TestStructuredConformanceRuns, which also runs its vectors: the division signals before the arm).
func TestArmOnceForms(t *testing.T) {
	for _, mode := range stModes {
		h := string(stFiles(t, mode)["s/s.gen.h"])
		for _, c := range armOnceLines {
			if body := fnBody(h, c.fn); !strings.Contains(body, c.line) {
				t.Errorf("%s: %s: %s has no %q:\n%s", mode, c.rule, c.fn, c.line, body)
			}
		}
	}
}

// fnBody is the definition of the inline function fn in h, the lines after its signature up to its closing brace, each ending with a newline; "" when h defines none.
func fnBody(h, fn string) string {
	var b strings.Builder
	in := false
	for line := range strings.Lines(h) {
		switch {
		case in && line == "}\n":
			return b.String()
		case in:
			b.WriteString(line)
		case strings.HasPrefix(line, "inline int64_t "+fn+"(") && strings.HasSuffix(line, ") {\n"):
			in = true
		}
	}
	return ""
}
