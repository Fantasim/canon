package cxxcache

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
)

// spellings are the names an #include may have given a file, as a tree of their elements.
type spellings struct {
	ends bool // a name stops here
	next map[string]*spellings
}

// add adds one spelling.
func (s *spellings) add(name string) {
	for first := range strings.SplitSeq(name, slash) {
		if first == "" {
			continue
		}
		if s.next == nil {
			s.next = map[string]*spellings{}
		}
		if s.next[first] == nil {
			s.next[first] = &spellings{}
		}
		s = s.next[first]
	}
	s.ends = true
}

// addFile adds every spelling of the file at path: what follows each of its slashes and, for one that starts above its
// directory, what follows a searched directory.
func (s *spellings) addFile(path string, dirs []string) {
	for rest, more := path, true; more; _, rest, more = strings.Cut(rest, slash) {
		if !strings.HasPrefix(rest, up+slash) && rest != "" {
			s.add(rest)
		}
	}
	for _, dir := range dirs {
		if rest, ok := strings.CutPrefix(path, dir+slash); ok && strings.HasPrefix(rest, up+slash) {
			s.add(rest)
		}
	}
}

// found names every file of dirs an #include of a spelling could open: one added in front of the file the compile read,
// or answering a __has_include, changes the list, and with it the key.
func (p *plan) found(dirs []string, words *spellings) ([]string, error) {
	f := finder{p: p, seen: map[string]listing{}}
	for _, dir := range dirs {
		if err := f.find(p.abs(dir), p.name(dir)+lineSep, words); err != nil {
			return nil, err
		}
	}
	slices.Sort(f.hits)
	return f.hits, nil
}

// listing is what a directory holds, by name, a link to nothing left out; nil for no directory.
type listing map[string]bool

// listings caches list for the directories that are not live, by path.
var listings sync.Map

// finder looks spellings up for one key, listing each directory once.
type finder struct {
	p    *plan
	seen map[string]listing
	hits []string
}

// find adds to hits the words dir holds, each after as.
func (f *finder) find(dir, as string, words *spellings) error {
	have, err := f.holds(dir, words)
	if err != nil || have == nil {
		return err
	}
	for name, next := range words.next { //canon:unordered found sorts the hits
		if name != up && name != here && !have[name] {
			continue
		}
		if next.ends {
			f.hits = append(f.hits, as+name)
		}
		if next.next == nil {
			continue
		}
		if err := f.find(dir+slash+name, as+name+slash, next); err != nil {
			return err
		}
	}
	return nil
}

// holds is what dir holds of words, and what it holds beside them when it is listed. A live directory reached by ".." is
// not: few words follow, and go test would run the test again for each change of anything beside them.
func (f *finder) holds(dir string, words *spellings) (listing, error) {
	if !strings.HasSuffix(dir, slash+up) || !f.p.live(dir) {
		return f.list(dir)
	}
	have := listing{}
	for name := range words.next { //canon:unordered a set
		if name == up || name == here {
			continue
		}
		_, err := os.Stat(dir + slash + name)
		if err != nil && !absent(err) {
			return nil, fmt.Errorf("search: %w", err)
		}
		have[name] = err == nil
	}
	return have, nil
}

// absent reports whether err says that there is no such file.
func absent(err error) bool { return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) }

// list is the listing of dir: a live one's as of this key, any other's as of its first use in the process.
func (f *finder) list(dir string) (listing, error) {
	if have, ok := f.seen[dir]; ok {
		return have, nil
	}
	if !f.p.live(dir) {
		return once(&listings, dir, func() (listing, error) { return readDir(dir) })
	}
	have, err := readDir(dir)
	if err == nil {
		f.seen[dir] = have
	}
	return have, err
}

// readDir lists dir. A directory that exists and cannot be listed is an error: what it hides could change a compile.
func readDir(dir string) (listing, error) {
	entries, err := os.ReadDir(dir)
	if absent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	have := listing{}
	for _, e := range entries {
		if e.Type()&os.ModeSymlink != 0 {
			if _, err := os.Stat(dir + slash + e.Name()); err != nil {
				continue
			}
		}
		have[e.Name()] = true
	}
	return have, nil
}
