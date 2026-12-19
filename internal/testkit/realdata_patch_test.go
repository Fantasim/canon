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
)

// ADR-0029 §5.5 (REALDATA-SH), DECISIONS 394: the patch inputs of tools/realdata-compile.sh.
const (
	realdataScript = "../../tools/realdata-compile.sh"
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
)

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
	args := []string{realdataScript, patchMode, diffPath, dir}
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
