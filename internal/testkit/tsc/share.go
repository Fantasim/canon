package tsc

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// job is one test's compile: its files, all under root, the directory it writes, "" for a check alone, and whether
// its test expects an error.
type job struct {
	wrong     bool
	root, out string
	files     []string
	printed   string
	err       error
	done      bool
}

// command is a compiler and the flags it takes beside Args.
type command struct {
	tc     Toolchain
	script string
	flags  []string
}

// queue holds the jobs waiting for one command; the one whose turn it is compiles all of them.
type queue struct {
	turn    sync.Mutex
	mu      sync.Mutex
	waiting []*job
}

// queues are the process's queues, by lane.
var queues sync.Map

// lane is a command, and whether its jobs are expected to fail.
type lane struct {
	command string
	wrong   bool
}

// Check type-checks files with c under Args and flags, --noEmit, and returns what c printed about them and its error.
// Checks waiting at the same time share one program, TypeScript's own libraries being most of a compile's work: files
// pass only in a run that finds no error at all, and are compiled alone when sharing could tell them anything else.
func (tc Toolchain) Check(c Compiler, flags []string, files ...string) (string, error) {
	return tc.queued(c, append([]string{flagNoEmit}, flags...), &job{root: commonDir(files), files: files})
}

// CheckWrong is Check for files a test expects an error in: they share among themselves, so that no other check's
// program, which must run again without them, holds one.
func (tc Toolchain) CheckWrong(c Compiler, files ...string) (string, error) {
	return tc.queued(c, []string{flagNoEmit}, &job{root: commonDir(files), files: files, wrong: true})
}

// Emit compiles files, all under root, with c into out, a directory that is empty or does not exist yet, sharing as Check does.
func (tc Toolchain) Emit(c Compiler, root, out string, files ...string) (string, error) {
	return tc.queued(c, nil, &job{root: root, out: out, files: files})
}

// queued compiles j with the jobs waiting beside it.
func (tc Toolchain) queued(c Compiler, flags []string, j *job) (string, error) {
	j.resolve()
	q, _ := queues.LoadOrStore(lane{c.Script + flagSep + strings.Join(flags, flagSep), j.wrong}, new(queue))
	q.(*queue).do(j, command{tc, c.Script, flags})
	return j.printed, j.err
}

// resolve replaces j's paths by those tsc prints and resolves imports to: macOS reaches its temporary directory through a link.
func (j *job) resolve() {
	files := slices.Clone(j.files)
	for i, f := range files {
		files[i] = realPath(f)
	}
	j.root, j.files = realPath(j.root), files
}

