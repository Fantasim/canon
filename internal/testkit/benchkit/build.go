package benchkit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// BuildCanon installs cmd/canon of the module holding the working directory (under go test, the
// test's package directory: the root is the nearest go.mod above it) into the test's directory.
func BuildCanon(ctx context.Context, t *testing.T) string {
	t.Helper()
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cmd := exec.CommandContext(ctx, GoTool, "install", canonPath)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), goBinEnv+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go install: %v\n%s", err, out)
	}
	return filepath.Join(dir, canonBin)
}

// moduleRoot is the nearest directory at or above the working directory that holds a go.mod.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("the module root: %w", err)
	}
	for {
		_, err := os.Stat(filepath.Join(dir, goModName))
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("the module root: %w", err)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errNoModule
		}
		dir = parent
	}
}
