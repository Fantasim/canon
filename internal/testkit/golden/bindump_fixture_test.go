package golden

import (
	"bytes"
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
	fixtureFns       = "\"$fns\""
	fixtureBinGolden = "out/specs.cbin"
	fixtureProject   = "project acme {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n  go_module {\n    out: \"example.com/out\"\n  }\n}\n"
	fixtureHead      = "/// A.\npackage a\n\n/// A spec.\nrecord Spec {\n  /// A weight.\n  w: Int\n}\n\n/// The specs.\nlet specs: table Spec = { x { w: 1 }, y { w: 2 } }\n\n" +
		"/// Flips.\nexport fn flip(b: Bool) -> Bool { return not b }\n\n"
)

// fixtureLayout is where a fixture writes its json file and where its bin directory is: `emit json { out: <json> ...}` and `emit bin { out: <bin> ...}`, both of `specs`.
type fixtureLayout struct{ json, bin, jsonFile, binFile string }

var (
	fixtureDefault = fixtureLayout{"@out/", "@out/", "out/specs.json", "out/specs.cbin"}
	fixtureRename  = fixtureLayout{"@out/data.json", "@out/", "out/data.json", "out/specs.cbin"}
	fixtureApart   = fixtureLayout{"@out/j/", "@out/b/", "out/j/specs.json", "out/b/specs.cbin"}
)

// binFixture is a built project with an emit json and an emit bin of `specs` placed as l says, its two outputs copied as the goldens of an expected/ directory with their MANIFEST; it returns the roundTripper over it and that directory. Each golden is named as its file is in the project, since the display of a file under a root is `@<root>/...`.
func binFixture(t *testing.T, l fixtureLayout) roundTripper {
	t.Helper()
	dir := t.TempDir()
	src := fixtureHead + "emit json { out: \"" + l.json + "\", values: [specs] }\nemit bin { out: \"" + l.bin + "\", values: [specs] }\n"
	for name, text := range map[string]string{"project.canon": fixtureProject, "a/a.canon": src} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), dirPerm); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), filePerm); err != nil {
			t.Fatal(err)
		}
	}
	built, err := canon.Open(filepath.ToSlash(dir), canon.Options{Cache: "off"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = built.Close() }()
	if res, err := built.Build(context.Background(), canon.BuildOptions{}); err != nil || res.Check.Summary.Errors != 0 {
		t.Fatalf("build: %v %v", err, res.Check.Findings)
	}
	p, err := build.Open(project.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := layoutOf(dir)
	if err != nil {
		t.Fatal(err)
	}
	expected := filepath.Join(dir, expectedDir)
	for display, golden := range map[string]string{l.jsonFile: l.jsonFile, l.binFile: l.binFile} {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(display)))
		if err != nil {
			t.Fatal(err)
		}
		if display == l.jsonFile && !bytes.Contains(data, []byte(fixtureFns)) {
			t.Fatalf("the json golden has no %s carrier", fixtureFns)
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(expected, filepath.FromSlash(golden))), dirPerm); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(expected, filepath.FromSlash(golden)), data, filePerm); err != nil {
			t.Fatal(err)
		}
	}
	manifest := "@" + l.jsonFile + " " + l.jsonFile + "\n@" + l.binFile + " " + l.binFile + "\n"
	if err := os.WriteFile(filepath.Join(expected, manifestFile), []byte(manifest), filePerm); err != nil {
		t.Fatal(err)
	}
	entries, err := parseManifest(expected)
	if err != nil {
		t.Fatal(err)
	}
	return roundTripper{p, layout, expected, entries, []string{"a"}}
}

