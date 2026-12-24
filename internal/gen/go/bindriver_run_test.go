package gogen_test

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// bdOutcome is what a driver run did: its stdout, its stderr and its exit status.
type bdOutcome struct {
	out, err string
	status   int
}

// bdExec runs the driver exe with the argument mode over stdin text in.
func bdExec(t *testing.T, exe, in string, mode ...string) bdOutcome {
	t.Helper()
	cmd := exec.Command(exe, mode...)
	cmd.Stdin = strings.NewReader(in)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	o := bdOutcome{}
	if err := cmd.Run(); err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		o.status = ee.ExitCode()
	}
	o.out, o.err = stdout.String(), stderr.String()
	return o
}

// bdInput writes files in a new directory and is the driver's input for them: one `<value> <path>` line each, and the paths.
func bdInput(t *testing.T, files []diffFile) (in string, paths []string) {
	t.Helper()
	dir := t.TempDir()
	var b strings.Builder
	for i, f := range files {
		path := filepath.Join(dir, fmt.Sprintf("%06d%s", i, dataExt))
		if err := os.WriteFile(path, f.file, dataFilePerm); err != nil {
			t.Fatal(err)
		}
		b.WriteString(f.value + " " + path + "\n")
		paths = append(paths, path)
	}
	return b.String(), paths
}

// bdGood are the good files of the values of package pkg.
func bdGood(t *testing.T, b *bdBuilt, pkg string) []diffFile {
	t.Helper()
	var out []diffFile
	for _, v := range bdEmitted(b.d.pkgs[pkg]) {
		out = append(out, diffFile{v.Name, "as built", bdValue(t, b.d, pkg, v.Name).file})
	}
	return out
}

// bdPlant changes the text of a file of the built module before its driver is built: the file's path under the module, the text it is given.
type bdPlant struct {
	file  string
	apply func(text string) string
}

// bdReplace is a plant of every from by to.
func bdReplace(file, from, to string) bdPlant {
	return bdPlant{file, func(text string) string { return strings.ReplaceAll(text, from, to) }}
}

// bdPlants numbers the planted drivers, whose directories are the module's.
var bdPlants atomic.Int64

// bdPlanted is the driver of package pkg built with the plant applied: a plant in the driver's file is built beside the others in the module, whose readers are compiled once; a plant in the module's own files is built in a copy of it. A plant that changes nothing fails the test.
func bdPlanted(t *testing.T, b *bdBuilt, pkg string, p bdPlant) string {
	t.Helper()
	bdExeOf(t, b, pkg) // the readers are compiled once, before any plant builds beside them
	text := string(b.driverText(t, pkg))
	if p.file == bdDriverFile(pkg) {
		planted := p.apply(text)
		if planted == text {
			t.Fatalf("the plant changes nothing in %s", p.file)
		}
		return bdBuildDriver(t, b.dir, planted)
	}
	dir, err := os.MkdirTemp(bdDir, "plant-")
	if err != nil {
		t.Fatal(err)
	}
	if err := bdCopyModule(b.dir, dir, p); err != nil {
		t.Fatal(err)
	}
	return bdBuildDriver(t, dir, text)
}

// bdBuildDriver writes text as a new driver in the module dir and builds it.
func bdBuildDriver(t *testing.T, dir, text string) string {
	t.Helper()
	name := fmt.Sprintf("plant%d", bdPlants.Add(1))
	if err := os.MkdirAll(filepath.Join(dir, name), dataDirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name, "main.go"), []byte(text), dataFilePerm); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, name+".exe")
	cmd := exec.Command("go", "build", "-gcflags=-N -l", "-ldflags=-s -w", "-o", exe, "./"+name)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("a planted driver: %v\n%s", err, out)
	}
	return exe
}

// bdCopyModule copies the module in from to dir but its built drivers and go build's files beside one, plant applied to its file.
func bdCopyModule(from, dir string, p bdPlant) error {
	return filepath.WalkDir(from, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || strings.Contains(e.Name(), ".exe") {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if filepath.ToSlash(rel) == p.file {
			planted := p.apply(string(body))
			if planted == string(body) {
				return fmt.Errorf("the plant changes nothing in %s", p.file)
			}
			body = []byte(planted)
		}
		to := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(to), dataDirPerm); err != nil {
			return err
		}
		return os.WriteFile(to, body, dataFilePerm)
	})
}

// A module is copied while other tests build drivers in it: go build's own passing files beside a driver, gone before
// they are read, are no part of it.
func TestBinDriverCopyWhileBuilt(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	for _, name := range []string{"main.go", "plant1.exe"} {
		if err := os.WriteFile(filepath.Join(from, name), nil, dataFilePerm); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("gone", filepath.Join(from, "plant2.exe-go-tmp-umask")); err != nil {
		t.Skip(err)
	}
	if err := bdCopyModule(from, to, bdPlant{}); err != nil {
		t.Fatal(err)
	}
	if held, err := os.ReadDir(to); err != nil || len(held) != 1 || held[0].Name() != "main.go" {
		t.Errorf("copied %v, %v, want main.go alone", held, err)
	}
}

// bdDriverFile is the path of the driver of package pkg in the module.
func bdDriverFile(pkg string) string { return "drv_" + pkg + "/main.go" }

// bdCmd is the command running the driver exe with the argument mode.
func bdCmd(exe string, mode ...string) func() *exec.Cmd {
	return func() *exec.Cmd { return exec.Command(exe, mode...) }
}

// readModuleFile is the file of the module in dir at the slash path name.
func readModuleFile(dir, name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
}
