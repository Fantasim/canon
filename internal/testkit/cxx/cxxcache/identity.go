package cxxcache

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// identity is a compiler under a set of flags: a digest of everything it is made of, and its own header directories.
type identity struct {
	sum  string
	dirs []string
}

// identities caches identify for the process, by command path, driver bytes, environment and flags.
var identities sync.Map

// identify describes p's compiler: the driver's bytes, what -v says of it (version, target, configuration, search path),
// and the size and time of its programs, its shared libraries and every directory it searches.
func (p *plan) identify(lang string) (identity, error) {
	cmd, flags := p.cmd, p.flags
	driver, err := p.read(p.abs(cmd.Path))
	if err != nil {
		return identity{}, err
	}
	path := pathOf(cmd.Environ())
	key := hashOf(slices.Concat([]string{cmd.Path, driver.sum, lang, path}, compilerEnv(cmd.Environ()), []string{format}, flags)...)
	return once(&identities, key, func() (identity, error) { return describe(cmd, driver.sum, lang, path, flags) })
}

// describe asks the compiler of cmd, whose bytes' digest is driver and whose programs path holds, what identify digests.
func describe(cmd *exec.Cmd, driver, lang, path string, flags []string) (identity, error) {
	verbose, err := ask(cmd, slices.Concat(compileFlags(flags), []string{preprocess, showSearch, langFlag, lang, os.DevNull})...)
	if err != nil {
		return identity{}, err
	}
	search, err := ask(cmd, printDirs)
	if err != nil {
		return identity{}, err
	}
	id := identity{dirs: searchDirs(verbose)}
	parts := []string{driver, verbose, search}
	for _, tool := range toolNames {
		found, err := ask(cmd, printProg+tool)
		if err != nil {
			return identity{}, err
		}
		parts = append(parts, statLine(toolPath(strings.TrimSpace(found), path)))
	}
	bins, libs := listed(search, searchBins), listed(search, searchLibs)
	for _, dir := range slices.Concat(id.dirs, bins, libs, sharedOf(bins)) {
		parts = append(parts, statLine(dir))
	}
	id.sum = hashOf(parts...)
	return id, nil
}

// pathOf is the PATH of env.
func pathOf(env []string) string {
	path := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, pathEnv+envSep); ok {
			path = v
		}
	}
	return path
}

// toolPath is the file a driver runs for the tool it named: one named without a directory is looked up on path.
func toolPath(name, path string) string {
	if filepath.IsAbs(name) {
		return name
	}
	for _, dir := range filepath.SplitList(path) {
		at := filepath.Join(dir, name)
		if _, err := os.Stat(at); err == nil {
			return at
		}
	}
	return name
}

// ask runs cmd's compiler with args, from the root directory, and returns what it printed.
func ask(cmd *exec.Cmd, args ...string) (string, error) {
	// Not exec.Command: gosec G204 reads its variable path as a tainted launch.
	c := &exec.Cmd{Path: cmd.Path, Args: slices.Concat([]string{cmd.Path}, args), Dir: slash, Env: append(cmd.Environ(), cwdEnv+envSep+slash)}
	out, err := c.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("compiler: %w", err)
	}
	return string(out), nil
}

// compileFlags are flags without the linker's: -E runs none.
func compileFlags(flags []string) []string {
	return slices.DeleteFunc(slices.Clone(flags), func(f string) bool { return strings.HasPrefix(f, linkerFlag) })
}

// searchDirs are the directories between the marks of -v's "search starts here" lists, as the compiler names them.
func searchDirs(verbose string) []string {
	var dirs []string
	in := false
	for line := range strings.SplitSeq(verbose, lineSep) {
		switch {
		case strings.HasSuffix(line, searchOpen):
			in = true
		case line == searchEnd:
			return dirs
		case in:
			dirs = append(dirs, strings.TrimSpace(line))
		}
	}
	return dirs
}

// listed are the directories of the line of -print-search-dirs that starts with label.
func listed(search, label string) []string {
	for line := range strings.SplitSeq(search, lineSep) {
		if rest, ok := strings.CutPrefix(line, label); ok {
			return strings.Split(rest, listSep)
		}
	}
	return nil
}

// sharedOf are the shared libraries beside each program directory: clang is one small file and a libclang-cpp.
func sharedOf(bins []string) []string {
	var libs []string
	for _, bin := range bins {
		found, err := filepath.Glob(filepath.Join(bin, sharedLibs))
		if err == nil {
			libs = append(libs, found...)
		}
	}
	return libs
}

// statLine is path with its size and modification time, or alone when it does not exist.
func statLine(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return path
	}
	return fmt.Sprintf(statFmt, path, info.Size(), info.ModTime().UnixNano())
}
