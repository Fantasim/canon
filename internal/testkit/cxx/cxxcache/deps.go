package cxxcache

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// content is a file as the key uses it: its digest, the headers its __has_include ask for, and whether its text defeats a key.
type content struct {
	sum      string
	asks     []string
	unstable bool
}

// contents caches content for files outside this run's directories, by path, size and modification time.
var contents sync.Map

// dependencies are the names of every file the traced command read, from the channels of work, sorted.
func (p *plan) dependencies(work string) ([]string, error) {
	var paths []string
	sun, serr := os.ReadFile(filepath.Join(work, sunName))
	headers, herr := os.ReadFile(filepath.Join(work, headerName))
	if len(p.sources) > 0 && serr != nil && herr != nil {
		return nil, errors.Join(errUnkeyed, serr, herr)
	}
	paths = append(ruleDeps(string(sun)), p.sources...)
	for line := range strings.SplitSeq(string(headers), lineSep) {
		paths = append(paths, strings.TrimLeft(line, " "))
	}
	if p.links() {
		linked, err := os.ReadFile(filepath.Join(work, linkName))
		if err != nil {
			return nil, fmt.Errorf("link dependencies: %w", err)
		}
		paths = append(paths, ruleDeps(string(linked))...)
	}
	var names []string
	for _, path := range paths {
		if path != "" && !strings.HasPrefix(path, work+slash) && !slices.Contains(p.objects, path) {
			names = append(names, p.name(path))
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// ruleDeps are the prerequisites of the make rules of text, unescaped.
func ruleDeps(text string) []string {
	var deps []string
	text = strings.ReplaceAll(text, "\\"+lineSep, " ")
	for line := range strings.SplitSeq(text, lineSep) {
		_, list, ok := strings.Cut(line, ruleSep)
		if !ok {
			continue
		}
		list = strings.NewReplacer("\\ ", "\x00", "\\#", "#", "$$", "$").Replace(list)
		for dep := range strings.FieldsSeq(list) {
			deps = append(deps, strings.ReplaceAll(dep, "\x00", " "))
		}
	}
	return deps
}

// resultKey is the key of the result p's command has when the files deps hold their present bytes. It fails when a file is
// missing, defeats a key, or, for a non-zero start, changed after it.
func (p *plan) resultKey(deps []string, start time.Time) (string, error) {
	parts := []string{p.key}
	dirs := slices.Concat([]string{""}, p.dirs, p.system)
	for _, src := range p.sources {
		dirs = append(dirs, dirOf(src))
	}
	words := spellings{}
	paths := make([]string, 0, len(deps))
	for _, name := range deps {
		path, err := p.spelled(name)
		if err != nil {
			return "", err
		}
		c, err := p.contentOf(p.abs(path), start)
		if err != nil {
			return "", err
		}
		parts = append(parts, name, c.sum)
		for _, ask := range c.asks {
			words.add(ask)
		}
		if !p.isSystem(path) {
			dirs = append(dirs, dirOf(path))
		}
		paths = append(paths, path)
	}
	slices.Sort(dirs)
	dirs = slices.Compact(dirs)
	for _, path := range paths {
		words.addFile(path, dirs)
	}
	return hashOf(append(parts, p.found(dirs, words)...)...), nil
}

// isSystem reports whether path is under one of the compiler's own directories.
func (p *plan) isSystem(path string) bool {
	return slices.ContainsFunc(p.system, func(dir string) bool { return strings.HasPrefix(path, dir+slash) })
}

// dirOf is the directory part of path as written, "" for a bare name.
func dirOf(path string) string {
	return strings.TrimSuffix(path[:strings.LastIndex(path, slash)+1], slash)
}

// spellings are the names an #include may have given a file, by first element.
type spellings map[string]map[string]bool

// add adds one spelling.
func (s spellings) add(name string) {
	first, _, _ := strings.Cut(name, slash)
	if s[first] == nil {
		s[first] = map[string]bool{}
	}
	s[first][name] = true
}

// addFile adds every spelling of the file at path: what follows each of its slashes and, for one that starts above its
// directory, what follows a searched directory.
func (s spellings) addFile(path string, dirs []string) {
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
func (p *plan) found(dirs []string, words spellings) []string {
	var hits []string
	for _, dir := range dirs {
		at := p.abs(dir)
		entries, err := os.ReadDir(at)
		if err != nil {
			continue
		}
		firsts := []string{up}
		for _, e := range entries {
			firsts = append(firsts, e.Name())
		}
		for _, first := range firsts {
			hits = append(hits, p.present(dir, words[first])...)
		}
	}
	slices.Sort(hits)
	return hits
}

// present names the files of words that exist in dir.
func (p *plan) present(dir string, words map[string]bool) []string {
	var hits []string
	for name := range words { //canon:unordered found sorts them
		if _, err := os.Stat(p.abs(dir) + slash + name); err == nil {
			hits = append(hits, p.name(dir)+lineSep+name)
		}
	}
	return hits
}

// contentOf reads the file at path, or takes it from contents when it lies outside this run's directories.
func (p *plan) contentOf(path string, start time.Time) (content, error) {
	info, err := os.Stat(path)
	if err != nil {
		return content{}, fmt.Errorf("dependency: %w", err)
	}
	if !start.IsZero() && info.ModTime().After(start) {
		return content{}, errUnkeyed
	}
	own := slices.ContainsFunc(p.roots, func(root string) bool { return strings.HasPrefix(path, root+slash) })
	line := statLine(path)
	if c, ok := contents.Load(line); ok && !own {
		return c.(content), usable(c.(content))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return content{}, fmt.Errorf("dependency: %w", err)
	}
	c := content{sum: hashOf(string(data)), unstable: marked(data) && unstable.Match(data) || own && p.spellsRoot(data)}
	if bytes.Contains(data, []byte(asksMark)) {
		for _, m := range hasInclude.FindAllSubmatch(data, -1) {
			c.asks = append(c.asks, string(m[1]))
		}
	}
	if !own {
		contents.Store(line, c)
	}
	return c, usable(c)
}

// spellsRoot reports whether the source text names one of this run's temporary directories by its last element, as in
// #include "../001/a.h": the name is a token in the key, and another run's differs.
func (p *plan) spellsRoot(text []byte) bool {
	return slices.ContainsFunc(p.roots, func(root string) bool {
		return p.inTemp(root) && slices.ContainsFunc(pathOpeners, func(open string) bool {
			return bytes.Contains(text, []byte(open+filepath.Base(root)+slash))
		})
	})
}

// marked reports whether data holds a word of unstable: the plain search spares the pattern the libraries' megabytes.
func marked(data []byte) bool {
	return slices.ContainsFunc(unstableMarks, func(mark string) bool { return bytes.Contains(data, []byte(mark)) })
}

// usable is errUnkeyed for a content that defeats a key.
func usable(c content) error {
	if c.unstable {
		return errUnkeyed
	}
	return nil
}
