package check_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/check"
)

// DECISIONS 710, 715, SHELL.md SH-02: ShellOutName is true on either target's forms, never on .env.canon-tmp.
func TestShellOutName(t *testing.T) {
	for _, c := range []struct {
		name string
		want bool
	}{
		{"config.sh", true}, {"a.sh", true}, {"app.env", true}, {".env", true}, {".env.prod", true},
		{".env.canon-tmp", false}, {".sh", false}, {".x.env", false}, {"env", false}, {"App.ENV", false}, {"notes.txt", false},
	} {
		if got := check.ShellOutName(c.name); got != c.want {
			t.Errorf("DECISIONS 715: ShellOutName(%q) = %t, want %t", c.name, got, c.want)
		}
	}
}
