package cxxcache

import (
	"bufio"
	"bytes"
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// arch is what a library shares with the program that loads it: a loader passes over any other.
type arch struct {
	class   elf.Class
	machine elf.Machine
}

// needs is what a loader reads of a program or a library: the loader itself, and the names and directories to search.
type needs struct {
	arch
	loader      string
	names, dirs []string
}

// needed caches readNeeds for the files that are not live, and loaders ownDirs for the loaders programs name, by path.
var needed, loaders sync.Map

// wanted is a library's name, or the path of one, for an architecture.
type wanted struct {
	name string
	arch arch
}

// walk finds what loaders may open for a set of programs. It looks each name up in every directory any of them searches,
// not in a loader's order: the library loaded is one of those found, and so is one that appears in front of it.
type walk struct {
	p         *plan
	preloaded []string
	dirs      []string
	names     []wanted
	found     map[wanted]bool
	seen      map[wanted]bool // by path: whether the file there is of the architecture
	lines     []string
}

// loads are the lines of files, programs a compile runs or files they are told of, and of every shared library those and
// the driver load, at any depth. It fails on a library it cannot find: what a loader takes for it is unknown.
func (p *plan) loads(files []string) ([]string, error) {
	w := &walk{p: p, found: map[wanted]bool{}, seen: map[wanted]bool{}}
	if err := w.start(); err != nil {
		return nil, err
	}
	for _, path := range slices.Concat([]string{p.abs(p.cmd.Path)}, files) {
		if ext := filepath.Ext(path); ext == ObjectExt || ext == staticExt {
			continue // a link's input loads nothing
		}
		n, err := p.needsOf(path)
		if err != nil {
			return nil, err
		}
		if err := w.add(n); err != nil {
			return nil, err
		}
	}
	if err := w.lookAll(); err != nil {
		return nil, err
	}
	for _, path := range files {
		w.lines = append(w.lines, p.statLine(path))
	}
	slices.Sort(w.lines)
	return slices.Compact(w.lines), nil
}

// lookAll looks every name up until no library found names another, or a directory of its own.
func (w *walk) lookAll() error {
	for tried := -1; tried != len(w.seen); {
		tried = len(w.seen)
		for i := 0; i < len(w.names); i++ {
			if err := w.look(w.names[i]); err != nil {
				return err
			}
		}
	}
	for _, want := range w.names {
		if !w.found[want] {
			return fmt.Errorf("%w: no %s to load", errUnkeyed, want.name)
		}
	}
	return nil
}

// start fills the directories and the names every program has, whatever its file says.
func (w *walk) start() error {
	env := w.p.cmd.Environ()
	dirs, err := runDirs("", []string{strings.ReplaceAll(valueOf(env, libraryEnv), loaderSep, listSep)})
	if err != nil {
		return err
	}
	cached, err := cacheDirs()
	if err != nil {
		return err
	}
	for _, dir := range slices.Concat(dirs, cached, loaderDirs) {
		if err := w.addDir(dir); err != nil {
			return err
		}
	}
	always, err := preloads()
	if err != nil {
		return err
	}
	for _, list := range []string{valueOf(env, preloadEnv), valueOf(env, auditEnv), always} {
		w.preloaded = append(w.preloaded, strings.FieldsFunc(list, func(r rune) bool { return strings.ContainsRune(preloadSplits, r) })...)
	}
	return nil
}

// add adds what a file needs to what is looked for.
func (w *walk) add(n needs) error {
	names, dirs := n.names, n.dirs
	if n.loader != "" { // where a loader lies is where it was built to search
		own, err := once(&loaders, n.loader, func() ([]string, error) { return ownDirs(n.loader) })
		if err != nil {
			return err
		}
		names, dirs = slices.Concat(names, []string{n.loader}, w.preloaded), slices.Concat(dirs, own)
	}
	for _, name := range names {
		if want := (wanted{name, n.arch}); !slices.Contains(w.names, want) {
			w.names = append(w.names, want)
		}
	}
	for _, dir := range dirs {
		if err := w.addDir(dir); err != nil {
			return err
		}
	}
	return nil
}

// addDir adds a directory and those a loader tries in it for the host's processor.
func (w *walk) addDir(dir string) error {
	if slices.Contains(w.dirs, dir) {
		return nil
	}
	w.dirs = append(w.dirs, dir)
	levels, err := w.p.list(dir + hardwareDir)
	for level := range levels { //canon:unordered loads sorts the lines
		w.dirs = append(w.dirs, dir+hardwareDir+slash+level)
	}
	return err
}

// look tries want in each directory not tried yet, and adds what the libraries it finds need.
func (w *walk) look(want wanted) error {
	paths := []string{want.name}
	if !strings.Contains(want.name, slash) {
		paths = nil
		for _, dir := range w.dirs {
			paths = append(paths, dir+slash+want.name)
		}
	}
	for _, path := range paths {
		if !w.p.isFile(path) {
			continue
		}
		fits, err := w.take(wanted{path, want.arch})
		if err != nil {
			return err
		}
		w.found[want] = w.found[want] || fits
	}
	return nil
}

// take reports whether the library at the path at names is of its architecture, and adds it and its needs the first time.
func (w *walk) take(at wanted) (bool, error) {
	if fits, ok := w.seen[at]; ok {
		return fits, nil
	}
	n, err := w.p.needsOf(at.name)
	if err != nil {
		return false, err
	}
	w.seen[at] = n.arch == at.arch
	if !w.seen[at] {
		return false, nil
	}
	w.lines = append(w.lines, w.p.statLine(at.name))
	return true, w.add(n)
}

// needsOf is readNeeds, once per process for a file that is not live.
func (p *plan) needsOf(path string) (needs, error) {
	if p.live(path) {
		return readNeeds(path)
	}
	return once(&needed, path, func() (needs, error) { return readNeeds(path) })
}

// readNeeds reads what the file at path needs: nothing when it is not a program or a library.
func readNeeds(path string) (needs, error) {
	f, err := os.Open(path)
	if err != nil {
		return needs{}, fmt.Errorf("needs: %w", err)
	}
	defer func() { _ = f.Close() }()
	return needsIn(path, f)
}

// needsIn is readNeeds for the bytes of the file at path.
func needsIn(path string, data io.ReaderAt) (needs, error) {
	magic := make([]byte, len(elf.ELFMAG))
	if n, err := data.ReadAt(magic, 0); n < len(magic) || string(magic) != elf.ELFMAG {
		if err != nil && !errors.Is(err, io.EOF) {
			return needs{}, fmt.Errorf("needs: %w", err)
		}
		return needs{}, nil
	}
	file, err := elf.NewFile(data)
	if err != nil {
		return needs{}, fmt.Errorf("needs: %w", err)
	}
	n := needs{arch: arch{file.Class, file.Machine}}
	if n.loader, err = loaderOf(file); err != nil {
		return needs{}, err
	}
	names, nerr := dynamic(file, elf.DT_NEEDED)
	first, ferr := dynamic(file, elf.DT_RPATH)
	last, lerr := dynamic(file, elf.DT_RUNPATH)
	if err := errors.Join(nerr, ferr, lerr); err != nil {
		return needs{}, fmt.Errorf("needs: %w", err)
	}
	n.names = names
	if n.dirs, err = runDirs(path, slices.Concat(first, last)); err != nil {
		return needs{}, err
	}
	return n, nil
}

// dynamic are the strings a file's dynamic section gives under tag. DynString reads the whole string table for that, ten
// megabytes of it in libLLVM.
func dynamic(file *elf.File, tag elf.DynTag) ([]string, error) {
	section := file.SectionByType(elf.SHT_DYNAMIC)
	if section == nil {
		return nil, nil
	}
	places, err := file.DynValue(tag)
	if err != nil {
		return nil, fmt.Errorf("dynamic section: %w", err)
	}
	if int(section.Link) >= len(file.Sections) {
		return nil, fmt.Errorf("%w: no string table", errUnkeyed)
	}
	table := file.Sections[section.Link]
	var texts []string
	for _, at := range places {
		if at > math.MaxInt64 {
			return nil, fmt.Errorf("%w: no string at %d", errUnkeyed, at)
		}
		text, err := bufio.NewReader(io.NewSectionReader(table, int64(at), math.MaxInt64)).ReadString(0)
		if err != nil {
			return nil, fmt.Errorf("dynamic section: %w", err)
		}
		texts = append(texts, strings.TrimSuffix(text, zeroByte))
	}
	return texts, nil
}

// loaderOf is the loader a program names, "" for none. A dynamic program whose section table was cut fails: it would seem
// to need nothing.
func loaderOf(file *elf.File) (string, error) {
	loader := ""
	for _, prog := range file.Progs {
		if prog.Type == elf.PT_DYNAMIC && file.SectionByType(elf.SHT_DYNAMIC) == nil {
			return "", fmt.Errorf("%w: no dynamic section", errUnkeyed)
		}
		if prog.Type != elf.PT_INTERP {
			continue
		}
		name, err := io.ReadAll(prog.Open())
		if err != nil {
			return "", fmt.Errorf("loader: %w", err)
		}
		loader = string(bytes.TrimRight(name, zeroByte))
	}
	return loader, nil
}

// ownDirs are the directories $ORIGIN may stand for in the file at path: its own as named, and behind its links.
func ownDirs(path string) ([]string, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, fmt.Errorf("origin: %w", err)
	}
	return []string{dirOf(path), dirOf(real)}, nil
}

