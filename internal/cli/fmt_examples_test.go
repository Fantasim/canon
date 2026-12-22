package cli_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/fantasim/canonlang/internal/cli"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
)

// FORMATTER.md §15, IMPLEMENTATION-PLAN §6 M4 acceptance 1: `fmt --check` of the examples lists nothing and exits 0.
func TestExamplesFmtCheck(t *testing.T) {
	dir := fixture.Project(t, examplesDir)
	var stdout, stderr bytes.Buffer
	env := cli.Env{Stdout: &stdout, Stderr: &stderr, Dir: dir}
	code := cli.Main(context.Background(), append([]string{"fmt", "--check"}, exampleRoots(t)...), env)
	if code != 0 || stdout.Len() > 0 || stderr.Len() > 0 {
		t.Errorf("exit %d\n--- stdout\n%s--- stderr\n%s", code, stdout.String(), stderr.String())
	}
}
