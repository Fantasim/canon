package shell

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

var (
	shortLimit  = time.Second
	patience    = 8 * time.Second
	longSleep   = "sleep 10"
	removeFile  = "unset PATH\nA='x'\n"
	removedWant = []string{"PATH"}
)

// SHELL.md SH-22: a file that backgrounds a long process, or one that outlives the limit, returns
// within the bound, the first as an error (a process outliving the shell holds its pipe).
func TestExecuteBounded(t *testing.T) {
	bash := Find(t).Bash.Path
	tests := []struct {
		name, script string
		want         error
	}{
		{"backgrounded grandchild", longSleep + " &", errWaitDelay},
		{"shell killed at the limit", longSleep + "; :", nil},
	}
	for _, tt := range tests {
		start := time.Now()
		_, err := executeWithin(shortLimit, "", nil, bash, flagC, tt.script)
		if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) || time.Since(start) > patience {
			t.Errorf("%s: error %v after %v", tt.name, err, time.Since(start))
		}
	}
}

// SHELL.md SH-22: a file that removes a variable the shell had is reported in Removed, and fails Source.
func TestSourceRemoved(t *testing.T) {
	tl := Find(t)
	file := filepath.Join(t.TempDir(), "config.sh")
	if err := os.WriteFile(file, []byte(removeFile), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []Tool{tl.Bash, tl.Dash, tl.Busybox} {
		t.Run(tool.Name, func(t *testing.T) {
			res, err := sourceFile(tool.OrSkip(t), t.TempDir(), file)
			if !errors.Is(err, errRemoved) || !slices.Equal(res.Removed, removedWant) || !slices.Equal(res.Names, []string{"A"}) {
				t.Errorf("removed %v, names %v, error %v", res.Removed, res.Names, err)
			}
		})
	}
}
