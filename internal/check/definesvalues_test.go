package check_test

import (
	"slices"
	"strings"
	"testing"
)

// CODEGEN.md §2.1, DECISIONS 275 and 569 (D-CPPDEFINESONLY): the `values` names of a defines emit are still in the name index, though the option is refused (definesOption) and its names are not judged.
func TestDefinesValuesStayIndexed(t *testing.T) {
	prog, files, out := checkSet(t, [][2]string{{"a/a.canon", `package a

@cpp(defines: "")
const answer = 1

/// Numbers.
let nums: Int = 1

emit cpp { out: "@a/a", mode: defines, values: [nums, missing] }
`}})
	if strings.Count(out, "error[") != 1 || !strings.Contains(out, "is not written in defines mode") {
		t.Fatalf("want one definesOption, got:\n%s", out)
	}
	o := declNamed(t, prog, files, declAt{"a/a.canon", "nums", 1})
	want := []string{"a/a.canon:7:5 decl code nums", "a/a.canon:9:49 emit-values code nums"}
	if got := occText(prog.Occurrences(o)); !slices.Equal(got, want) {
		t.Errorf("Occurrences(nums) = %q, want %q", got, want)
	}
}
