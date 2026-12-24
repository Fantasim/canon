package cxxcache

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

// found names every file of dirs an #include of a spelling could open, and its kind: one added in front of the file the
// compile read, or answering a __has_include, changes the list, and with it the key.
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

// listing is what a directory holds, by name, with its kind; nil for no directory.
type listing map[string]os.FileMode

// listings, stats and targets cache list, stat and target for what is not live, by path.
var listings, stats, targets sync.Map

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
		if next.ends && f.kind(have, dir, name+precompiled) != "" {
			return fmt.Errorf("%w: %s is precompiled", errUnkeyed, name) // gcc reads it in the header's place, and names it nowhere
		}
		kind := f.kind(have, dir, name)
		if kind == "" {
			continue
		}
		if next.ends {
			f.hits = append(f.hits, as+name+lineSep+kind)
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

// kind is what dir, whose listing is have, holds at name, behind a link: a compiler takes a file, and passes a directory
// over. It is "" for nothing, and for a link to nothing.
func (f *finder) kind(have listing, dir, name string) string {
	if name == up || name == here {
		return dirKind
	}
	mode, ok := have[name]
	if ok && mode&os.ModeSymlink != 0 {
		info := f.p.stat(dir + slash + name)
		if info == nil {
			return ""
		}
		mode = info.Mode()
	}
	switch {
	case !ok:
		return ""
	case mode.IsRegular():
		return fileKind
	case mode.IsDir():
		return dirKind
	}
	return otherKind
}

// holds is what dir holds of words, and what it holds beside them when it is listed. A live directory reached by ".." is
// not: few words follow, and go test would run the test again for each change of anything beside them.
func (f *finder) holds(dir string, words *spellings) (listing, error) {
	if !strings.HasSuffix(dir, slash+up) || !f.p.live(dir) {
		return f.list(dir)
	}
	have := listing{}
	for word := range words.next { //canon:unordered a set
		if word == up || word == here {
			continue
		}
		for _, name := range []string{word, word + precompiled} {
			info, err := os.Stat(dir + slash + name)
			if err != nil && !absent(err) {
				return nil, fmt.Errorf("search: %w", err)
			}
			if err == nil {
				have[name] = info.Mode().Type()
			}
		}
	}
	return have, nil
}

// absent reports whether err says that there is no such file.
func absent(err error) bool { return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) }

// list is the listing of dir as of this key.
func (f *finder) list(dir string) (listing, error) {
	if have, ok := f.seen[dir]; ok {
		return have, nil
	}
	have, err := f.p.list(dir)
	if err == nil {
		f.seen[dir] = have
	}
	return have, err
}

// list is the listing of dir: a live one's at this moment, any other's as of its first use in the process.
func (p *plan) list(dir string) (listing, error) {
	if p.live(dir) {
		return readDir(dir)
	}
	return once(&listings, dir, func() (listing, error) { return readDir(dir) })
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
		have[e.Name()] = e.Type()
	}
	return have, nil
}

// stat describes the file at path, nil for none: a live one at this moment, any other as of its first use in the process.
func (p *plan) stat(path string) os.FileInfo {
	read := func() os.FileInfo {
		info, err := os.Stat(path)
		if err != nil {
			return nil
		}
		return info
	}
	if p.live(path) {
		return read()
	}
	kept, _ := stats.LoadOrStore(path, sync.OnceValue(read))
	return kept.(func() os.FileInfo)()
}

// target is where the links of path lead, read when stat reads the file.
func (p *plan) target(path string) (string, error) {
	read := func() (string, error) { return filepath.EvalSymlinks(path) }
	if p.live(path) {
		return read()
	}
	return once(&targets, path, read)
}

// isFile reports whether path is a regular file, a link's followed.
func (p *plan) isFile(path string) bool {
	info := p.stat(path)
	return info != nil && info.Mode().IsRegular()
}

// statLine is path with what tells the file there from any other: where its links lead, its size and time, and the
// host's own number and time for it, which neither a copy nor a program that sets the time back can keep. It is path alone
// when there is no file.
func (p *plan) statLine(path string) string {
	info := p.stat(path)
	real, err := p.target(path)
	if info == nil || err != nil {
		return path
	}
	number, changed := hostOf(info)
	return fmt.Sprintf(statFmt, path, real, info.Size(), info.ModTime().UnixNano(), number, changed)
}
