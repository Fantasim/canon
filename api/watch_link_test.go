package canon_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	canon "github.com/fantasim/canonlang/api"
)

// API.md W13: a project reached through a symbolic link, its root read as a link, whose listing
// alone gains a name starting with `.` (`.canon/`, an editor file) re-checks no package; a
// change to a file a package reads still does.
func TestWatchListingThroughLink(t *testing.T) {
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	for _, name := range slices.Sorted(maps.Keys(watchLaw)) {
		writeFile(t, link, name, watchLaw[name])
	}
	p, err := canon.Open(link, canon.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	events, _ := watch(t, p, nil)
	writeFile(t, link, ".canon/writers/a", "")
	writeFile(t, link, ".project.canon.swp", "swap")
	noEvent(t, events, "the root's listing alone, through a link")
	writeFile(t, link, "a/a.json", "[3]\n")
	if ev := nextEvent(t, events); !slices.Equal(ev.Files, []string{"a/a.json"}) || !slices.Contains(ev.Packages, "a") {
		t.Errorf("a loaded file changed: files %v, packages %v", ev.Files, ev.Packages)
	}
}
