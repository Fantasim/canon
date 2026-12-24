package cxxcache

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// identity is a compiler under a set of flags: a digest of everything it is made of, its own header directories, for a
// command that links the directories its linker searches, and the flags that make it name the files it reads as found.
type identity struct {
	sum                 string
	dirs, libs, tracing []string
}

// identities caches describe for the process, by command path, driver bytes, environment, flags and whether it links.
var identities sync.Map

// answers caches ask for the process, by tool, driver bytes, environment and arguments.
var answers sync.Map

// identify describes p's compiler: the driver's bytes, what it says of itself and would run (version, target, search path,
// startup files, library directories), and every program and shared library behind that.
func (p *plan) identify(lang string) (identity, error) {
	if env := p.cmd.Environ(); slices.ContainsFunc(dirLists, func(name string) bool { return relative(valueOf(env, name)) }) {
		return identity{}, fmt.Errorf("%w: a relative directory in the environment", errUnkeyed)
	}
	driver, err := p.read(p.abs(p.cmd.Path))
	if err != nil {
		return identity{}, err
	}
	p.driver = driver.sum
	key := p.questionKey(p.cmd.Path, slices.Concat([]string{lang, strconv.FormatBool(p.plain)}, p.flags))
	return once(&identities, key, func() (identity, error) { return p.describe(lang) })
}

// relative reports whether a list of directories holds one that depends on where its reader runs: an empty one does.
func relative(list string) bool {
	return list != "" && slices.ContainsFunc(filepath.SplitList(list), func(dir string) bool { return !filepath.IsAbs(dir) })
}

// describe asks the compiler what identify digests. No directory's own time is in it: a package that adds a file no
// compile reads changes nothing here, and resultKey finds what appears in front of a file that was read.
func (p *plan) describe(lang string) (identity, error) {
	verbose, err := p.ask(p.cmd.Path, slices.Concat(compileFlags(p.flags), []string{preprocess, showSearch, langFlag, lang, os.DevNull})...)
	if err != nil {
		return identity{}, err
	}
	id := identity{dirs: searchDirs(verbose)}
	if strings.Contains(verbose, lineSep+driverMark) {
		id.tracing = []string{asFound}
	}
	dry, err := p.dryRun(lang, id.tracing)
	if err != nil {
		return identity{}, err
	}
	if mentionsAsking([]byte(dry)) {
		return identity{}, fmt.Errorf("%w: a flag names %s", errUnkeyed, asksMark)
	}
	files, err := p.programs(verbose + lineSep + dry)
	if err != nil {
		return identity{}, err
	}
	if p.links() {
		l, err := p.linking(dry)
		if err != nil {
			return identity{}, err
		}
		id.libs, files = l.dirs, slices.Concat(files, l.files)
	}
	loaded, err := p.loads(files)
	if err != nil {
		return identity{}, err
	}
	id.sum = hashOf(slices.Concat([]string{p.driver, verbose, dry}, loaded, []string{format}, id.libs)...)
	return id, nil
}

// programs are the files a driver runs or names: in the command lines of text, as itself, and as the tools it locates. One
// that is nowhere is left out: it is in when it appears.
func (p *plan) programs(text string) ([]string, error) {
	path := filepath.SplitList(pathOf(p.cmd.Environ()))
	var files []string
	for line := range strings.SplitSeq(text, lineSep) {
		if driver, ok := strings.CutPrefix(line, driverMark); ok {
			files = append(files, p.toolPath(driver, path))
		}
	}
	for _, command := range commandsIn(text) {
		for _, word := range command {
			if at := strings.Index(word, slash); at >= 0 && p.isFile(word[at:]) {
				files = append(files, word[at:])
			}
		}
	}
	for _, tool := range toolNames {
		found, err := p.ask(p.cmd.Path, printProg+tool)
		if err != nil {
			return nil, err
		}
		files = append(files, p.toolPath(strings.TrimSpace(found), path))
	}
	return slices.DeleteFunc(files, func(file string) bool { return !filepath.IsAbs(file) }), nil
}

// dryRun is what the driver would run under p's flags and those of tracing, up to the object or through the link. Its own
// temporary files, whose names it draws, are a token.
func (p *plan) dryRun(lang string, tracing []string) (string, error) {
	work, err := os.MkdirTemp("", workDir)
	if err != nil {
		return "", fmt.Errorf("dry run: %w", err)
	}
	defer func() { _ = os.RemoveAll(work) }()
	drawn, err := regexp.Compile(regexp.QuoteMeta(work) + drawnName)
	if err != nil {
		return "", fmt.Errorf("dry run: %w", err)
	}
	args := slices.Concat(p.flags, tracing, []string{dryRun, langFlag, lang, os.DevNull, OutFlag, os.DevNull})
	if p.plain {
		args = append(args, CompileOnly)
	}
	out, err := answer(p.cmd.Path, append(p.cmd.Environ(), tmpEnv+envSep+work), args)
	return drawn.ReplaceAllLiteralString(out, workToken), err
}

// commandsIn are the command lines of a driver's text, which start with a space, each as its words.
func commandsIn(text string) [][]string {
	var commands [][]string
	for line := range strings.SplitSeq(text, lineSep) {
		if !strings.HasPrefix(line, " ") {
			continue
		}
		command := words.FindAllString(line, -1)
		for i, word := range command {
			if quoted, ok := strings.CutPrefix(word, quote); ok {
				command[i] = escaped.ReplaceAllString(strings.TrimSuffix(quoted, quote), "$1")
			}
		}
		if len(command) > 0 {
			commands = append(commands, command)
		}
	}
	return commands
}

// pathOf is the PATH of env.
func pathOf(env []string) string { return valueOf(env, pathEnv) }

// valueOf is the value env gives name, the last one, "" for none.
func valueOf(env []string, name string) string {
	value := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, name+envSep); ok {
			value = v
		}
	}
	return value
}

// toolPath is the program run for name: one named without a directory is the first of dirs that can be run.
func (p *plan) toolPath(name string, dirs []string) string {
	if filepath.IsAbs(name) {
		return name
	}
	for _, dir := range dirs {
		at := p.abs(filepath.Join(dir, name))
		if info := p.stat(at); info != nil && info.Mode().IsRegular() && info.Mode()&execBits != 0 {
			return at
		}
	}
	return name
}

// ask runs tool, the compiler or its linker, with args and returns what it printed. A question is put once per process.
func (p *plan) ask(tool string, args ...string) (string, error) {
	return once(&answers, p.questionKey(tool, args), func() (string, error) { return answer(tool, p.cmd.Environ(), args) })
}

// questionKey names a question to tool: what its answer depends on.
func (p *plan) questionKey(tool string, args []string) string {
	env := p.cmd.Environ()
	return hashOf(slices.Concat([]string{tool, p.driver, pathOf(env)}, compilerEnv(env), []string{format}, args)...)
}

// answer runs tool with args from the root directory, and returns what it printed.
func answer(tool string, env, args []string) (string, error) {
	// Not exec.Command: gosec G204 reads its variable path as a tainted launch.
	c := &exec.Cmd{Path: tool, Args: slices.Concat([]string{tool}, args), Dir: slash, Env: append(env, cwdEnv+envSep+slash)}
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
