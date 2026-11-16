package benchkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ClearCache removes canon's state directory name from the project dir so the next command starts
// cold. A hidden top-level directory of another name is state canon now writes elsewhere: the bench
// would silently stop being cold, so it fails the test, naming both.
func ClearCache(t *testing.T, dir, name string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), hiddenPrefix) && e.Name() != name {
			t.Fatalf(strayStateFmt, dir, e.Name(), name)
		}
	}
	if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}
