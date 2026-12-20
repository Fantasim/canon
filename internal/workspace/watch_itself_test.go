package workspace_test

import (
	"context"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/workspace"
)

// linkedLaw is the law project, its root resolved through a symbolic link, read, analyzed and
// revised, with every snapshot it publishes recorded.
func linkedLaw(t *testing.T) (*memFS, *workspace.Project, *published) {
	t.Helper()
	fsys := newMemFS(lawFiles())
	fsys.link("/law", "/real/law")
	p := open(t, fsys)
	s := read(t, p)
	analyze(t, s)
	revision(t, s)
	return fsys, p, record(t, p)
}

// polled lets the watcher compare the snapshot with the disk until what changed is published.
func polled(t *testing.T, clk *fakeClock) {
	t.Helper()
	for range 3 {
		clk.step(t, poll)
	}
}

// API.md S2, W13, W15: a directory a package resolved through a symbolic link, whose listing alone
// gains a name, changed as a listing, among Changed and Relisted, not as itself; the link
// retargeted changed itself, and stays so once a later listing change is merged into it.
func TestWatchListingAloneIsNotItself(t *testing.T) {
	t.Run("one at a time", func(t *testing.T) {
		fsys, p, _ := linkedLaw(t)
		clk := newFakeClock()
		changes, _, _ := startWatch(t, p, clk)
		clk.idle(t)
		write(t, fsys, "/law/.canon/writers/a", "")
		polled(t, clk)
		c := next(t, changes)
		if !slices.Contains(c.Changed, "/law") || !slices.Contains(c.Relisted, "/law") || slices.Contains(c.Itself, "/law") {
			t.Errorf("a listing alone: changed %v, relisted %v, itself %v", c.Changed, c.Relisted, c.Itself)
		}
		fsys.link("/law", "/elsewhere/law")
		polled(t, clk)
		if c := next(t, changes); !slices.Contains(c.Itself, "/law") {
			t.Errorf("a link retargeted: changed %v, itself %v", c.Changed, c.Itself)
		}
	})
	retarget := func(_ *testing.T, fsys *memFS) { fsys.link("/law", "/elsewhere/law") }
	listing := func(t *testing.T, fsys *memFS) {
		t.Helper()
		if err := fsys.WriteFile("/law/.x.swp", nil); err != nil {
			t.Fatal(err)
		}
	}
	orders := []struct {
		name  string
		steps []func(*testing.T, *memFS)
	}{{"retarget, then a listing", []func(*testing.T, *memFS){retarget, listing}}, {"a listing, then retarget", []func(*testing.T, *memFS){listing, retarget}}}
	for _, o := range orders {
		t.Run("merged while queued: "+o.name, func(t *testing.T) {
			fsys, p, pub := linkedLaw(t)
			clk := newFakeClock()
			changes := heldWatch(t, p, clk)
			clk.idle(t)
			write(t, fsys, "/law/.canon/writers/a", "") // delivered, held by fn until taken
			polled(t, clk)
			for _, step := range o.steps { // queued one after the other, the same cause: merged (W15)
				step(t, fsys)
				polled(t, clk)
			}
			if n := len(pub.all()); n != len(o.steps)+1 {
				t.Fatalf("%d snapshots published, want one per change", n)
			}
			next(t, changes)
			c := next(t, changes)
			if !slices.Contains(c.Changed, "/law/.x.swp") || !slices.Contains(c.Itself, "/law") {
				t.Errorf("merged: changed %v, itself %v", c.Changed, c.Itself)
			}
		})
	}
}

// heldWatch watches p on clk, each change handed over only when the test takes it, so the changes
// published meanwhile queue; the watch is stopped and waited for when the test ends.
func heldWatch(t *testing.T, p *workspace.Project, clk workspace.Clock) <-chan workspace.Change {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	changes := make(chan workspace.Change)
	hold := func(ctx context.Context, c workspace.Change) {
		select {
		case changes <- c:
		case <-ctx.Done():
		}
	}
	w, err := p.Watch(ctx, hold, workspace.WatchOptions{Clock: clk, Poll: poll})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		stopped(t, w)
	})
	return changes
}
