package cxxcache

import (
	"bytes"
	"debug/elf"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// content is a file as the key uses it: its digest, when it was modified, the headers its __has_include ask for, the
// directories a library names for what it needs, and whether its text defeats a key.
type content struct {
	sum      string
	mod      time.Time
	asks     []string
	dirs     []string
	unstable bool
}

// contents caches content for the files that are not live, by path.
var contents sync.Map

// reads are the names of the files a command read, sorted: those it compiled, and those its linker read.
type reads struct{ Compiled, Linked []string }

// dependencies are the files the traced command read, from the channels of work.
func (p *plan) dependencies(work string) (reads, error) {
	sun, serr := os.ReadFile(filepath.Join(work, sunName))
	headers, herr := os.ReadFile(filepath.Join(work, headerName))
	if len(p.sources) > 0 && serr != nil && herr != nil {
		return reads{}, errors.Join(errUnkeyed, serr, herr)
	}
	paths := append(ruleDeps(string(sun)), p.sources...)
	for line := range strings.SplitSeq(string(headers), lineSep) {
		paths = append(paths, strings.TrimLeft(line, " "))
	}
	r := reads{Compiled: p.kept(paths, work)}
	if p.links() {
		linked, err := os.ReadFile(filepath.Join(work, linkName))
		if err != nil {
			return reads{}, fmt.Errorf("link dependencies: %w", err)
		}
		r.Linked = p.kept(ruleDeps(string(linked)), work)
	}
	return r, nil
}

// kept are the names of paths, sorted, without the command's own files in work and the objects its key holds.
func (p *plan) kept(paths []string, work string) []string {
	var names []string
	for _, path := range paths {
		if path != "" && !strings.HasPrefix(path, work+slash) && !slices.Contains(p.objects, path) {
			names = append(names, p.name(path))
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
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
		list = strings.NewReplacer("\\ ", zeroByte, "\\#", "#", "$$", "$").Replace(list)
		for dep := range strings.FieldsSeq(list) {
			deps = append(deps, strings.ReplaceAll(dep, zeroByte, " "))
		}
	}
	return deps
}

// resultKey is the key of the result p's command has when the files of r hold their present bytes. It fails when a file
// is missing, defeats a key, or, for a non-zero start, changed after it.
func (p *plan) resultKey(r reads, start time.Time) (string, error) {
	compiled, err := p.compileKey(r.Compiled, start)
	if err != nil {
		return "", err
	}
	linked, err := p.linkKey(r.Linked, start)
	if err != nil {
		return "", err
	}
	return hashOf(slices.Concat([]string{p.key}, compiled, []string{format}, linked)...), nil
}

// compileKey is what the files a compile read add to a result's key: their bytes, and every file of the directories
// searched that answers to the name of one, or to a name they ask __has_include for.
func (p *plan) compileKey(names []string, start time.Time) ([]string, error) {
	var parts, paths []string
	dirs := slices.Concat([]string{""}, p.dirs, p.system)
	for _, src := range p.sources {
		dirs = append(dirs, dirOf(src))
	}
	asked := &spellings{}
	for _, name := range names {
		path, err := p.spelled(name)
		if err != nil {
			return nil, err
		}
		c, err := p.contentOf(p.abs(path), start)
		if err != nil {
			return nil, err
		}
		for _, ask := range c.asks {
			asked.add(ask)
		}
		parts, paths, dirs = append(parts, name, c.sum), append(paths, path), append(dirs, dirOf(path))
	}
	slices.Sort(dirs)
	dirs = slices.Compact(dirs)
	for _, path := range paths {
		asked.addFile(path, dirs)
	}
	found, err := p.found(dirs, asked)
	return append(parts, found...), err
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
	c := content{sum: hashOf(string(data)), mod: info.ModTime(), unstable: bytes.HasPrefix(data, []byte(thinArchive))} // names other files
	if !bytes.HasPrefix(data, []byte(elf.ELFMAG)) && !bytes.HasPrefix(data, []byte(archive)) {
		text := joined(data)
		asks, all := asksOf(text)
		c.asks, c.unstable = asks, c.unstable || !all || strange(data) || marked(text) && unstable.Match(text)
	}
	n, err := needsIn(path, bytes.NewReader(data))
	c.dirs = n.dirs
	return c, data, err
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