// ADR-0028 §4 TESTKIT-DUMP: -update writes the .dump of a .cbin golden, a plain run compares it and fails on a missing, stale or listed .dump, and on an orphan.
func TestDumpWriteAndCompare(t *testing.T) {
	r := binFixture(t, fixtureDefault)
	p, expected := r.p, r.expected
	if err := compareDump(p, expected, fixtureBinGolden, nil, false); !errors.Is(err, errDumpMissing) {
		t.Fatalf("no .dump, no -update: %v", err)
	}
	if problems := dumpProblems(expected); len(problems) != 1 || !errors.Is(problems[0], errDumpMissing) {
		t.Fatalf("dumpProblems with no .dump: %v", problems)
	}
	if err := compareDump(p, expected, fixtureBinGolden, nil, true); err != nil {
		t.Fatal(err)
	}
	if err := compareDump(p, expected, fixtureBinGolden, nil, false); err != nil {
		t.Fatalf("fresh .dump: %v", err)
	}
	if problems := dumpProblems(expected); len(problems) != 0 {
		t.Fatalf("dumpProblems with a .dump: %v", problems)
	}
	dump := filepath.Join(expected, fixtureBinGolden+dumpExt)
	if err := os.WriteFile(dump, []byte("stale\n"), filePerm); err != nil {
		t.Fatal(err)
	}
	if err := compareDump(p, expected, fixtureBinGolden, nil, false); !errors.Is(err, errDumpStale) {
		t.Fatalf("stale .dump: %v", err)
	}
	if err := os.WriteFile(filepath.Join(expected, manifestFile), []byte("@out/specs.cbin.dump out/specs.cbin.dump\n"), filePerm); err != nil {
		t.Fatal(err)
	}
	problems := dumpProblems(expected)
	if len(problems) != 0 {
		t.Fatalf("a listed .dump with no .cbin golden listed is an ordinary golden: %v", problems)
	}
	if err := os.WriteFile(filepath.Join(expected, manifestFile), []byte("@out/specs.cbin out/specs.cbin\n@out/specs.cbin.dump out/specs.cbin.dump\n"), filePerm); err != nil {
		t.Fatal(err)
	}
	if problems := dumpProblems(expected); len(problems) != 1 || !errors.Is(problems[0], errDumpListed) {
		t.Fatalf("a listed .dump of a listed .cbin golden: %v", problems)
	}
	if err := os.WriteFile(filepath.Join(expected, manifestFile), []byte("@out/specs.cbin out/specs.cbin\n@out/x.dump specs.json.dump\n"), filePerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(expected, fixtureBinGolden+dumpExt), nil, filePerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(expected, "specs.json.dump"), nil, filePerm); err != nil {
		t.Fatal(err)
	}
	if problems := dumpProblems(expected); len(problems) != 0 {
		t.Fatalf("a listed build output ending in .dump is a golden, not an orphan: %v", problems)
	}
	if err := os.WriteFile(filepath.Join(expected, manifestFile), []byte("@out/specs.cbin out/specs.cbin\n"), filePerm); err != nil {
		t.Fatal(err)
	}
	if problems := dumpProblems(expected); len(problems) != 1 || !errors.Is(problems[0], errDumpOrphan) {
		t.Fatalf("specs.json.dump beside a .json golden, no .cbin: %v", problems)
	}
}

// ADR-0028 §4 TESTKIT-DUMP: the json golden of a .cbin golden's value is found by value, whatever its name or directory, and a changed or unlisted json golden fails.
func TestRoundTripFixture(t *testing.T) {
	for name, l := range map[string]fixtureLayout{"default": fixtureDefault, "file mode, other name": fixtureRename, "other directories": fixtureApart} {
		t.Run(name, func(t *testing.T) {
			r := binFixture(t, l)
			if err := r.check(l.binFile); err != nil {
				t.Fatalf("round trip: %v", err)
			}
			unlisted := r
			unlisted.entries = r.entries[len(r.entries)-1:]
			if err := unlisted.check(l.binFile); !errors.Is(err, errBinNoMate) {
				t.Fatalf("no json golden listed: %v", err)
			}
			wrong := r
			wrong.selectors = []string{"b"}
			if err := wrong.check(l.binFile); err == nil {
				t.Fatal("a package no selector names round-tripped")
			}
			changeAndCheck(t, r, l)
		})
	}
}

// changeAndCheck changes the json golden, then corrupts the .cbin golden, each of which must fail with its own error.
func changeAndCheck(t *testing.T, r roundTripper, l fixtureLayout) {
	t.Helper()
	jsonPath := filepath.Join(r.expected, filepath.FromSlash(l.jsonFile))
	good, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsonPath, append([]byte("{ \"x\": 1 }\n"), good...), filePerm); err != nil {
		t.Fatal(err)
	}
	if err := r.check(l.binFile); !errors.Is(err, errBinNotRoundTr) {
		t.Fatalf("changed json golden: %v", err)
	}
	if err := os.WriteFile(jsonPath, good, filePerm); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(r.expected, l.binFile)
	data, err := os.ReadFile(binPath)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 1
	if err := os.WriteFile(binPath, data, filePerm); err != nil {
		t.Fatal(err)
	}
	if err := r.check(l.binFile); !errors.Is(err, errBinUndecoded) {
		t.Fatalf("corrupted .cbin: %v", err)
	}
	if err := compareDump(r.p, r.expected, l.binFile, r.selectors, true); !errors.Is(err, errBinUndecoded) {
		t.Fatalf("a corrupted .cbin got a .dump: %v", err)
	}
}
