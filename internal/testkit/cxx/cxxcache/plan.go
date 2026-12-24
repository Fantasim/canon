package cxxcache

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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

// plan is a compile command read for the cache: its key, and what its files are named relative to.
type plan struct {
	cmd *exec.Cmd
	// cwd is the directory the command runs in; out the absolute path it writes, "" for none.
	cwd, out string
	// temp is the temporary directory, module the module's root or "", roots this run's own directories: tokens replace the last two.
	temp, module string
	roots        []string
	// dirs are the directories the command searches for headers, sources and objects its inputs, all as it names them.
	dirs, sources, objects []string
	// flags are the arguments that name no file, which the compiler's search path may depend on.
	flags []string
	// fields are the normalised arguments and the bytes they name.
	fields []string
	// system are the compiler's own header directories, libs its linker's.
	system, libs []string
	// tracing are the flags a traced command is given beside its own.
	tracing []string
	// driver is the digest of the compiler's own file, key the command's.
	driver, key string
	plain       bool // stops before the linker: -c, -S or -fsyntax-only
}

// newPlan reads cmd, or fails with errUnkeyed when an argument, an input or a stream is not one the package knows.
func newPlan(cmd *exec.Cmd) (*plan, error) {
	lang, known := compilers[filepath.Base(cmd.Path)]
	if !known || cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil || cmd.SysProcAttr != nil || cmd.ExtraFiles != nil || cmd.Err != nil || cmd.Cancel != nil {
		return nil, errUnkeyed
	}
	cwd, err := filepath.Abs(cmd.Dir)
	if err != nil {
		return nil, fmt.Errorf("cwd: %w", err)
	}
	p := &plan{cmd: cmd, cwd: cwd, temp: os.TempDir(), module: moduleRoot()}
	p.name(cmd.Path)
	where := p.name(cwd)
	if !p.inTemp(cwd) && !under(cwd, p.module) {
		p.roots = append(p.roots, cwd)
		where = p.name(cwd) + slash + filepath.Base(cwd)
	}
	if err := p.readArgs(cmd.Args[1:]); err != nil {
		return nil, err
	}
	if len(p.sources)+len(p.fields) == 0 || (p.out == "" && !p.discards()) {
		return nil, errUnkeyed
	}
	id, err := p.identify(lang)
	if err != nil {
		return nil, err
	}
	p.system, p.libs, p.tracing = id.dirs, id.libs, id.tracing
	p.key = hashOf(slices.Concat([]string{format, p.name(cmd.Path), where, id.sum}, compilerEnv(cmd.Environ()), []string{format}, p.fields)...)
	return p, nil
}

// readArgs fills the plan from the arguments, in order.
func (p *plan) readArgs(args []string) error {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if read, ok := valueFlags[a]; ok {
			if i++; i == len(args) {
				return errUnkeyed
			}
			if err := read(p, a, args[i]); err != nil {
				return err
			}
			continue
		}
		if err := p.readArg(a); err != nil {
			return err
		}
	}
	return nil
}

// valueFlags are the arguments followed by a value, and what reads it.
var valueFlags = map[string]func(p *plan, flag, value string) error{
	OutFlag:     (*plan).readOut,
	includeFlag: (*plan).readDir,
	systemFlag:  (*plan).readDir,
	langFlag:    (*plan).readLang,
}

// readArg reads a one-word argument: a known flag, or an input file.
func (p *plan) readArg(a string) error {
	if dir, ok := strings.CutPrefix(a, includeFlag); ok {
		return p.readDir(includeFlag, dir)
	}
	if !strings.HasPrefix(a, flagMark) {
		return p.readInput(a)
	}
	if !plainFlags[a] && !slices.ContainsFunc(prefixFlags, func(re *regexp.Regexp) bool { return re.MatchString(a) }) {
		return errUnkeyed
	}
	if a == CompileOnly || a == assembly || a == SyntaxOnly {
		p.plain = true
	} else {
		p.flags = append(p.flags, a)
	}
	p.fields = append(p.fields, a)
	return nil
}

// readOut records the output, whose name changes no byte of it.
func (p *plan) readOut(_, value string) error {
	if p.out != "" {
		return errUnkeyed
	}
	if value == os.DevNull {
		p.fields = append(p.fields, OutFlag+value)
		return nil
	}
	p.out = p.abs(value)
	return nil
}

// readDir records a header directory.
func (p *plan) readDir(flag, value string) error {
	p.dirs = append(p.dirs, value)
	p.fields = append(p.fields, flag, p.name(value))
	return nil
}

// readLang records the language of the files after it.
func (p *plan) readLang(flag, value string) error {
	if !languages[value] {
		return errUnkeyed
	}
	p.fields = append(p.fields, flag, value)
	return nil
}

// readInput records an input file: a source by name and bytes, an object by its bytes alone.
func (p *plan) readInput(value string) error {
	name := p.name(value)
	switch ext := filepath.Ext(value); {
	case ext == ObjectExt:
		name = objectToken
		p.objects = append(p.objects, value)
	case sourceExts[ext]:
		p.sources = append(p.sources, value)
	default:
		return errUnkeyed
	}
	data, err := os.ReadFile(p.abs(value))
	if err != nil {
		return fmt.Errorf("input: %w", err)
	}
	p.fields = append(p.fields, name, hashOf(string(data)))
	return nil
}

