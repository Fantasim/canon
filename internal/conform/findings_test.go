package conform_test

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const findingsFile = "findings.txt"

// reFindingCode is a rendered finding's code, not a code a message mentions.
var reFindingCode = regexp.MustCompile(`(?:error|warning)\[([EW][0-9]{4})\]`)

// findingsBudget is project.budget for the tests of the findings cases: small, so a test can spend it.
const findingsBudget = 100_000

// running is reference whose tests run, on findingsBudget, and name the tests that stopped (CONFORMANCE.md §6.1).
type running struct {
	*reference
}

func (r running) RecordTests(ctx context.Context, pkg string, fns []check.Object) conform.Tests {
	return runTests(ctx, r.w, pkg, fns, eval.Options{Budget: findingsBudget})
}

// IMPLEMENTATION-PLAN.md §7.2: each case fails only conform's rule; its tests run, their findings unreported.
func TestFindings(t *testing.T) {
	golden.Run(t, "testdata/findings/*.txtar", func(t *testing.T, c golden.Case) []byte {
		t.Helper()
		var files []string
		for _, f := range c.Archive.Files {
			if f.Name != findingsFile {
				files = append(files, f.Name, string(f.Data))
			}
		}
		w := newWorld(t, files...)
		if err := conform.Fill(context.Background(), w.prog, w.pkgs, running{&reference{w: w}}, w.bags); err != nil {
			t.Fatal(err)
		}
		out := w.findings(t)
		code := strings.SplitN(filepath.Base(c.Path), "_", 2)[0]
		if !strings.Contains(out, "["+code+"]") {
			t.Errorf("%s does not produce %s", c.Path, code)
		}
		for _, m := range reFindingCode.FindAllStringSubmatch(out, -1) {
			if m[1] != code {
				t.Errorf("%s also produces %s, not just %s:\n%s", c.Path, m[1], code, out)
			}
		}
		return []byte(out)
	}, golden.Expected(findingsFile))
}
