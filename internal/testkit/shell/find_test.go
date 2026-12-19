package shell_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/shell"
)

// SHELL.md SH-26: Find returns bash, dash and node with their versions under the switch.
func TestFind(t *testing.T) {
	tl := shell.Find(t)
	for _, tool := range []shell.Tool{tl.Bash, tl.Dash, tl.Node} {
		if !tool.Found() || tool.Version == "" {
			t.Errorf("%s: path %q, version %q", tool.Name, tool.Path, tool.Version)
		}
	}
}
