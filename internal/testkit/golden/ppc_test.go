package golden

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/ppc"
)

// The run of the example program on the interpreter: its memory and its steps, many times what it needs.
const (
	ppcMemory = 1 << 27
	ppcSteps  = 1 << 31
	ppcHere   = "."
)

// CODEGEN.md §8a.12 CBR-10, ADR-0031 §5.4, §9.2 BE-RUN
func TestBinaryExampleBigEndian(t *testing.T) {
	t.Parallel()
	if !readsC(runtime.GOOS) {
		t.Skipf(cLeftOut, runtime.GOOS)
	}
	tc := ppc.NewToolchain(t, t.TempDir())
	data := useData(t)
	host, _ := useBuild(t, useTree(t, cPlant{}), cBuilds(t)[0].row, useSources, cBuilds(t)[0].flags...)
	want, err := useRun(t, host, data)
	if err != nil {
		t.Fatal(err)
	}
	ppcHeld(t, want, data)
	files := ppcFiles(t, data)
	for _, v := range ppc.Variants() {
		t.Run(v.Name, func(t *testing.T) {
			t.Parallel()
			dir := useTree(t, cPlant{})
			flags := append([]string{useInclude, ppcHere, useInclude, "out/c/binary", useInclude, "out/staledep/c"}, v.Flags...)
			var objects []string
			for _, src := range useSources {
				objects = append(objects, tc.Compile(t, dir, filepath.FromSlash(src), flags...))
			}
			var out, stderr bytes.Buffer
			res, err := tc.Link(t, filepath.Join(dir, cProgram), objects...).Run(ppc.Config{
				Stdout: &out, Stderr: &stderr, Memory: ppcMemory, Steps: ppcSteps,
				Open: func(name string) (ppc.File, error) { return os.Open(filepath.Join(files, name)) },
			})
			if err != nil || res.Exit != 0 {
				t.Fatalf("exit %d: %v\n%s", res.Exit, err, stderr.String())
			}
			if out.String() != want {
				t.Errorf("on powerpc it prints otherwise:\n%s", dumpDiff(out.String(), want))
			}
			t.Logf("%d steps, %d files read", res.Steps, len(data))
		})
	}
}

// ppcHeld fails t unless the host's output holds each file of data: a dump of every value, and the refusal of the two
// damaged ones.
func ppcHeld(t *testing.T, out string, data map[string][]byte) {
	t.Helper()
	checks, dumps := useReport(out)
	for _, v := range useValues {
		if dumps[v.pkg+"."+v.value] == "" {
			t.Fatalf("the host's run dumps no %s.%s:\n%.500s", v.pkg, v.value, out)
		}
	}
	for value, file := range map[string]string{"items": useDamaged, "levels": useStale} { //canon:unordered each is checked alone
		if !strings.Contains(checks, useRefusal(t, value, data[file])+"\n") {
			t.Fatalf("the host's run does not refuse %s.cbin:\n%s", file, checks)
		}
	}
}

// ppcFiles is a directory holding each of data as <name>.cbin, as load_file.c asks for them.
func ppcFiles(t *testing.T, data map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	named := map[string][]byte{}
	for name, body := range data {
		named[name+".cbin"] = body
	}
	writeFiles(t, dir, named)
	return dir
}
