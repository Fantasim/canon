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

// content is a file as the key uses it: its digest, when it was modified, the headers its __has_include ask for, and
// whether its text defeats a key.
type content struct {
	sum      string
	mod      time.Time
	asks     []string
	unstable bool
}

// contents caches content for the files that are not live, by path.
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
	words := &spellings{}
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
	found, err := p.found(dirs, words)
	if err != nil {
		return "", err
	}
	return hashOf(append(parts, found...)...), nil
}

// isSystem reports whether path is under one of the compiler's own directories.
func (p *plan) isSystem(path string) bool {
	return slices.ContainsFunc(p.system, func(dir string) bool { return under(path, dir) })
}

// dirOf is the directory part of path as written, "" for a bare name.
func dirOf(path string) string {
	return strings.TrimSuffix(path[:strings.LastIndex(path, slash)+1], slash)
}

// contentOf is read for a file the key depends on: it fails when the file defeats a key, or, for a non-zero start, changed after it.
func (p *plan) contentOf(path string, start time.Time) (content, error) {
	c, err := p.read(path)
	if err != nil {
		return content{}, err
	}
	if c.unstable || !start.IsZero() && c.mod.After(start) {
		return content{}, errUnkeyed
	}
	return c, nil
}

// read reads the file at path, or takes it from contents when it is not live.
func (p *plan) read(path string) (content, error) {
	if p.live(path) {
		c, text, err := readContent(path)
		c.unstable = c.unstable || p.spellsRoot(text)
		return c, err
	}
	return once(&contents, path, func() (content, error) {
		c, _, err := readContent(path)
		return c, err
	})
}

// readContent reads the file at path and returns its text too.
func readContent(path string) (content, []byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return content{}, nil, fmt.Errorf("dependency: %w", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return content{}, nil, fmt.Errorf("dependency: %w", err)
	}
	c := content{sum: hashOf(string(data)), mod: info.ModTime(), unstable: marked(data) && unstable.Match(data)}
	if bytes.Contains(data, []byte(asksMark)) {
		for _, m := range hasInclude.FindAllSubmatch(data, -1) {
			c.asks = append(c.asks, string(m[1]))
		}
	}
	return c, data, nil
}

// spellsRoot reports whether the source text names the module's root, or one of this run's temporary directories, by its
// last element, as in #include "../001/a.h": the name is a token in the key, and another run's differs.
func (p *plan) spellsRoot(text []byte) bool {
	return slices.ContainsFunc(append(slices.Clone(p.roots), p.module), func(root string) bool {
		return (p.inTemp(root) || root == p.module && root != "") && slices.ContainsFunc(pathOpeners, func(open string) bool {
			return bytes.Contains(text, []byte(open+filepath.Base(root)+slash))
		})
	})
}

// marked reports whether data holds a word of unstable: the plain search spares the pattern the libraries' megabytes.
func marked(data []byte) bool {
	return slices.ContainsFunc(unstableMarks, func(mark string) bool { return bytes.Contains(data, []byte(mark)) })
}
