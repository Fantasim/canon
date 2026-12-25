package ppc

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/cc/config"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// libcFiles are the freestanding C library: its headers under include, and its one source.
//
//go:embed libc
var libcFiles embed.FS

// A Toolchain builds programs for the interpreter, under one directory of objects.
type Toolchain struct {
	row    cc.Row
	linker string
	// lib is the directory the library is written in, with its headers under include.
	lib, object string
}

// NewToolchain writes the C library under dir and compiles it. The test is skipped where clang or ld.lld is missing,
// or where clang cannot build for powerpc; it fails there under CANON_REQUIRE_CC.
func NewToolchain(t *testing.T, dir string) Toolchain {
	t.Helper()
	linker, err := exec.LookPath(linkerProgram)
	if err != nil {
		gate(t, noLinkerMsg)
	}
	rows := cc.ReaderRows(t)
	i := slices.IndexFunc(rows, func(r cc.Row) bool { return r.Name == powerpcRow })
	if i < 0 {
		gate(t, noRowMsg)
	}
	tc := Toolchain{row: rows[i], linker: linker, lib: filepath.Join(dir, libcDir)}
	tc.row.Flags = append(slices.Clone(tc.row.Flags), softFloat, undefineLinux, systemInclude, filepath.Join(tc.lib, includeDir))
	writeLibrary(t, tc.lib)
	tc.object = tc.Compile(t, tc.lib, libcSource, optimised)
	return tc
}

func gate(t *testing.T, why string) {
	t.Helper()
	if config.RequireCC() {
		t.Fatal(why)
	}
	t.Skip(why)
}

// writeFile writes the file of libcFiles named name under dir, without its .txt.
func writeFile(dir, name string) error {
	text, err := libcFiles.ReadFile(name)
	if err != nil {
		return fmt.Errorf("library: %w", err)
	}
	to := filepath.Join(dir, filepath.FromSlash(strings.TrimSuffix(strings.TrimPrefix(name, libcDir+"/"), path.Ext(name))))
	if err := os.MkdirAll(filepath.Dir(to), dirPerm); err != nil {
		return fmt.Errorf("library: %w", err)
	}
	if err := os.WriteFile(to, text, filePerm); err != nil {
		return fmt.Errorf("library: %w", err)
	}
	return nil
}

// writeLibrary writes libcFiles under dir, each without its .txt.
func writeLibrary(t *testing.T, dir string) {
	t.Helper()
	err := fs.WalkDir(libcFiles, libcDir, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		return writeFile(dir, name)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Compile compiles source, a file of dir, with the toolchain's flags and then flags, through cc.Object, and returns the object.
func (tc Toolchain) Compile(t *testing.T, dir, source string, flags ...string) string {
	t.Helper()
	return cc.Object(t, dir, tc.row, source, flags...)
}

// Link links objects with the C library into the program out and loads it.
func (tc Toolchain) Link(t *testing.T, out string, objects ...string) *Program {
	t.Helper()
	args := slices.Concat([]string{tc.linker}, linkFlags, []string{outputFlag, out, tc.object}, objects)
	cmd := &exec.Cmd{Path: tc.linker, Args: args}
	if printed, err := cxx.Combined(cmd); err != nil || len(printed) != 0 {
		t.Fatalf("link %s: %v\n%s", out, err, printed)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
