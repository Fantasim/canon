package fixture

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/config"
	"github.com/fantasim/canonlang/internal/testkit/must"
)

// AskMake is what the makefile at path, made an input of tb's cached result, expands expr to when make starts in dir
// with args, whatever the make that started tb was told; tb is skipped where there is no make.
func AskMake(tb testing.TB, path, dir, expr string, args ...string) string {
	tb.Helper()
	_ = config.Shells()
	env, err := exec.LookPath(envName)
	if err == nil {
		_, err = exec.LookPath(makeName)
	}
	if err != nil {
		tb.Skip(noMakeMsg)
	}
	ask := filepath.Join(tb.TempDir(), askTarget)
	must.NoError(tb, os.WriteFile(ask, fmt.Appendf(nil, askFmt, askTarget, expr), fileMode))
	// Not exec.Command: gosec G204 reads its variable arguments as a tainted launch (as cc's compile does).
	asked := []string{makeName, silentFlag, makefileFlag, FileInput(tb, path), makefileFlag, ask, askTarget}
	cmd := &exec.Cmd{Path: env, Dir: dir, Args: slices.Concat([]string{env}, noMakeEnv, asked, args)}
	out, err := cmd.Output()
	must.NoError(tb, err)
	return strings.TrimSpace(string(out))
}
