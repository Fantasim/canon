package ir

import "testing"

// CODEGEN.md §2.1, §2.8, DECISIONS 680, 734: E8004 `copyOptions` compares what E8002 `options` does, a c emit's header among them: two copies alike but for the header differ.
func TestCopyOptionsCompareCHeader(t *testing.T) {
	inline, stable := copyOptions{mode: ModeBaked, prefix: "q"}, copyOptions{mode: ModeBaked, prefix: "q", header: CHeaderStable}
	if inline.equal(stable) {
		t.Error("an inline and a stable header compare equal")
	}
	if !inline.equal(copyOptions{mode: ModeBaked, prefix: "q", header: CHeaderInline}) {
		t.Error("two inline headers compare different")
	}
}
