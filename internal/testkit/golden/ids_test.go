package golden

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"testing"

	"golang.org/x/tools/txtar"

	canon "github.com/fantasim/canonlang/api"
)

const (
	idsPackage   = "features.ids"
	schemaKey    = "$schema"
	idsSource    = "features/ids/ids.canon"
	idsTxtar     = "../../ir/testdata/schemas/ids.txtar"
	idsTxtarMark = "-- " + idsSource + " --\n"
)

// idsSchemas are the data files of features.ids and the `$schema` each carries: FINGERPRINT.md's Vector 11 (the coded table badges) and Vector 12 (the refs into it).
var idsSchemas = map[string]string{
	"badges.json":  "features.ids.Badge@df51d334",
	"rewards.json": "features.ids.Reward@798c3e66",
}

// FINGERPRINT.md Vectors 11 and 12, DECISIONS 621: out/data/badges.json and rewards.json of examples/features/ids carry the vectors' `$schema`s.
func TestIDsExampleSchemas(t *testing.T) {
	root, err := filepath.Abs(examplesDir)
	if err != nil {
		t.Fatal(err)
	}
	proj, roots, p := openExamples(t, root)
	res, err := p.Build(t.Context(), canon.BuildOptions{Packages: []string{idsPackage}, Targets: targetsFor(idsPackage)})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range res.Outputs {
		want, ok := idsSchemas[path.Base(o.Path)]
		if !ok || o.Target != canon.TargetJSON {
			continue
		}
		seen++
		src, found := resolveDisplay(o.Path, proj, roots)
		if !found {
			t.Fatalf("%s: unknown root", o.Path)
		}
		raw, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("%s: %v", o.Path, err)
		}
		var got string
		if err := json.Unmarshal(doc[schemaKey], &got); err != nil || got != want {
			t.Errorf("%s: %s = %q (%v), want %q", o.Path, schemaKey, got, err, want)
		}
	}
	if seen != len(idsSchemas) {
		t.Errorf("found %d of %d data files", seen, len(idsSchemas))
	}
}

// DECISIONS 621: examples/features/ids/ids.canon is byte for byte the file of internal/ir/testdata/schemas/ids.txtar.
func TestIDsExampleSource(t *testing.T) {
	archive, err := txtar.ParseFile(idsTxtar)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(examplesDir, filepath.FromSlash(idsSource)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range archive.Files {
		if f.Name == idsSource {
			if string(got) != string(f.Data) {
				t.Errorf("%s differs from the file of %s", idsSource, idsTxtar)
			}
			return
		}
	}
	t.Fatalf("%s: no %q file", idsTxtar, idsSource)
}
