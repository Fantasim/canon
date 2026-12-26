package cxxcache

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	aboveWord  = "../../inc/late.h"
	beside     = "late.h"
	noListing  = 0o311
	readOnly   = 0o600
	madeByTest = 0o755
)

// A name directly under ".." is a hit when a file answers to it and never else; what stat cannot tell is an error, not a
// name that is not there: a result kept for the one would hide the other.
func TestFoundBeside(t *testing.T) {
	linuxOnly(t)
	top := t.TempDir()
	searched, late := filepath.Join(top, "a"), filepath.Join(top, beside)
	if err := os.Mkdir(searched, madeByTest); err != nil {
		t.Fatal(err)
	}
	words := &spellings{}
	words.add(up + slash + beside)
	words.add(up + slash + "never.h")
	p := &plan{cwd: searched, temp: os.TempDir()}
	for _, s := range []struct {
		name string
		do   func() error
		want int
		kind string
		fail bool
	}{
		{name: "neither", do: func() error { return nil }},
		{name: "a link to nothing", do: func() error { return os.Symlink("nowhere", late) }},
		{name: "the file", do: func() error { return os.WriteFile(filepath.Join(top, "nowhere"), nil, readOnly) }, want: 1, kind: fileKind},
		{name: "the file gone", do: func() error { return os.Remove(late) }},
		{name: "a directory", do: func() error { return os.Mkdir(late, madeByTest) }, want: 1, kind: dirKind},
		{name: "a link to itself", do: func() error { return errors.Join(os.Remove(late), os.Symlink(beside, late)) }, fail: true},
	} {
		if err := s.do(); err != nil {
			t.Fatal(err)
		}
		found, err := p.found([]string{searched}, words)
		if len(found) != s.want || (err != nil) != s.fail || s.want > 0 && !strings.HasSuffix(found[0], up+slash+beside+lineSep+s.kind) {
			t.Errorf("%s: found %q, %v, want %d", s.name, found, err, s.want)
		}
	}
}

// A directory above a searched one is asked for each name an #include may give and never listed: go test makes every
// entry of a directory a test lists an input of its result, and one above is the module's root sooner or later. What
// appears there still changes the key, and a link to nothing still does not.
func TestFoundAbove(t *testing.T) {
	linuxOnly(t)
	top := t.TempDir()
	searched := filepath.Join(top, "a", "b")
	if err := os.MkdirAll(searched, madeByTest); err != nil {
		t.Fatal(err)
	}
	words := &spellings{}
	words.add(aboveWord)
	p := &plan{cwd: searched, temp: os.TempDir()}
	hits := func() int {
		t.Helper()
		found, err := p.found([]string{searched}, words)
		if err != nil {
			t.Fatal(err)
		}
		return len(found)
	}
	if err := os.Chmod(top, noListing); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(top, madeByTest) })
	if n := hits(); n != 0 {
		t.Errorf("%d names found in an empty tree", n)
	}
	inc := filepath.Join(top, "inc")
	late := filepath.Join(inc, "late.h")
	steps := []struct {
		name string
		do   func() error
		want int
	}{
		{"a directory without it", func() error { return os.Mkdir(inc, madeByTest) }, 0},
		{"a link to nothing", func() error { return os.Symlink("nowhere", late) }, 0},
		{"the file", func() error { return os.WriteFile(filepath.Join(inc, "nowhere"), nil, readOnly) }, 1},
		{"the file gone", func() error { return os.Remove(late) }, 0},
	}
	for _, s := range steps {
		if err := s.do(); err != nil {
			t.Fatal(err)
		}
		if n := hits(); n != s.want {
			t.Errorf("%s: %d names found, want %d", s.name, n, s.want)
		}
	}
}
