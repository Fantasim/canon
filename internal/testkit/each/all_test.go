package each_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// stand is a *testing.T that records its failures and, on Fatalf, ends its goroutine as testing.T does.
type stand struct {
	name   string
	msgs   []string
	failed bool
	ran    int
}

func (s *stand) Helper()                           {}
func (s *stand) Parallel()                         {}
func (s *stand) Name() string                      { return s.name }
func (s *stand) Skipped() bool                     { return false }
func (s *stand) Failed() bool                      { return s.failed }
func (s *stand) Skipf(string, ...any)              {}
func (s *stand) Run(_ string, f func(*stand)) bool { s.ran++; f(s); return true }

func (s *stand) Errorf(format string, args ...any) {
	s.failed = true
	s.msgs = append(s.msgs, fmt.Sprintf(format, args...))
}

func (s *stand) Fatalf(format string, args ...any) {
	s.Errorf(format, args...)
	runtime.Goexit()
}

// DECISIONS 718, IMPLEMENTATION-PLAN §7.8: every part runs, and every error, panic and exit is reported by name, in order.
func TestAllReportsEveryFailureInOrder(t *testing.T) {
	var s stand
	items := []string{"fails", "good", "panics", "exits"}
	got := make([]bool, len(items))
	last := make(chan struct{})
	each.All(&s, items, func(n string) string { return "part " + n }, func(n string) error {
		got[slices.Index(items, n)] = true
		switch n {
		case "fails":
			<-last // ends after the parts behind it
			return errors.New("no object")
		case "panics":
			panic("broken part")
		case "exits":
			defer close(last)
			runtime.Goexit()
		}
		return nil
	})
	if slices.Contains(got, false) {
		t.Errorf("parts run: %v", got)
	}
	want := []string{"part fails: no object", "part panics: each: the item panicked: broken part", "part exits: each: the item ended its goroutine"}
	if len(s.msgs) != len(want) {
		t.Fatalf("%d failures, want %d: %q", len(s.msgs), len(want), s.msgs)
	}
	for i, w := range want {
		if !strings.HasPrefix(s.msgs[i], w) {
			t.Errorf("failure %d is %q, want it to start with %q", i, s.msgs[i], w)
		}
	}
	if !strings.Contains(s.msgs[1], "all_test.go") {
		t.Errorf("the panic's stack does not name where it was: %s", s.msgs[1])
	}
}

// DECISIONS 718: Row in a memo build, on the building test or on a subtest of it, fails at once and runs no row;
// after the build it runs them again.
func TestRowRefusesAMemoBuild(t *testing.T) {
	for _, on := range []string{"TestBuilding", "TestBuilding/sub"} {
		builder, row := &stand{name: "TestBuilding"}, &stand{name: on}
		var m memo.Memo[int]
		done := make(chan struct{})
		go func() {
			defer close(done)
			m.Get(builder, "the drivers", func() int {
				each.Row(row, []string{"a"}, func(s string) string { return s }, func(*stand, int, string) {})
				return 1
			})
		}()
		<-done
		if row.ran != 0 || len(row.msgs) != 1 || !strings.Contains(row.msgs[0], "the drivers") || !strings.Contains(row.msgs[0], "use each.All") {
			t.Errorf("%s: %d subtests run, messages %q", on, row.ran, row.msgs)
		}
		after := &stand{name: on}
		each.Row(after, []string{"a"}, func(s string) string { return s }, func(*stand, int, string) {})
		if after.failed || after.ran == 0 {
			t.Errorf("%s after the build: %d subtests run, messages %q", on, after.ran, after.msgs)
		}
	}
}

// sharedChild, set in a child, makes TestSharedBuildChild run.
const sharedChild = "CANON_EACH_SHARED_BUILD"

var shared memo.Memo[[]int]

// TestSharedBuildChild is the shape that hung: more parallel tests than slots, one building in parts what the
// others wait for. It runs in the child of TestSharedBuildNeedsNoSlot.
func TestSharedBuildChild(t *testing.T) {
	if os.Getenv(sharedChild) == "" {
		t.Skip("run by TestSharedBuildNeedsNoSlot")
	}
	for _, name := range []string{"first", "second", "third"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := shared.Get(t, "the parts", func() []int {
				out := []int{0, 0, 0}
				each.All(t, []int{0, 1, 2}, func(i int) string { return fmt.Sprint(i) }, func(i int) error {
					out[i] = i + 1
					return nil
				})
				return out
			})
			if !slices.Equal(got, []int{1, 2, 3}) {
				t.Errorf("parts %v", got)
			}
		})
	}
}

// A build that tests share waits for no parallel slot: with two slots and three tests that wait for it, it ends within its own time limit.
func TestSharedBuildNeedsNoSlot(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestSharedBuildChild$", "-test.v", "-test.parallel=2", "-test.timeout=60s")
	cmd.Env = append(os.Environ(), sharedChild+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: TestSharedBuildChild/third") {
		t.Fatalf("%v\n%s", err, out)
	}
}
