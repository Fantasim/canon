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