// realPath is path with every link followed, or path itself when it does not exist.
func realPath(path string) string {
	if real, ok := fromHere(path); ok {
		return real
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

// fromHere is realPath followed from the working directory, not from the top: go test then records none of the
// directories above it, the module's root among them, where any file added or replaced would run the test again.
func fromHere(path string) (string, bool) {
	wd, err := syscall.Getwd() // os.Getwd may give a name that holds a link
	if err != nil || path != filepath.Clean(path) {
		return "", false // Rel would drop a link before a ..
	}
	rel, err := filepath.Rel(wd, path)
	if err != nil {
		return "", false
	}
	real, err := filepath.EvalSymlinks(rel)
	if err == nil && !filepath.IsAbs(real) {
		real = filepath.Join(wd, real)
	}
	return real, err == nil
}

// do adds j and waits for its turn: j was then compiled by the job before, or compiles every job waiting with it.
func (q *queue) do(j *job, cmd command) {
	q.mu.Lock()
	q.waiting = append(q.waiting, j)
	q.mu.Unlock()
	q.turn.Lock()
	defer q.turn.Unlock()
	if j.done {
		return
	}
	defer cxx.Hold()()
	q.mu.Lock()
	jobs := q.waiting
	q.waiting = nil
	q.mu.Unlock()
	cmd.compile(jobs)
}

// compile does jobs: together those that can share a program, again without the ones it found wrong until a run is
// clean, since tsc says nothing of types while a file has a syntax error; then alone each job left.
func (c command) compile(jobs []*job) {
	var shared []*job
	for _, j := range jobs {
		if len(jobs) > 1 && j.closed() && !slices.ContainsFunc(shared, j.overlaps) {
			shared = append(shared, j)
		}
	}
	for len(shared) > 1 && c.together(shared) {
		shared = slices.DeleteFunc(shared, func(j *job) bool { return j.done })
	}
	for _, j := range jobs {
		if !j.done {
			j.printed, j.err = c.run(j, "")
			j.done = true
		}
	}
}

// overlaps reports whether one of the two roots holds the other: an error could then not be told j's or o's.
func (j *job) overlaps(o *job) bool { return under(j.root, o.root) || under(o.root, j.root) }

// under reports whether path is dir or lies in it.
func under(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

// run compiles j alone, in the directory dir; a compiler still running after compileTimeout is killed.
func (c command) run(j *job, dir string, flags ...string) (string, error) {
	args := []string{c.tc.Node, c.script}
	if j.out != "" {
		args = append(args, flagOutDir, j.out, flagRootDir, j.root)
	}
	args = append(append(append(args, flags...), c.flags...), Args(c.tc.Typings, j.files...)...)
	var out bytes.Buffer
	// Not exec.CommandContext: gosec G204 reads its variable path as a tainted launch (as testkit/shell does).
	cmd := &exec.Cmd{Path: c.tc.Node, Args: args, Dir: dir, Stdout: &out, Stderr: &out}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf(noStartFmt, c.tc.Node, err)
	}
	timer := time.AfterFunc(compileTimeout, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	err := cmd.Wait()
	return out.String(), err
}

// together compiles jobs as one program rooted at the top of the file system, whose errors then name each file by its
// whole path. It does every job when the run is clean, else those with an error; false when it can do none surely.
func (c command) together(jobs []*job) bool {
	all := &job{root: filepath.VolumeName(jobs[0].root) + slash}
	for _, j := range jobs {
		all.files = append(all.files, j.files...)
	}
	if jobs[0].out != "" {
		out, err := os.MkdirTemp("", sharedOut)
		if err != nil {
			return false
		}
		defer func() { _ = os.RemoveAll(out) }()
		all.out = out
	}
	printed, err := c.run(all, all.root, flagListFiles)
	errs, files := listed(printed)
	parts, ok := split(errs, jobs, all.root)
	if !ok || (err == nil) != (errs == "") || !c.ownFiles(files, jobs) {
		return false
	}
	did := false
	for i, j := range jobs {
		if (err != nil && parts[i] == "") || !j.take(all) {
			continue
		}
		j.printed, j.err, j.done, did = parts[i], err, true, true
	}
	return did
}

// take moves what all wrote for j's root to j's own directory, and reports whether it could.
func (j *job) take(all *job) bool {
	if j.out == "" {
		return true
	}
	_ = os.Remove(j.out) // an empty directory: a rename does not replace one everywhere
	return os.Rename(filepath.Join(all.out, below(j.root, all.root)), j.out) == nil
}

// listed parts what a run printed under --listFiles: its errors, and the absolute paths of the program's files.
func listed(printed string) (errs string, files []string) {
	for line := range strings.Lines(printed) {
		if path := strings.TrimSpace(line); filepath.IsAbs(path) && !strings.ContainsAny(line[:1], indents) {
			files = append(files, path)
			continue
		}
		errs += line
	}
	return errs, files
}

// ownFiles reports whether each of the program's files is the toolchain's own, or an isolated module under a job's
// root that names no file outside it: --rootDir refuses one under another's root to a job that writes, and a library of
// the compiler named by its path would be every job's.
func (c command) ownFiles(files []string, jobs []*job) bool {
	tools := realPath(filepath.Dir(c.tc.Typings))
	var ours, roots []string
	for _, f := range files {
		if real := realPath(f); !under(real, tools) {
			ours = append(ours, real)
		}
	}
	for _, j := range jobs {
		roots = append(roots, j.root)
	}
	return allIsolated(ours) && allUnder(ours, roots) && importsStay(ours, roots)
}

// below is path without the root it lies in.
func below(path, root string) string {
	return strings.TrimPrefix(filepath.ToSlash(path), filepath.ToSlash(root))
}

// split gives each job the error lines about its files, a line that starts with a space going with the one before it;
// false when a line names no job's file.
func split(errs string, jobs []*job, top string) ([]string, bool) {
	parts, owner := make([]string, len(jobs)), -1
	for line := range strings.Lines(errs) {
		if !strings.ContainsAny(line[:1], indents) {
			owner = slices.IndexFunc(jobs, func(j *job) bool { return strings.HasPrefix(line, below(j.root, top)+slash) })
		}
		if owner < 0 {
			return nil, false
		}
		parts[owner] += line
	}
	return parts, true
}

// commonDir is the deepest directory holding every one of files, "" when there is none.
func commonDir(files []string) string {
	if len(files) == 0 {
		return ""
	}
	dir := filepath.Dir(files[0])
	for _, f := range files {
		for !under(f, dir) && dir != filepath.Dir(dir) {
			dir = filepath.Dir(dir)
		}
	}
	return dir
}
