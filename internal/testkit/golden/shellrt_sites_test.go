package golden

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/project"
)

// fixtureSite opens the fixture project of ADR-0029 §5.4 for analysis, its goldens under shellFixtureExpected.
func fixtureSite(t *testing.T) shellSite {
	t.Helper()
	dir, _ := openProject(t, shellFixtureProject)
	p, err := build.Open(project.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	layout, err := layoutOf(dir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := parseManifest(shellFixtureExpected)
	if err != nil {
		t.Fatal(err)
	}
	rt := roundTripper{p, layout, shellFixtureExpected, entries, shellFixtureSelectors}
	return shellSite{name: shellFixtureName, rt: rt, rebuild: func(t *testing.T) map[string][]byte {
		dir, cp := openProject(t, shellFixtureProject)
		res, err := cp.Build(context.Background(), canon.BuildOptions{Targets: shellTargets})
		if err != nil || res.Check.Summary.Errors > 0 {
			t.Fatalf("build: %v, %+v", err, res.Check.Findings)
		}
		return outputsOf(t, res, dir, map[string]string{genDir: filepath.Join(dir, genDir)})
	}}
}

// exampleSites are the examples under root whose MANIFEST lists a bash or env golden, each opened for analysis.
func exampleSites(t *testing.T, root string) []shellSite {
	t.Helper()
	manifests, err := discoverManifests(root)
	if err != nil {
		t.Fatal(err)
	}
	var sites []shellSite
	var p *build.Project
	var layout *project.Layout
	for _, m := range manifests {
		expected := filepath.Dir(m)
		entries, err := parseManifest(expected)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(entries, func(e manifestEntry) bool { return isShellGolden(e.golden) }) {
			continue
		}
		if p == nil {
			var proj string
			p, proj = openBin(t, root)
			if layout, err = layoutOf(proj); err != nil {
				t.Fatal(err)
			}
		}
		name := manifestName(root, expected)
		selectors := append([]string{name}, exampleExtra[name]...)
		sites = append(sites, shellSite{name: name, rt: roundTripper{p, layout, expected, entries, selectors}, rebuild: exampleRebuild(root, selectors)})
	}
	return sites
}

// exampleRebuild builds the shell and json targets of selectors in a fresh copy of examples/.
func exampleRebuild(root string, selectors []string) func(t *testing.T) map[string][]byte {
	return func(t *testing.T) map[string][]byte {
		proj, roots, cp := openExamples(t, root)
		res, err := cp.Build(context.Background(), canon.BuildOptions{Packages: selectors, Targets: shellTargets})
		if err != nil || res.Check.Summary.Errors > 0 {
			t.Fatalf("build: %v, %+v", err, res.Check.Findings)
		}
		return outputsOf(t, res, proj, roots)
	}
}
