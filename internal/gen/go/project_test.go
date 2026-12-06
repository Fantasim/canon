package gogen_test

import (
	"bytes"
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
)

// outRoot is the root every fixture project emits under: a file's path in a result is relative to it.
const outRoot = "@out/"

// projectFiles builds the Canon project of the directory src through the real pipeline, so the conformance vectors are the evaluator's, and returns the Go module the emits make (the root `out`, with its go.mod), twice, equal (CODEGEN.md §2.7). A finding whose code is not among allowed fails the test.
func projectFiles(t *testing.T, src string, allowed ...diag.Code) map[string][]byte {
	t.Helper()
	first, again := projectBuild(t, src, allowed...), projectBuild(t, src, allowed...)
	for _, path := range sortedPaths(first) {
		if !bytes.Equal(first[path], again[path]) {
			t.Errorf("%s differs between two builds", path)
		}
	}
	return first
}

func projectBuild(t *testing.T, src string, allowed ...diag.Code) map[string][]byte {
	t.Helper()
	res, err := openProject(t, src).Build(context.Background(), build.BuildOptions{Check: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Findings.List {
		if !slices.Contains(allowed, f.Code) {
			t.Errorf("%s %s", f.Code, f.Message)
		}
	}
	files := map[string][]byte{}
	for _, o := range res.Outputs {
		files[strings.TrimPrefix(o.Path, outRoot)] = o.Content
	}
	return files
}

// openProject opens a copy of the project in the directory src.
func openProject(t *testing.T, src string) *build.Project {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	p, err := build.Open(build.OS(), dir, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return p
}