// discards reports whether the command is one that writes nothing: -fsyntax-only, or -o /dev/null.
func (p *plan) discards() bool {
	return slices.Contains(p.fields, SyntaxOnly) || slices.Contains(p.fields, OutFlag+os.DevNull)
}

// links reports whether the command runs the linker.
func (p *plan) links() bool { return !p.plain }

// abs is path as the command, running in cwd, reads it.
func (p *plan) abs(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return p.cwd + slash + path // not Join: cleaning "a/../b" is not what the kernel does through a link
}

// inTemp reports whether the absolute path is under the temporary directory.
func (p *plan) inTemp(path string) bool { return strings.HasPrefix(path, p.temp+slash) }

// live reports whether path lies in the module or in one of this run's directories, where a test may write between two
// compiles: it is read again for each one. What lies elsewhere is read once per process.
func (p *plan) live(path string) bool {
	return p.inTemp(path) || under(path, p.module) || slices.ContainsFunc(p.roots, func(root string) bool { return under(path, root) })
}

// under reports whether path is dir or lies in it; nothing is under "".
func under(path, dir string) bool {
	rest, ok := strings.CutPrefix(path, dir)
	return ok && dir != "" && (rest == "" || strings.HasPrefix(rest, slash))
}

// moduleRoot is the directory holding the go.mod of the package under test, "" when there is none. Its path is a
// checkout's own: two worktrees of one tree differ in nothing else.
var moduleRoot = sync.OnceValue(func() string {
	dir, err := os.Getwd()
	for ; err == nil && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, err := os.Stat(dir + moduleMark); err == nil {
			return dir
		}
	}
	return ""
})

// name is path with this run's directories as tokens: a tempRoot under the temporary directory, numbered in order of
// appearance, the module's root, and the working directory of a command that runs elsewhere. A relative path is kept.
func (p *plan) name(path string) string {
	if !filepath.IsAbs(path) {
		return path
	}
	if rest, ok := strings.CutPrefix(path, p.temp+slash); ok {
		root := p.temp + slash + strings.TrimSuffix(tempRoot.FindString(rest), slash)
		if !slices.Contains(p.roots, root) {
			p.roots = append(p.roots, root)
		}
	}
	for i, root := range p.roots {
		if under(path, root) {
			return rootToken + strconv.Itoa(i) + strings.TrimPrefix(path, root)
		}
	}
	if under(path, p.module) {
		return moduleToken + strings.TrimPrefix(path, p.module)
	}
	return path
}

// spelled undoes name: the path as the command would name it, relative or absolute.
func (p *plan) spelled(name string) (string, error) {
	if rest, ok := strings.CutPrefix(name, moduleToken); ok {
		return p.module + rest, nil
	}
	rest, ok := strings.CutPrefix(name, rootToken)
	if !ok {
		return name, nil
	}
	num, rest, _ := strings.Cut(rest, slash)
	i, err := strconv.Atoi(num)
	if err != nil || i >= len(p.roots) {
		return "", errUnkeyed
	}
	return p.roots[i] + slash + rest, nil
}

// names reports whether text holds one of this run's directories or the module's root, which another run's would differ in.
func (p *plan) names(text []byte, work string) bool {
	return slices.ContainsFunc(append(slices.Clone(p.roots), work, p.module), func(root string) bool {
		return root != "" && bytes.Contains(text, []byte(root))
	})
}

// traced is the command with its dependency channels writing into work, where its temporary files go too.
func (p *plan) traced(work string) *exec.Cmd {
	c := &exec.Cmd{Path: p.cmd.Path, Args: slices.Concat(p.cmd.Args, p.tracing), Dir: p.cmd.Dir}
	if p.links() {
		c.Args = append(c.Args, linkDeps+filepath.Join(work, linkName))
	}
	c.Env = append(p.cmd.Environ(),
		tmpEnv+envSep+work,
		sunEnv+envSep+filepath.Join(work, sunName),
		printHeadersEnv+envSep+envSet,
		printHeadersFile+envSep+filepath.Join(work, headerName))
	return c
}

// compilerEnv are the entries of env a compiler reads, sorted.
func compilerEnv(env []string) []string {
	var kept []string
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, envSep)
		if envExact[k] || k == sunEnv || k == depsOutputEnv || slices.ContainsFunc(envPrefixes, func(pre string) bool { return strings.HasPrefix(k, pre) }) {
			kept = append(kept, kv)
		}
	}
	slices.Sort(kept)
	return kept
}

// once is f's value under key in m, asked for once however many callers want it at the same time. An error is not kept.
func once[T any](m *sync.Map, key string, f func() (T, error)) (T, error) {
	kept, _ := m.LoadOrStore(key, sync.OnceValues(f))
	v, err := kept.(func() (T, error))()
	if err != nil {
		m.Delete(key)
	}
	return v, err
}

// hashOf is the SHA-256 of parts, each with its length, in hex.
func hashOf(parts ...string) string {
	h := sha256.New()
	for _, s := range parts {
		_, _ = fmt.Fprintf(h, "%d:", len(s))
		_, _ = h.Write([]byte(s))
	}
	return hex.EncodeToString(h.Sum(nil))
}
