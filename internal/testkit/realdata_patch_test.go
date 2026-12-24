package testkit

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/config"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
)

// ADR-0029 §5.5 (REALDATA-SH), DECISIONS 394: the patch inputs of tools/realdata-compile.sh.
const (
	realdataScript = "../../tools/realdata-compile.sh"
	realdataCommon = "../../tools/realdata-common.sh"
	patchMode      = "_patch"
	patchTarget    = "Config/a.canon"
	patchBefore    = "one\n"
	patchAfter     = "two\n"
	goodDiff       = "--- a/Config/a.canon\n+++ b/Config/a.canon\n@@ -1 +1 @@\n-one\n+two\n"
	badDiff        = "--- a/Config/a.canon\n+++ b/Config/a.canon\n@@ -1 +1 @@\n-absent\n+two\n"
	diffName       = "x.diff"
	exitNotApplied = 2
	shPatch        = "SH_PATCH"
	rdPatch        = "RD_PATCH"
	skipNoTools    = "the patch worker needs Linux, bash and patch"

	cMode       = "_c"
	cCompiler   = "gcc"
	cUnit       = "u.gen.c"
	cClean      = "int canon_probe(void);\nint canon_probe(void) { return 0; }\n"
	cUnused     = "int canon_probe(void);\nint canon_probe(void) { int unused; return 0; }\n"
	cShadow     = "int canon_probe(int a);\nint canon_probe(int a) { { int a = 1; return a; } }\n"
	cMutable    = "int canon_state = 1;\n"
	cOKRow      = "c/gcc\t" + cUnit + "\t"
	cDataRow    = "ct09\t" + cUnit + "\t"
	skipNoCTool = "the C worker needs Linux, bash, gcc, readelf, /usr/bin/time and a user systemd scope"
)

// scriptPath is the script's absolute path, it and the file it sources made inputs of the test (fixture.FileInput).
func scriptPath(t *testing.T) string {
	t.Helper()
	_, _ = config.Shells(), config.Compilers()
	fixture.FileInput(t, realdataCommon)
	return fixture.FileInput(t, realdataScript)
}

// patchRun runs the script's _patch worker on diff over a scratch Resource holding one file, naming the input when label is not empty; it returns the exit code, the stderr and the file after.
func patchRun(t *testing.T, diff, label string) (int, string, string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip(skipNoTools)
	}
	for _, tool := range []string{"bash", "patch"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(skipNoTools)
		}
	}
	dir := t.TempDir()
	file := filepath.Join(dir, filepath.FromSlash(patchTarget))
	if err := os.MkdirAll(filepath.Dir(file), dirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(patchBefore), fileMode); err != nil {
		t.Fatal(err)
	}
	diffPath := filepath.Join(t.TempDir(), diffName)
	if err := os.WriteFile(diffPath, []byte(diff), fileMode); err != nil {
		t.Fatal(err)
	}
	args := []string{scriptPath(t), patchMode, diffPath, dir}
	if label != "" {
		args = append(args, label)
	}
	var stderr bytes.Buffer
	cmd := exec.Command("bash", args...)
	cmd.Stderr = &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatal(err)
		}
		code = ee.ExitCode()
	}
	after, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return code, stderr.String(), string(after)
}

// ADR-0029 §5.5: SH_PATCH is applied by the same apply_patch as RD_PATCH; a diff that does not apply ends the run with exit 2 naming the input, and one that applies changes the file.
func TestRealdataPatchInputs(t *testing.T) {
	cases := []struct {
		name, diff, label string
		code              int
		message, after    string
	}{
		{"SH_PATCH that does not apply", badDiff, shPatch, exitNotApplied, shPatch + " does not apply", patchBefore},
		{"RD_PATCH that does not apply", badDiff, "", exitNotApplied, rdPatch + " does not apply", patchBefore},
		{"SH_PATCH that applies", goodDiff, shPatch, 0, "", patchAfter},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, stderr, after := patchRun(t, c.diff, c.label)
			if code != c.code || !strings.Contains(stderr, c.message) || after != c.after {
				t.Errorf("exit %d, stderr %q, file %q; want exit %d, %q, file %q", code, stderr, after, c.code, c.message, c.after)
			}
		})
	}
}

// cRun runs the script's _c worker on src with gcc and returns the result rows it wrote, one "kind unit peak seconds exit log" line each.
func cRun(t *testing.T, src string) []string {
	t.Helper()
	if runtime.GOOS != "linux" || exec.Command("systemd-run", "--user", "--scope", "-q", "true").Run() != nil {
		t.Skip(skipNoCTool)
	}
	for _, tool := range []string{"bash", cCompiler, "readelf", "/usr/bin/time"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(skipNoCTool)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, cUnit), []byte(src), fileMode); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "obj", cCompiler), dirMode); err != nil {
		t.Fatal(err)
	}
	results := filepath.Join(dir, "results.tsv")
	cmd := exec.Command("bash", scriptPath(t), cMode, cCompiler, cUnit)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "RD_RESULTS="+results, "RD_LOGS="+dir, "RD_OBJ="+filepath.Join(dir, "obj"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	rows, err := os.ReadFile(results)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(rows), "\n"), "\n")
}

// ADR-0030 §7.8, DECISIONS 732, 728, CODEGEN.md §9: the c kind of the release gate fails a unit that draws a warning of the C99 promise, and one that holds mutable data.
func TestRealdataCWorker(t *testing.T) {
	cases := []struct {
		name, src   string
		exit, state string
	}{
		{"a clean unit", cClean, "0", ""},
		{"an unused local", cUnused, "1", ""},
		{"a shadowed parameter (CODEGEN §9, beyond -Wall -Wextra)", cShadow, "1", ""},
		{"mutable data", cMutable, "0", cDataRow},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rows := cRun(t, c.src)
			if !strings.HasPrefix(rows[0], cOKRow) || strings.Split(rows[0], "\t")[4] != c.exit {
				t.Errorf("rows %q; want the first to be %q with exit %s", rows, cOKRow, c.exit)
			}
			if got := len(rows) == 2 && strings.HasPrefix(rows[1], c.state); got != (c.state != "") {
				t.Errorf("rows %q; want a second row %q: %t", rows, c.state, c.state != "")
			}
		})
	}
}
