package cli_test

import (
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/golden"
)

// API.md W13, S5: a project reached through a symbolic link, as macOS's temporary directory is
// (/var leads to /private/var), prints TestWatch's goldens: a directory resolved through the
// link whose listing alone gained the build's `.canon/` re-checks no package.
func TestWatchThroughLink(t *testing.T) {
	cases, err := golden.Load("testdata/watch/*.txtar")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(path.Base(c.Path), func(t *testing.T) {
			want, err := c.Want()
			if err != nil {
				t.Fatal(err)
			}
			if got := watched(t, c.Archive, linkedDir(t)); got != string(want) {
				t.Errorf("through a symbolic link, the output differs:\n--- want\n%s\n--- got\n%s", want, got)
			}
		})
	}
}

// linkedDir is a new directory as a symbolic link reaches it; the test skips where none can be made.
func linkedDir(t *testing.T) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), linkName)
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	return link
}
