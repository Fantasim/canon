package cli_test

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/workspace"
)

// moves is every change the workspace's own watcher saw in a case's project, one line each: its
// cause, the names that changed, the directories relisted and the names changed themselves.
type moves struct {
	mu    sync.Mutex
	dir   string
	lines []string
}

func (m *moves) add(_ context.Context, c workspace.Change) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lines = append(m.lines, fmt.Sprintf("%s changed %v relisted %v itself %v", c.Cause, m.rel(c.Changed), m.rel(c.Relisted), m.rel(c.Itself)))
}

func (m *moves) rel(names []string) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		out = append(out, cmp.Or(strings.TrimPrefix(strings.TrimPrefix(n, m.dir), "/"), "."))
	}
	return out
}

func (m *moves) String() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return strings.Join(m.lines, "\n")
}

// watchMoves watches dir, a case's project, beside the command under test, and when the case
// fails logs what moved (API.md S2: each change's names), and where dir really is, so a cycle a
// platform adds says why (a CI run on macOS cannot be stepped through).
func watchMoves(t *testing.T, dir string) {
	t.Helper()
	m := &moves{dir: filepath.ToSlash(dir)}
	b, err := build.Open(build.OS(), m.dir, build.Options{})
	if err != nil {
		t.Logf("no watch of what moved: %v", err)
		return
	}
	p := workspace.New(b)
	ctx, cancel := context.WithCancel(context.Background())
	if s, err := p.Read(ctx); err == nil {
		_, _ = workspace.Analyze(ctx, s, nil) // reads what a check reads, as the command's watch does
	}
	w, err := p.Watch(ctx, m.add, workspace.WatchOptions{OS: true})
	t.Cleanup(func() {
		cancel()
		if w != nil {
			<-w.Done()
		}
		p.Close()
		if t.Failed() {
			real, _ := filepath.EvalSymlinks(dir)
			t.Logf("the project %s (really %s) saw, watch error %v:\n%s", dir, real, err, m)
		}
	})
}
