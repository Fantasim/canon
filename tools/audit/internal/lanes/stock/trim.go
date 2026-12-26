package stock

import (
	"os"
	"path/filepath"
	"time"
)

// trimCaches removes, from every root's cache (golangci-lint trims only the one it runs on), the
// entries unused for cacheUnused. A use shows by the modification time, which golangci-lint, as Go,
// moves on a read, at most once in cacheMarkEvery. A failure is silent: it only leaves bytes.
func trimCaches(base string, now time.Time) {
	if !filepath.IsAbs(base) {
		return
	}
	top := filepath.Join(base, cacheDirName)
	stamp := filepath.Join(top, trimStampName)
	if info, err := os.Lstat(stamp); err == nil && now.Sub(info.ModTime()).Abs() < trimEvery {
		return
	}
	cutoff := now.Add(-cacheUnused - cacheMarkEvery)
	for _, root := range subdirs(top) {
		trimRoot(root, cutoff)
	}
	// Made anew: a stamp that is a link is removed, never written through.
	_ = os.Remove(stamp)
	if f, err := os.OpenFile(stamp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, cacheFilePerm); err == nil {
		_ = f.Close()
		_ = os.Chtimes(stamp, now, now)
	}
}

// subdirs are the directories in dir, a link to one not among them; what cannot be read is left out.
func subdirs(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// trimRoot trims one root's cache, and removes a dead one: no entry left, unused since cutoff. Only
// os.Remove, on golangci-lint's names, so what is not empty or not known stays and keeps the root.
func trimRoot(root string, cutoff time.Time) {
	// Read first: removing from the root moves its own time.
	used, ok := rootUsed(root)
	var subs []string
	held := false
	for _, sub := range subdirs(root) {
		if reCacheSubdir.MatchString(filepath.Base(sub)) {
			subs = append(subs, sub)
			held = trimEntries(sub, cutoff) || held
		}
	}
	if held || !ok || !used.Before(cutoff) {
		return
	}
	// A golangci-lint starting here makes the directories again; one already started only fails to
	// store into a removed one, which it logs, and lints as without a cache.
	for _, sub := range subs {
		_ = os.Remove(sub)
	}
	for _, name := range []string{golangciReadme, golangciTrimFile} {
		p := filepath.Join(root, name)
		if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() {
			_ = os.Remove(p)
		}
	}
	_ = os.Remove(root)
}

// rootUsed is when golangci-lint last trimmed root, which it does as it ends; root's own time if it never did.
func rootUsed(root string) (time.Time, bool) {
	info, err := os.Lstat(filepath.Join(root, golangciTrimFile))
	if err != nil || !info.Mode().IsRegular() {
		info, err = os.Lstat(root)
	}
	if err != nil {
		return time.Time{}, false
	}
	return info.ModTime(), true
}

// trimEntries removes the entries of the subdirectory sub last used before cutoff, and reports whether one is left.
func trimEntries(sub string, cutoff time.Time) (held bool) {
	entries, _ := os.ReadDir(sub)
	for _, e := range entries {
		name := e.Name()
		m := reCacheEntry.FindStringSubmatch(name)
		if m == nil || m[1] != filepath.Base(sub) || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.ModTime().Before(cutoff) || os.Remove(filepath.Join(sub, name)) != nil {
			held = true
		}
	}
	return held
}
