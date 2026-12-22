package fixture

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/must"
)

// Project is the real path of a copy, in a temporary directory of tb, of the module's project directory src, named
// relative to the test's package; an absolute src is returned as it is. A project opened in place has a load's link
// walk stat the module root, and go test then runs the package again whenever a file there is replaced.
func Project(tb testing.TB, src string) string {
	tb.Helper()
	if filepath.IsAbs(src) {
		return filepath.ToSlash(src)
	}
	dir, err := filepath.EvalSymlinks(tb.TempDir())
	must.NoError(tb, err)
	dir = filepath.Join(dir, filepath.Base(src))
	must.NoError(tb, copyDir(dir, src))
	return filepath.ToSlash(dir)
}

// copyDir copies src to dir; its error names src, which os.DirFS's own does not.
func copyDir(dir, src string) error {
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		return fmt.Errorf("%w: %s: %w", errCopy, src, err)
	}
	return nil
}
