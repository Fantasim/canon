package each_test

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/each"
)

// failingRow, set in a child, makes the row of that index fail.
const failingRow = "CANON_EACH_FAILING_ROW"

// Every item is checked once, under its own index, before Row returns (IMPLEMENTATION-PLAN.md §7: no row of a table is lost).
func TestRowChecksEveryItem(t *testing.T) {
	bad := os.Getenv(failingRow)
	items := []string{"a", "b", "c", "a"}
	got := make([]string, len(items))
	each.Row(t, items, func(s string) string { return s }, func(t *testing.T, i int, s string) {
		if strconv.Itoa(i) == bad {
			t.Fatal("the row fails")
		}
		got[i] = s + strconv.Itoa(i)
	})
	if want := "a0 b1 c2 a3"; bad == "" && strings.Join(got, " ") != want {
		t.Errorf("rows %q, want %q", got, want)
	}
}

// A row that fails fails the test that holds it, and the other rows still run.
func TestRowFails(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestRowChecksEveryItem$", "-test.v")
	cmd.Env = append(os.Environ(), failingRow+"=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("a failing row left its test green:\n%s", out)
	}
	for _, line := range []string{"--- FAIL: TestRowChecksEveryItem/rows/b", "--- PASS: TestRowChecksEveryItem/rows/c"} {
		if !strings.Contains(string(out), line) {
			t.Errorf("no %q in\n%s", line, out)
		}
	}
}
