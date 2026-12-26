package testkit

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

// walkModule is filepath.WalkDir over the module root's entries, .git left out. go test keys a directory it sees opened
// by the time of each of its entries, and in a plain clone git moves .git's: the root is opened unrecorded, and its own
// time, which an entry added or removed moves, is recorded instead.
func walkModule(fn fs.WalkDirFunc) error {
	if _, err := os.Stat(moduleRoot); err != nil {
		return err
	}
	fd, err := syscall.Open(moduleRoot, syscall.O_RDONLY, 0)
	if err != nil {
		return &fs.PathError{Op: "open", Path: moduleRoot, Err: err}
	}
	root := os.NewFile(uintptr(fd), moduleRoot)
	defer func() { _ = root.Close() }()
	names, err := root.Readdirnames(-1)
	if err != nil {
		return err
	}
	slices.Sort(names)
	for _, name := range names {
		if name == gitDir {
			continue
		}
		if err := filepath.WalkDir(filepath.Join(moduleRoot, name), fn); err != nil {
			return err
		}
	}
	return nil
}

// Every entry of the module root but .git is walked.
func TestWalkModule(t *testing.T) {
	var got []string
	if err := walkModule(func(path string, d fs.DirEntry, err error) error {
		if filepath.Dir(path) != filepath.Clean(moduleRoot) {
			return err
		}
		got = append(got, d.Name())
		if d.IsDir() {
			return fs.SkipDir
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, "go.mod") || !slices.Contains(got, "internal") || slices.Contains(got, gitDir) {
		t.Errorf("walked %v", got)
	}
}
