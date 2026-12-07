package golden

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/project"
)

const (
	fixtureProject = "project acme {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n  go_module {\n    out: \"example.com/out\"\n  }\n}\n"
	fixturePackage = "/// A.\npackage a\n\n/// A spec.\nrecord Spec {\n  /// A weight.\n  w: Int\n}\n\n/// The specs.\nlet specs: table Spec = { x { w: 1 }, y { w: 2 } }\n\n" +
		"emit json { out: \"@out/\", values: [specs] }\nemit bin { out: \"@out/\", values: [specs] }\n"
	fixtureBin  = "specs.cbin"
	fixtureJSON = "specs.json"
)

// binFixture is a built project with an emit json and an emit bin, its two outputs copied as the goldens of an expected/ directory with their MANIFEST; it returns the project and that directory.
func binFixture(t *testing.T) (*build.Project, string) {
	t.Helper()
	dir := t.TempDir()
	for name, src := range map[string]string{"project.canon": fixtureProject, "a/a.canon": fixturePackage} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), dirPerm); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), filePerm); err != nil {
			t.Fatal(err)
		}
	}
	built, err := canon.Open(filepath.ToSlash(dir), canon.Options{Cache: "off"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = built.Close() }()
	if res, err := built.Build(context.Background(), canon.BuildOptions{}); err != nil || res.Check.Summary.Errors != 0 {
		t.Fatalf("build: %v %v", err, res)
	}
	p, err := build.Open(project.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	expected := filepath.Join(dir, expectedDir)
	if err := os.MkdirAll(expected, dirPerm); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{fixtureBin, fixtureJSON} {
		data, err := os.ReadFile(filepath.Join(dir, "out", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(expected, name), data, filePerm); err != nil {
			t.Fatal(err)
		}
	}
	manifest := "out/specs.json specs.json\nout/specs.cbin specs.cbin\n"
	if err := os.WriteFile(filepath.Join(expected, manifestFile), []byte(manifest), filePerm); err != nil {
		t.Fatal(err)
	}
	return p, expected
}

// ADR-0028 §4 TESTKIT-DUMP: -update writes the .dump of a .cbin golden, a plain run compares it and fails on a missing, stale or listed .dump, and on an orphan.
func TestDumpWriteAndCompare(t *testing.T) {
	p, expected := binFixture(t)
	if err := compareDump(p, expected, fixtureBin, nil, false); !errors.Is(err, errDumpMissing) {
		t.Fatalf("no .dump, no -update: %v", err)
	}
	if problems := dumpProblems(expected); len(problems) != 1 || !errors.Is(problems[0], errDumpMissing) {
		t.Fatalf("dumpProblems with no .dump: %v", problems)
	}
	if err := compareDump(p, expected, fixtureBin, nil, true); err != nil {
		t.Fatal(err)
	}
	if err := compareDump(p, expected, fixtureBin, nil, false); err != nil {
		t.Fatalf("fresh .dump: %v", err)
	}
	if problems := dumpProblems(expected); len(problems) != 0 {
		t.Fatalf("dumpProblems with a .dump: %v", problems)
	}
	dump := filepath.Join(expected, fixtureBin+dumpExt)
	if err := os.WriteFile(dump, []byte("stale\n"), filePerm); err != nil {
		t.Fatal(err)
	}
	if err := compareDump(p, expected, fixtureBin, nil, false); !errors.Is(err, errDumpStale) {
		t.Fatalf("stale .dump: %v", err)
	}
	if err := os.WriteFile(filepath.Join(expected, manifestFile), []byte("out/specs.cbin.dump specs.cbin.dump\n"), filePerm); err != nil {
		t.Fatal(err)
	}
	problems := dumpProblems(expected)
	if len(problems) != 2 || !errors.Is(problems[0], errDumpListed) || !errors.Is(problems[1], errDumpOrphan) {
		t.Fatalf("a listed .dump and an orphan: %v", problems)
	}
}

// ADR-0028 §10 D-BINACCEPT: a .cbin golden decodes to its emit json golden; a corrupted .cbin, a changed .json and an unlisted .json each fail.
func TestRoundTripFixture(t *testing.T) {
	p, expected := binFixture(t)
	goldens := []string{fixtureJSON, fixtureBin}
	if err := roundTrip(p, expected, fixtureBin, goldens, nil); err != nil {
		t.Fatalf("round trip: %v", err)
	}
	if err := roundTrip(p, expected, fixtureBin, []string{fixtureBin}, nil); !errors.Is(err, errBinNoMate) {
		t.Fatalf("no json golden listed: %v", err)
	}
	jsonPath := filepath.Join(expected, fixtureJSON)
	good, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsonPath, append([]byte("{ \"x\": 1 }\n"), good...), filePerm); err != nil {
		t.Fatal(err)
	}
	if err := roundTrip(p, expected, fixtureBin, goldens, nil); !errors.Is(err, errBinNotRoundTr) {
		t.Fatalf("changed json golden: %v", err)
	}
	if err := os.WriteFile(jsonPath, good, filePerm); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(expected, fixtureBin)
	data, err := os.ReadFile(binPath)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 1
	if err := os.WriteFile(binPath, data, filePerm); err != nil {
		t.Fatal(err)
	}
	if err := roundTrip(p, expected, fixtureBin, goldens, nil); err == nil {
		t.Fatal("a corrupted .cbin round-tripped")
	}
	if err := compareDump(p, expected, fixtureBin, nil, true); err == nil {
		t.Fatal("a corrupted .cbin got a .dump")
	}
}
