package cxxcache

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// Runner runs a command to its end and returns what it printed.
type Runner func(*exec.Cmd) ([]byte, error)

// building serialises the compiles of one key in this process: the second finds the first's result.
var building sync.Map

// meta is a kept compile: what it printed, and the file it wrote (none under -fsyntax-only or -o /dev/null).
type meta struct {
	Printed []byte
	HasFile bool
	Mode    os.FileMode
	Sum     []byte
}

// Run gives cmd's result from the cache under dir, or has run compile it and keeps a success.
// A command the package cannot key soundly goes to run untouched.
func Run(dir string, cmd *exec.Cmd, run Runner) ([]byte, error) {
	p, err := newPlan(cmd)
	if err != nil {
		return run(cmd)
	}
	mu, _ := building.LoadOrStore(p.key, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	c := cache{filepath.Join(dir, format)}
	if printed, ok := c.lookup(p); ok {
		return printed, nil
	}
	return c.compile(p, run)
}

// cache is a cache directory of one format.
type cache struct{ dir string }

// compile runs p's command with its dependency channels open, and stores a success.
// A command that fails with an option it was not given, the linker's or gcc's, runs again as given: that may be what failed.
func (c cache) compile(p *plan, run Runner) ([]byte, error) {
	work, err := os.MkdirTemp("", workDir)
	if err != nil {
		return run(p.cmd)
	}
	defer func() { _ = os.RemoveAll(work) }()
	start := time.Now()
	printed, err := run(p.traced(work))
	if err != nil && (p.links() || len(p.tracing) > 0) {
		return run(p.cmd)
	}
	if err != nil {
		return printed, err
	}
	_ = c.store(p, work, start, printed) // a result not kept is compiled again next time
	return printed, nil
}

// lookup finds p's result: for each dependency list seen under p's key, the result of the files' present bytes.
func (c cache) lookup(p *plan) ([]byte, bool) {
	dir := filepath.Join(c.dir, listsDir, p.key)
	lists, err := os.ReadDir(dir)
	if err != nil {
		return nil, false
	}
	for _, l := range lists {
		var deps reads
		if err := readJSON(filepath.Join(dir, l.Name()), &deps); err != nil {
			continue
		}
		key, err := p.resultKey(deps, time.Time{})
		if err != nil {
			continue
		}
		if printed, err := c.restore(p, key); err == nil {
			return printed, true
		}
	}
	return nil, false
}

// restore writes the result key into p's output and returns what the compile printed.
func (c cache) restore(p *plan, key string) ([]byte, error) {
	dir := c.resultDir(key)
	var m meta
	if err := readJSON(filepath.Join(dir, metaName), &m); err != nil {
		return nil, err
	}
	if !m.HasFile {
		return m.Printed, nil
	}
	sum, err := copyFile(filepath.Join(dir, outName), p.out, m.Mode)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(sum, m.Sum) {
		return nil, errUnkeyed
	}
	return m.Printed, nil
}

// store keeps what p's command printed and wrote, unless a dependency changed since start or the result names a directory of this run.
func (c cache) store(p *plan, work string, start time.Time, printed []byte) error {
	deps, err := p.dependencies(work)
	if err != nil {
		return err
	}
	key, err := p.resultKey(deps, start)
	if err != nil {
		return err
	}
	for _, obj := range p.objects {
		if _, err := p.contentOf(p.abs(obj), start); err != nil {
			return err
		}
	}
	stage := filepath.Join(c.dir, stageDir)
	if err := os.MkdirAll(stage, dirPerm); err != nil {
		return fmt.Errorf("stage: %w", err)
	}
	tmp, err := os.MkdirTemp(stage, "*")
	if err != nil {
		return fmt.Errorf("stage: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := p.stage(tmp, work, printed); err != nil {
		return err
	}
	if err := publish(tmp, c.resultDir(key)); err != nil {
		return err
	}
	return c.keepList(p, deps)
}

// keepList records that a compile of p's key read deps, the last step of a store: a list always leads to a whole result.
func (c cache) keepList(p *plan, deps reads) error {
	data, err := json.Marshal(deps)
	if err != nil {
		return fmt.Errorf("list: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Join(c.dir, stageDir), "*")
	if err != nil {
		return fmt.Errorf("list: %w", err)
	}
	_, werr := tmp.Write(data)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return publish(tmp.Name(), filepath.Join(c.dir, listsDir, p.key, hashOf(string(data))))
}

// resultDir is the directory of the result key.
func (c cache) resultDir(key string) string {
	return filepath.Join(c.dir, resultsDir, key[:fanOut], key)
}

// stage writes p's output and its meta into dir.
func (p *plan) stage(dir, work string, printed []byte) error {
	m := meta{Printed: printed, HasFile: p.out != ""}
	if p.names(printed, work) {
		return errUnkeyed
	}
	if m.HasFile {
		info, err := os.Stat(p.out)
		if err != nil {
			return fmt.Errorf("output: %w", err)
		}
		data, err := os.ReadFile(p.out)
		if err != nil {
			return fmt.Errorf("output: %w", err)
		}
		if p.names(data, work) {
			return errUnkeyed
		}
		m.Mode = info.Mode().Perm()
		if m.Sum, err = copyFile(p.out, filepath.Join(dir, outName), filePerm); err != nil {
			return err
		}
	}
	data, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("meta: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, metaName), data, filePerm); err != nil {
		return fmt.Errorf("meta: %w", err)
	}
	return nil
}

// publish renames from to its final path; another process having put the same content there first is a success.
func publish(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), dirPerm); err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	err := os.Rename(from, to)
	if _, serr := os.Stat(to); err != nil && serr == nil {
		err = os.RemoveAll(from)
	}
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	return nil
}

// copyFile copies from to a new file at to and returns the SHA-256 of its bytes. No process may be forked while
// to is open for writing: the child would hold it, and running it would fail with "text file busy" (go.dev/issue/22315).
func copyFile(from, to string, mode os.FileMode) ([]byte, error) {
	src, err := os.Open(from)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}
	defer func() { _ = src.Close() }()
	if err := os.Remove(to); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("copy: %w", err)
	}
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}
	h := sha256.New()
	_, cerr := io.Copy(io.MultiWriter(dst, h), src)
	if err := errors.Join(cerr, dst.Close()); err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}
	return h.Sum(nil), nil
}

// readJSON decodes the file at path into v.
func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("read: %w", err)
	}
	return nil
}
