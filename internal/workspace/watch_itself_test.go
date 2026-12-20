package workspace_test

import (
	"slices"
	"testing"
)

// API.md S2, W13: a directory a package resolved through a symbolic link, whose listing alone
// gains a name, changed as a listing, among Changed and Relisted, not as itself; the link
// retargeted changed itself.
func TestWatchListingAloneIsNotItself(t *testing.T) {
	fsys := newMemFS(lawFiles())
	fsys.link("/law", "/real/law")
	p := open(t, fsys)
	s := read(t, p)
	analyze(t, s)
	revision(t, s)
	clk := newFakeClock()
	changes, _, _ := startWatch(t, p, clk)
	clk.idle(t)
	write(t, fsys, "/law/.canon/writers/a", "")
	for range 3 {
		clk.step(t, poll)
	}
	c := next(t, changes)
	if !slices.Contains(c.Changed, "/law") || !slices.Contains(c.Relisted, "/law") || slices.Contains(c.Itself, "/law") {
		t.Errorf("a listing alone: changed %v, relisted %v, itself %v", c.Changed, c.Relisted, c.Itself)
	}
	fsys.link("/law", "/elsewhere/law")
	for range 3 {
		clk.step(t, poll)
	}
	if c := next(t, changes); !slices.Contains(c.Itself, "/law") {
		t.Errorf("a link retargeted: changed %v, itself %v", c.Changed, c.Itself)
	}
}
