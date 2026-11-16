package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/fantasim/canonlang/internal/project"
)

// writeProject writes the project's three files under out: project.canon, the package source and
// the go.mod of the Go output root (canon writes none).
func writeProject(out string, p probe) error {
	files := []struct {
		rel     string
		content []byte
	}{
		{project.FileName, []byte(projectText)},
		{canonFile, canonSource(p)},
		{goModFile, []byte(goModText)},
	}
	for _, f := range files {
		path := filepath.Join(out, filepath.FromSlash(f.rel))
		if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
			return fmt.Errorf("%w: %w", errWrite, err)
		}
		if err := os.WriteFile(path, f.content, filePerm); err != nil {
			return fmt.Errorf("%w: %w", errWrite, err)
		}
	}
	return nil
}
