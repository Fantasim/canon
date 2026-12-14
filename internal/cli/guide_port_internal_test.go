package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const goldenDir = "expected"

// guideExample ties a topic to the example project its fences reproduce, file for file.
type guideExample struct {
	topic, prefix, dir string
}

var guideExamples = []guideExample{
	{"port", "guide/legacyport/", "../../examples/guide/legacyport"},
	{"formulas", "guide/legacyformula/", "../../examples/guide/legacyformula"},
	{"stable", "features/ids/", "../../examples/features/ids"},
	{"binary", "guide/binarydata/", "../../examples/guide/binarydata"},
}

// DECISIONS 276: a guide topic with an example project holds its files, byte for byte.
func TestGuideTopicsAreTheirExamples(t *testing.T) {
	fences := allFences(t)
	for _, ex := range guideExamples {
		t.Run(ex.topic, func(t *testing.T) { checkGuideExample(t, ex, fences) })
	}
}

func checkGuideExample(t *testing.T, ex guideExample, fences []guideFence) {
	t.Helper()
	seen := map[string]bool{}
	for _, f := range fences {
		rel, ok := strings.CutPrefix(f.arg, ex.prefix)
		if f.topic != ex.topic || !ok {
			continue
		}
		seen[rel] = true
		want, err := os.ReadFile(filepath.Join(ex.dir, filepath.FromSlash(rel)))
		switch {
		case err != nil:
			t.Errorf("%s: %v", f, err)
		case string(want) != f.body:
			t.Errorf("%s: differs from %s", f, filepath.Join(ex.dir, rel))
		}
	}
	err := filepath.WalkDir(ex.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == goldenDir {
			return fs.SkipDir
		}
		rel, relErr := filepath.Rel(ex.dir, path)
		if relErr != nil || d.IsDir() || seen[filepath.ToSlash(rel)] {
			return relErr
		}
		t.Errorf("%s is in the example but not in `canon guide %s`", rel, ex.topic)
		return nil
	})
	if err != nil || len(seen) == 0 {
		t.Fatalf("walk: %v (%d files in the guide)", err, len(seen))
	}
}
