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
		for _, sub := range subdirs(root) {
			trimEntries(sub, cutoff)
		}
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

// trimEntries removes the cache entries of the subdirectory sub last used before cutoff.
func trimEntries(sub string, cutoff time.Time) {
	entries, _ := os.ReadDir(sub)
	for _, e := range entries {
		name := e.Name()
		m := reCacheEntry.FindStringSubmatch(name)
		if m == nil || m[1] != filepath.Base(sub) || !e.Type().IsRegular() {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(sub, name))
		}
	}
}
