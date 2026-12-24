package cxxcache

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// linking is what a link depends on beside its inputs: the directories searched, in the order they are named, and the
// linkers and their plugins.
type linking struct{ dirs, files []string }

// linking describes the link that ends dry, a driver's dry run.
func (p *plan) linking(dry string) (linking, error) {
	commands := commandsIn(dry)
	if len(commands) == 0 {
		return linking{}, fmt.Errorf("%w: no link", errUnkeyed)
	}
	command := commands[len(commands)-1]
	linkers, err := p.linkers(dry, command)
	if err != nil {
		return linking{}, err
	}
	env := p.cmd.Environ()
	dirs, err := runDirs("", []string{valueOf(env, runPathEnv), valueOf(env, libraryEnv)})
	if err != nil {
		return linking{}, err
	}
	l := linking{dirs: dirs, files: linkers}
	for _, linker := range linkers {
		searched, err := p.linkerDirs(linker, command)
		if err != nil {
			return linking{}, err
		}
		l.dirs = append(l.dirs, searched...)
		plugins, err := p.plugins(append(searched, dirOf(linker)+siblingLibs))
		if err != nil {
			return linking{}, err
		}
		l.files = append(l.files, plugins...)
	}
	return l, nil
}

// linkers are the programs that may link when the driver runs command, the last of dry: the one it names, or, for collect2,
// what that would find by each name it tries, in the driver's directories and then on PATH, and the driver's own. A linker of
// another name than the driver says is not followed, nor options in a file.
func (p *plan) linkers(dry string, command []string) ([]string, error) {
	named := command[0]
	if slices.ContainsFunc(command, func(word string) bool { return strings.HasPrefix(word, optionsMark) }) {
		return nil, fmt.Errorf("%w: a file of the linker's options", errUnkeyed)
	}
	if filepath.Base(named) != collector {
		if !filepath.IsAbs(named) {
			return nil, fmt.Errorf("%w: linker %s", errUnkeyed, named)
		}
		return []string{named}, nil
	}
	if slices.ContainsFunc(command, func(word string) bool { return strings.HasPrefix(word, fuseFlag) && word != fuseFlag+bfdName }) {
		return nil, fmt.Errorf("%w: %s picks the linker", errUnkeyed, fuseFlag)
	}
	path := filepath.SplitList(pathOf(p.cmd.Environ()))
	var own []string
	for line := range strings.SplitSeq(dry, lineSep) {
		if list, ok := strings.CutPrefix(line, programsMark); ok {
			own = filepath.SplitList(list)
		}
	}
	built, err := p.ask(p.cmd.Path, printProg+linkerName)
	if err != nil {
		return nil, err
	}
	built = strings.TrimSpace(built)
	if slices.Contains(command, fuseFlag+bfdName) && filepath.Base(built) != bfdLinker {
		return nil, fmt.Errorf("%w: the driver names %s, not the linker of %s", errUnkeyed, built, fuseFlag)
	}
	found := []string{p.toolPath(built, path)}
	for _, name := range linkerNames {
		found = append(found, p.toolPath(name, slices.Concat(own, path)))
	}
	found = slices.DeleteFunc(found, func(linker string) bool { return !filepath.IsAbs(linker) })
	if len(found) == 0 {
		return nil, fmt.Errorf("%w: no linker", errUnkeyed)
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

// linkerDirs are the directories linker searches when command runs it: those command names, those of the linker's own
// script, and those of the loader's configuration, where GNU ld looks for what a shared library needs.
func (p *plan) linkerDirs(linker string, command []string) ([]string, error) {
	dirs, emulation, sysroot := linkerOptions(command)
	script, err := p.ask(linker, append(emulation, showSearch, printScript)...)
	if err != nil {
		return nil, err
	}
	found := scriptDir.FindAllStringSubmatch(script, -1)
	if found == nil && strings.Contains(script, lldMark) {
		return dirs, nil
	}
	if found == nil {
		return nil, fmt.Errorf("%w: linker %s names no directory", errUnkeyed, linker)
	}
	for _, m := range found {
		dirs = append(dirs, m[1])
	}
	root, err := p.ask(linker, append(sysroot, printSysroot)...)
	if err != nil {
		return nil, err
	}
	root = strings.TrimSuffix(strings.TrimSpace(root), slash)
	for i, dir := range dirs {
		if rest, ok := strings.CutPrefix(dir, rootMark); ok {
			dirs[i] = root + rest
		}
	}
	configured, err := rootedDirs(root)
	return append(dirs, configured...), err
}

// linkerOptions are what a linker's command says of its search: the directories, the emulation and the sysroot.
func linkerOptions(command []string) (dirs, emulation, sysroot []string) {
	for i, word := range command {
		if dir, ok := strings.CutPrefix(word, libraryFlag); ok {
			dirs = append(dirs, dir)
		}
		if strings.HasPrefix(word, sysrootFlag) {
			sysroot = []string{word}
		}
		if word == emulationFlag && i+1 < len(command) {
			emulation = []string{word, command[i+1]}
		}
	}
	return dirs, emulation, sysroot
}

// rootedDirs are the directories of the loader's configuration, the host's and root's, each as named and below root.
func rootedDirs(root string) ([]string, error) {
	var dirs []string
	for _, at := range []string{"", root} {
		configured, err := once(&configs, at, func() ([]string, error) { return configDirs(at) })
		if err != nil {
			return nil, err
		}
		for _, dir := range configured {
			dirs = append(dirs, dir, root+dir)
		}
	}
	return dirs, nil
}

// configs caches configDirs for the process, by root.
var configs sync.Map

// configDirs are the directories the loader's configuration under root names, the files it includes read too.
func configDirs(root string) ([]string, error) {
	var dirs, files []string
	for _, file := range loaderConfigs {
		files = append(files, root+file)
	}
	seen := map[string]bool{}
	for ; len(files) > 0; files = files[1:] {
		file := files[0]
		data, err := os.ReadFile(file)
		if seen[file] || absent(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("loader configuration: %w", err)
		}
		seen[file] = true
		for line := range strings.SplitSeq(string(data), lineSep) {
			line, _, _ = strings.Cut(line, commentMark)
			fields := strings.Fields(line)
			switch {
			case len(fields) == 0:
			case fields[0] == includeWord:
				files = append(files, included(file, fields[1:])...)
			default:
				dir, _, _ := strings.Cut(fields[0], envSep)
				dirs = append(dirs, dir)
			}
		}
	}
	return dirs, nil
}

// included are the files that patterns, relative to the directory of file, match.
func included(file string, patterns []string) []string {
	var files []string
	for _, pattern := range patterns {
		if !filepath.IsAbs(pattern) {
			pattern = filepath.Join(filepath.Dir(file), pattern)
		}
		if found, err := filepath.Glob(pattern); err == nil {
			files = append(files, found...)
		}
	}
	return files
}

// plugins are the files GNU ld may load by itself, from a directory of its own in each of dirs.
func (p *plan) plugins(dirs []string) ([]string, error) {
	var files []string
	for _, dir := range dirs {
		have, err := p.list(dir + pluginsDir)
		if err != nil {
			return nil, err
		}
		for name := range have { //canon:unordered loads sorts the lines
			if at := dir + pluginsDir + slash + name; p.isFile(at) {
				files = append(files, at)
			}
		}
	}
	return files, nil
}

// addLibrary adds the names a linker may have looked for when it read the file at path. For -lx it takes, in each
// directory, libx.so before libx.a: both count.
func (s *spellings) addLibrary(path string) {
	s.addFile(path, nil)
	for _, form := range []string{sharedExt, staticExt} {
		if stem, ok := strings.CutSuffix(path, form); ok {
			s.addFile(stem+sharedExt, nil)
			s.addFile(stem+staticExt, nil)
		}
	}
}

// linkKey is what the files a linker read add to a result's key: their bytes, and every file of the directories it
// searches that answers to the name of one.
func (p *plan) linkKey(names []string, start time.Time) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	var parts []string
	dirs := slices.Concat([]string{""}, p.libs)
	libs := &spellings{}
	for _, name := range names {
		path, err := p.spelled(name)
		if err != nil {
			return nil, err
		}
		c, err := p.contentOf(p.abs(path), start)
		if err != nil {
			return nil, err
		}
		parts, dirs = append(parts, name, c.sum), append(append(dirs, c.dirs...), dirOf(path)) // a script's names are looked for beside it
		libs.addLibrary(path)
	}
	slices.Sort(dirs)
	found, err := p.found(slices.Compact(dirs), libs)
	return append(parts, found...), err
}
