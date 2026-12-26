package stock

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// planted writes a file under dir, last used age before now.
func planted(t *testing.T, dir, name string, now time.Time, age time.Duration) string {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), cacheDirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, testFilePerm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
		t.Fatal(err)
	}
	return p
}

// entryName is the name of an entry of the subdirectory sub.
func entryName(sub, kind string) string {
	return sub + "/" + sub + strings.Repeat("0", 62) + "-" + kind
}

// An entry of any root unused for cacheUnused goes; a fresh one, a file that is no entry and what a
// link leads to stay; a trim within trimEvery of the last does nothing.
func TestTrimCaches(t *testing.T) {
	// The stamp planted below is a link, whose own time is the clock's: the first trim is days later.
	now := time.Now().Add(2 * trimEvery)
	const old, fresh = cacheUnused + 2*cacheMarkEvery, cacheUnused
	base, outside := t.TempDir(), t.TempDir()
	top := filepath.Join(base, cacheDirName)
	gone := []string{
		planted(t, top, "rootA/"+entryName("0a", "a"), now, old),
		planted(t, top, "rootA/"+entryName("0a", "d"), now, old),
		planted(t, top, "rootB/"+entryName("ff", "d"), now, old),
	}
	kept := []string{
		planted(t, top, "rootA/"+entryName("0b", "a"), now, fresh),
		// Read at most hourly: an entry whose time is within cacheMarkEvery past the limit may have been used since.
		planted(t, top, "rootA/"+entryName("1b", "a"), now, cacheUnused+cacheMarkEvery/2),
		oldDir(t, filepath.Join(top, "rootA", filepath.FromSlash(entryName("0e", "a"))), now.Add(-old)),
		planted(t, top, "rootA/README", now, old),
		planted(t, top, "rootA/trim.txt", now, old),
		planted(t, top, "rootA/0a/notes-a", now, old),
		planted(t, top, "rootA/0b/0a"+strings.Repeat("0", 62)+"-a", now, old),
		planted(t, top, entryName("0a", "a"), now, old),
		planted(t, outside, "0c/0c"+strings.Repeat("0", 62)+"-a", now, old),
		planted(t, outside, "root/"+entryName("0d", "a"), now, old),
		planted(t, outside, "file", now, old),
	}
	links := map[string]string{
		"rootA/0c":                      filepath.Join(outside, "0c"),
		"linked":                        filepath.Join(outside, "root"),
		"rootB/" + entryName("ff", "a"): filepath.Join(outside, "file"),
		trimStampName:                   filepath.Join(outside, "file"),
	}
	for name, to := range links {
		if err := os.Symlink(to, filepath.Join(top, filepath.FromSlash(name))); err != nil {
			t.Skipf("no symlinks here: %v", err)
		}
		if name != trimStampName { // the stamp is made anew
			kept = append(kept, filepath.Join(top, filepath.FromSlash(name)))
		}
	}
	if err := os.Chtimes(filepath.Join(outside, "file"), now.Add(-old), now.Add(-old)); err != nil {
		t.Fatal(err)
	}
	trimCaches(base, now)
	present(t, gone, false)
	present(t, kept, true)
	if info, err := os.Stat(filepath.Join(outside, "file")); err != nil || !info.ModTime().Before(now.Add(-cacheUnused)) {
		t.Errorf("the stamp was written through its link: %v", err)
	}

	later := planted(t, top, "rootA/"+entryName("0a", "a"), now, old)
	trimCaches(base, now.Add(time.Minute))
	present(t, []string{later}, true)
	trimCaches(base, now.Add(trimEvery))
	present(t, []string{later}, false)
}

// oldDir makes an empty directory last changed at when.
func oldDir(t *testing.T, p string, when time.Time) string {
	t.Helper()
	if err := os.MkdirAll(p, cacheDirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, when, when); err != nil {
		t.Fatal(err)
	}
	return p
}

