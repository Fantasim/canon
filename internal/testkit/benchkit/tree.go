package benchkit

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// RelFiles is every file under dir, slash-separated relative to it, in byte order (DOCTRINE.md §5).
func RelFiles(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return fmt.Errorf("relative path of %s: %w", path, err)
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}
	slices.Sort(out)
	return out, nil
}

// TreeHash is the hex sha256 of every file under dir in RelFiles order: its relative path and a
// newline, then its content. A generator's golden hash pins the tree it writes.
func TreeHash(dir string) (string, error) {
	files, err := RelFiles(dir)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, rel := range files {
		content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return "", fmt.Errorf("hash %s: %w", rel, err)
		}
		_, _ = fmt.Fprintf(h, hashNameFmt, rel)
		_, _ = h.Write(content)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
