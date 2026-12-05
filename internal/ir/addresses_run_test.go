package ir_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	addressesProject = "testdata/e2e/addresses/project.txtar"
	addressesDir     = "testdata/e2e/addresses"
	addressesOK      = " ok"
)

// addressesCheck is the name a probe gives each of its checks: Check("name", …) in C++, check("name", …) in TypeScript, check(t, "name", …) in Go.
var addressesCheck = regexp.MustCompile(`[Cc]heck\((?:t, )?"([^"]+)"`)

// addressesLine is a line a probe prints for a check that holds.
var addressesLine = regexp.MustCompile(`^[a-z0-9-]+ ok$`)

// addressesWant is the output a probe prints when every check holds: `<name> ok` for each check of its source, in order, the number of them being the one pinned for that probe.
func addressesWant(t *testing.T, name string, checks int) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(addressesDir, name))
	if err != nil {
		t.Fatal(err)
	}
	var want strings.Builder
	for _, m := range addressesCheck.FindAllStringSubmatch(string(src), -1) {
		want.WriteString(m[1] + addressesOK + "\n")
	}
	if n := strings.Count(want.String(), "\n"); n != checks {
		t.Fatalf("%s names %d checks, want the %d pinned here: a check was deleted or added", name, n, checks)
	}
	return want.String()
}

// addressesCopy copies the probe source name to path.
func addressesCopy(t *testing.T, name, path string) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(addressesDir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), e2eDirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, src, e2eFileMode); err != nil {
		t.Fatal(err)
	}
}
