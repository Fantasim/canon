package gogen_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"golang.org/x/tools/txtar"
)

const (
	letPathProject  = "testdata/letpath/project.txtar"
	letPathGolden   = "testdata/letpath/golden"
	letPathGenDir   = "gen"
	letPathGoMod    = "go.mod"
	letPathMain     = "main.go"
	letPathModule   = "module example.com/gen\n\ngo "
	letPathModEnd   = "\n"
	letPathAnswer   = "answers:lines.l%02d.text"
	letPathLines    = 12
	letPathDataFrom = 8
	letPathJSON     = "json"
	letPathBaked    = "demo"
	letPathData     = "dat"
	letPathTypes    = "typ"
	letPathRun      = "run"
	letPathDirPerm  = 0o755
	letPathFilePerm = 0o644
	letPathGenFile  = "%s/%s.gen.go"
	letPathRow      = `{"s": "b", "o": "a", "l": ["a", "b"], "n": 9, "t": "y", "u": "x", "m": {"k": "a"}}`
	letPathRowWant  = "row b a 2 a 9 y x 1\n"
)

// letPathPackages are the three packages of the fixture, one emit mode each: baked, data and types.
var letPathPackages = []string{letPathBaked, letPathData, letPathTypes}

// letPathBuild writes the fixture project under a temporary directory, builds its Go and JSON, and returns the project and the generated tree.
func letPathBuild(t *testing.T) (*canon.Project, string) {
	t.Helper()
	archive, err := txtar.ParseFile(letPathProject)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range archive.Files {
		files[f.Name] = f.Data
	}
	return letPathBuildFiles(t, files)
}

// letPathBuildFiles builds the Go, JSON and binary data files of the project files, named from its root.
func letPathBuildFiles(t *testing.T, files map[string][]byte) (*canon.Project, string) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range sortedPaths(files) {
		letPathWrite(t, filepath.Join(dir, filepath.FromSlash(name)), files[name])
	}
	p, err := canon.Open(dir, canon.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Build(context.Background(), canon.BuildOptions{Targets: []canon.Target{canon.TargetGo, canon.TargetJSON, canon.TargetBin}})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if res.Check.Summary.Errors > 0 {
		t.Fatalf("build: %+v", res.Check.Findings)
	}
	return p, filepath.Join(dir, letPathGenDir)
}

func letPathWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), letPathDirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, letPathFilePerm); err != nil {
		t.Fatal(err)
	}
}

// CODEGEN.md §5.8; DECISIONS 315, 481, 567 (TYPES.md §10.2): every shape of a ref through a let path builds in the baked, data and types emits; the baked Go equals the golden.
func TestLetPathGolden(t *testing.T) {
	_, gen := letPathBuild(t)
	files := map[string][]byte{}
	var paths []string
	for _, pkg := range letPathPackages[:1] {
		path := fmt.Sprintf(letPathGenFile, pkg, pkg)
		data, err := os.ReadFile(filepath.Join(gen, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		files[path] = data
		paths = append(paths, path)
	}
	checkGoldens(t, files, paths, letPathGolden)
}

// letPathAnswers is what the evaluator's answers package prints from line from on.
func letPathAnswers(t *testing.T, p *canon.Project, from int) string {
	t.Helper()
	var out strings.Builder
	for i := from; i < letPathLines; i++ {
		v, err := p.Value(context.Background(), fmt.Sprintf(letPathAnswer, i))
		if err != nil {
			t.Fatal(err)
		}
		out.WriteString(v.String() + "\n")
	}
	return out.String()
}

// CODEGEN.md §5.8; DECISIONS 315, 481, 567 (TYPES.md §10.2): the generated module is gofmt-clean and vet-clean, and a let-path ref holds the key the evaluator answers: baked from its getters, data from the JSON the build wrote, types as a compiled class.
func TestLetPathRuns(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	p, gen := letPathBuild(t)
	letPathWrite(t, filepath.Join(gen, letPathGoMod), []byte(letPathModule+goVersion(t)+letPathModEnd))
	for i, src := range []string{letPathBakedRunner, letPathDataRunner, letPathTypesRunner} {
		letPathWrite(t, filepath.Join(gen, letPathRun, letPathPackages[i], letPathMain), []byte(src))
	}
	if out := run(t, gen, exec.Command("gofmt", "-s", "-l", ".")); len(out) > 0 {
		t.Errorf("gofmt -s would change:\n%s", out)
	}
	run(t, gen, exec.Command("go", "vet", "./..."))
	want := letPathAnswers(t, p, 0)
	if got := run(t, gen, exec.Command("go", "run", "./"+letPathRun+"/"+letPathBaked)); string(got) != want {
		t.Errorf("baked prints\n%s\nwant\n%s", got, want)
	}
	wantData := letPathAnswers(t, p, letPathDataFrom)
	got := run(t, gen, exec.Command("go", "run", "./"+letPathRun+"/"+letPathData, filepath.Join(gen, letPathJSON)))
	if string(got) != wantData {
		t.Errorf("data prints\n%s\nwant\n%s", got, wantData)
	}
	got = run(t, gen, exec.Command("go", "run", "./"+letPathRun+"/"+letPathTypes, letPathRow))
	if string(got) != letPathRowWant {
		t.Errorf("types prints\n%s\nwant\n%s", got, letPathRowWant)
	}
}
