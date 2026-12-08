package golden

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

const (
	dataLinkPattern = `(?m)^\s*@reload\b|\bemit\s+(?:go|cpp|ts)\s*\{[^}]*\bmode:\s*data\b`
	jsonEmitPattern = `(?m)^emit\s+json\s*\{`
	binEmitPattern  = `(?m)^emit\s+bin\s*\{`
	canonExt        = ".canon"
)

var (
	dataLinkRe = regexp.MustCompile(dataLinkPattern)
	jsonEmitRe = regexp.MustCompile(jsonEmitPattern)
	binEmitRe  = regexp.MustCompile(binEmitPattern)
)

// exampleSource is the text of the .canon files directly in dir, joined.
func exampleSource(t *testing.T, dir string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*"+canonExt))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(data)
		b.WriteString("\n")
	}
	return b.String()
}

// ADR-0028 §4 MIGRATE-EMITBIN, WIRE.md §8.6 (EMT-03/05, RLD-01): every example with a data-mode code emit or a `@reload` value that writes a data file holds an `emit bin`, and its MANIFEST lists a .cbin, so TestBinaryRoundTrip cannot pass on no file.
func TestMigratedExamplesHaveBin(t *testing.T) {
	root, err := filepath.Abs(examplesDir)
	if err != nil {
		t.Fatal(err)
	}
	manifests, err := discoverManifests(root)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, m := range manifests {
		expected := filepath.Dir(m)
		name := manifestName(root, expected)
		src := exampleSource(t, filepath.Dir(expected))
		if !dataLinkRe.MatchString(src) || !jsonEmitRe.MatchString(src) {
			continue
		}
		checked++
		entries, err := parseManifest(expected)
		if err != nil {
			t.Fatal(err)
		}
		if !binEmitRe.MatchString(src) {
			t.Errorf("%s: a data-mode emit or a @reload value and an emit json, but no emit bin", name)
		}
		if len(binGoldens(entries)) == 0 {
			t.Errorf("%s: MANIFEST lists no %s golden", name, types.BinaryDataExt)
		}
	}
	if checked == 0 {
		t.Fatal("no example has a data-mode emit or a @reload value beside an emit json")
	}
}