// A root with no entry, unused since the cutoff, goes whole; one more recent, holding an entry, a
// file or a directory golangci-lint does not make, or reached by a link, stays.
func TestTrimDeadRoots(t *testing.T) {
	now := time.Now()
	const dead, recent = cacheUnused + 2*cacheMarkEvery, cacheUnused
	base, outside := t.TempDir(), t.TempDir()
	top := filepath.Join(base, cacheDirName)
	// root plants a root as golangci-lint leaves one, its trim.txt aged age ("" trim: none, the root's own time).
	root := func(dir, name string, age time.Duration, trimTxt bool) string {
		r := filepath.Join(dir, name)
		planted(t, r, golangciReadme, now, age)
		if trimTxt {
			planted(t, r, golangciTrimFile, now, age)
		}
		for _, sub := range []string{"00", "0a", "ff"} {
			oldDir(t, filepath.Join(r, sub), now.Add(-age))
		}
		oldDir(t, r, now.Add(-age))
		return r
	}
	withEntry := func(r, name string, age time.Duration) string {
		p := planted(t, r, name, now, age)
		oldDir(t, r, now.Add(-dead))
		return p
	}
	gone := []string{
		root(top, "dead", dead, true),
		root(top, "deadUntrimmed", dead, false),
		root(top, "deadNow", dead, true),
	}
	withEntry(gone[2], entryName("0a", "a"), dead)
	kept := []string{
		filepath.Join(root(top, "recent", recent, true), "00"),
		filepath.Join(root(top, "recentUntrimmed", recent, false), "00"),
		withEntry(root(top, "held", dead, true), entryName("0a", "a"), recent),
		filepath.Join(top, "held", "ff"),
		filepath.Join(top, "held", golangciReadme),
		withEntry(root(top, "unknownFile", dead, true), "notes", dead),
		withEntry(root(top, "unknownInSub", dead, true), "0a/notes", dead),
		oldDir(t, filepath.Join(root(top, "unknownDir", dead, true), "zz"), now),
		filepath.Join(root(outside, "target", dead, true), "00"),
		filepath.Join(outside, "target", golangciTrimFile),
	}
	// A live root is as old as its first run: its trim.txt says when the last was.
	live := root(top, "live", dead, true)
	planted(t, live, golangciTrimFile, now, recent)
	oldDir(t, live, now.Add(-dead))
	kept = append(kept, filepath.Join(live, "00"))
	linkedReadme := root(top, "linkedReadme", dead, true)
	if err := os.Remove(filepath.Join(linkedReadme, golangciReadme)); err != nil {
		t.Fatal(err)
	}
	linked := root(top, "linkedInside", dead, true)
	for name, to := range map[string]string{
		filepath.Join(top, "linked"):                filepath.Join(outside, "target"),
		filepath.Join(linked, "ab"):                 filepath.Join(outside, "target"),
		filepath.Join(linked, "0a", "linkfile"):     filepath.Join(outside, "target", golangciReadme),
		filepath.Join(linkedReadme, golangciReadme): filepath.Join(outside, "target", golangciReadme),
	} {
		if err := os.Symlink(to, name); err != nil {
			t.Skipf("no symlinks here: %v", err)
		}
		kept = append(kept, name)
	}
	trimCaches(base, now)
	present(t, gone, false)
	present(t, kept, true)
}

// A stamp in the future by more than trimEvery, a clock since set back, does not stop the trim.
func TestTrimFutureStamp(t *testing.T) {
	now := time.Now()
	base := t.TempDir()
	top := filepath.Join(base, cacheDirName)
	old := planted(t, top, "rootA/"+entryName("0a", "a"), now, 2*cacheUnused)
	planted(t, top, trimStampName, now, -trimEvery-6*time.Hour)
	trimCaches(base, now)
	present(t, []string{old}, false)
}

func present(t *testing.T, paths []string, want bool) {
	t.Helper()
	for _, p := range paths {
		if _, err := os.Lstat(p); (err == nil) != want {
			t.Errorf("%s: present %v, want %v", p, err == nil, want)
		}
	}
}

// An unreadable directory is passed over in silence, the rest trimmed; a base that is not absolute
// or holds no cache is left alone.
func TestTrimCachesUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every directory")
	}
	now := time.Now()
	base := t.TempDir()
	top := filepath.Join(base, cacheDirName)
	hidden := planted(t, top, "rootA/"+entryName("0a", "a"), now, 2*cacheUnused)
	seen := planted(t, top, "rootB/"+entryName("0a", "a"), now, 2*cacheUnused)
	locked := filepath.Dir(hidden)
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, cacheDirPerm) })
	trimCaches(base, now)
	present(t, []string{seen}, false)
	if err := os.Chmod(locked, cacheDirPerm); err != nil {
		t.Fatal(err)
	}
	present(t, []string{hidden}, true)

	t.Chdir(base)
	rel := planted(t, top, "rootC/"+entryName("0a", "a"), now, 2*cacheUnused)
	trimCaches(".", now.Add(2*trimEvery))
	trimCaches(t.TempDir(), now)
	present(t, []string{rel}, true)
}