// runDirs are the directories lists name, run paths of the file at path, or of the environment when path is "".
func runDirs(path string, lists []string) ([]string, error) {
	var dirs []string
	for _, list := range lists {
		if list == "" {
			continue
		}
		for dir := range strings.SplitSeq(list, listSep) {
			named, err := runDir(path, dir)
			if err != nil {
				return nil, err
			}
			dirs = append(dirs, named...)
		}
	}
	return dirs, nil
}

// runDir is dir, or, when it starts from $ORIGIN, the directories that leads to: without links or "..", or a library that
// names its own would make a new one of it each time. A relative one fails, and any other word of the loader's.
func runDir(path, dir string) ([]string, error) {
	if filepath.IsAbs(dir) && !strings.Contains(dir, loaderVar) {
		return []string{dir}, nil
	}
	rest, braced := strings.CutPrefix(dir, originBraced)
	if !braced {
		rest = strings.TrimPrefix(dir, originVar)
	}
	if path == "" || rest == dir || rest != "" && !filepath.IsAbs(rest) || strings.Contains(rest, loaderVar) {
		return nil, fmt.Errorf("%w: run path %s", errUnkeyed, dir)
	}
	origins, err := ownDirs(path)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, origin := range origins {
		real, err := filepath.EvalSymlinks(origin + rest)
		if absent(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("run path: %w", err)
		}
		dirs = append(dirs, real)
	}
	return dirs, nil
}

// cacheDirs are the directories of the libraries in the host's loader cache, where a loader finds what no run path holds.
var cacheDirs = sync.OnceValues(func() ([]string, error) {
	data, err := os.ReadFile(loaderCache)
	if err != nil && !absent(err) {
		return nil, fmt.Errorf("loader cache: %w", err)
	}
	return dirsNamed(data), nil
})

// preloads names the libraries the host has every program load.
var preloads = sync.OnceValues(func() (string, error) {
	data, err := os.ReadFile(preloadFile)
	if err != nil && !absent(err) {
		return "", fmt.Errorf("preload: %w", err)
	}
	return string(data), nil
})

// dirsNamed are the directories of the paths in a loader cache, whose strings each end with a zero byte.
func dirsNamed(data []byte) []string {
	var dirs []string
	for text := range bytes.SplitSeq(data, []byte{0}) {
		if at := bytes.IndexByte(text, slash[0]); at < bytes.LastIndexByte(text, slash[0]) {
			dirs = append(dirs, dirOf(string(text[at:])))
		}
	}
	slices.Sort(dirs)
	return slices.Compact(dirs)
}
