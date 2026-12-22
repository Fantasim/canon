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
)

// plan is a compile command read for the cache: its key, and what its files are named relative to.
type plan struct {
	cmd *exec.Cmd
	// cwd is the directory the command runs in; out the absolute path it writes, "" for none.
	cwd, out string
	// roots are this run's own directories, replaced by a token in every name.
	roots []string
	// dirs are the directories the command searches for headers, sources and objects its inputs, all as it names them.
	dirs, sources, objects []string
	// flags are the arguments that name no file, which the compiler's search path may depend on.
	flags []string
	// fields are the normalised arguments and the bytes they name; system the compiler's own header directories.
	fields, system []string
	key            string
	plain          bool // stops before the linker: -c, -S or -fsyntax-only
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
	p := &plan{cmd: cmd, cwd: cwd}
	p.name(cmd.Path)
	where := p.name(cwd)
	if !p.inTemp(cwd) {
		p.roots = append(p.roots, cwd)
		where = p.name(cwd) + slash + filepath.Base(cwd)
	}
	if err := p.readArgs(cmd.Args[1:]); err != nil {
		return nil, err
	}
	if len(p.sources)+len(p.fields) == 0 || (p.out == "" && !p.discards()) {
		return nil, errUnkeyed
	}
	id, err := identify(cmd, lang, p.flags)
	if err != nil {
		return nil, err
	}
	p.system = id.dirs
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
func (p *plan) inTemp(path string) bool { return strings.HasPrefix(path, os.TempDir()+slash) }

// name is path with this run's directories as tokens: a tempRoot under the temporary directory, numbered in order of
// appearance, and the working directory of a command that runs elsewhere. A relative path is kept.
func (p *plan) name(path string) string {
	if !filepath.IsAbs(path) {
		return path
	}
	if rest, ok := strings.CutPrefix(path, os.TempDir()+slash); ok {
		root := os.TempDir() + slash + strings.TrimSuffix(tempRoot.FindString(rest), slash)
		if !slices.Contains(p.roots, root) {
			p.roots = append(p.roots, root)
		}
	}
	for i, root := range p.roots {
		if rest, ok := strings.CutPrefix(path, root); ok && (rest == "" || strings.HasPrefix(rest, slash)) {
			return rootToken + strconv.Itoa(i) + rest
		}
	}
	return path
}

// spelled undoes name: the path as the command would name it, relative or absolute.
func (p *plan) spelled(name string) (string, error) {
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

// names reports whether text holds one of this run's directories, which another run's would differ in.
func (p *plan) names(text []byte, work string) bool {
	return slices.ContainsFunc(append(slices.Clone(p.roots), work), func(root string) bool {
		return bytes.Contains(text, []byte(root))
	})
}

// traced is the command with its dependency channels writing into work, where its temporary files go too.
func (p *plan) traced(work string) *exec.Cmd {
	c := &exec.Cmd{Path: p.cmd.Path, Args: slices.Clone(p.cmd.Args), Dir: p.cmd.Dir}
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

// hashOf is the SHA-256 of parts, each with its length, in hex.
func hashOf(parts ...string) string {
	h := sha256.New()
	for _, s := range parts {
		_, _ = fmt.Fprintf(h, "%d:", len(s))
		_, _ = h.Write([]byte(s))
	}
	return hex.EncodeToString(h.Sum(nil))
}
