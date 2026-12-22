package ir_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	entryFixtures   = "_fixtures"
	entryVocab      = "resource.vocab"
	entryEventTypes = "eventTypes"
	entryReaders    = 8
	entryRootMode   = 0o750
	entryRecursive  = "testdata/e2e/entryrecursive.txtar"
	entryOuterKey   = "testdata/e2e/entryouterkey.txtar"
	entryGenRoot    = "gen"
)

// entryCase is an example whose dependent discriminant paths cross refs into the vocab's eventTypes, and the refs its value holds on those paths.
type entryCase struct {
	pkg, value string
	crossed    func(t *testing.T, v value.Value) []*value.Ref
}

// BINARY.md §4.11, DECISIONS 606: stage E fills Package.Entry, so that an encoder follows a discriminant path through refs: heistia's Task reads Param(eventType) through the field eventType (a field source), adventurequest's hourlyTargets binds HourlyTarget(e) to its key, whose SpecificKey(e) reads Param(e) (a map key bound to a record parameter). Each package is analyzed alone, with the vocab, so neither borrows the other's targets.
func TestPackageEntry(t *testing.T) {
	if (&ir.Package{}).Entry != nil {
		t.Error("a hand-built Package has an Entry")
	}
	cases := []entryCase{
		{"resource.heistia", "heistia", heistiaEvents},
		{"resource.adventurequest", "adventureQuests", hourlyKeys},
	}
	for _, c := range cases {
		t.Run(c.pkg, func(t *testing.T) {
			pkgs := analyzeExample(t, c.pkg, entryVocab)
			p := irPackageNamed(t, pkgs, c.pkg)
			if p.Entry == nil {
				t.Fatal("stage E left Entry nil")
			}
			entries := tableEntries(t, pkgs)
			refs := c.crossed(t, valueOf(pkgs, c.pkg, c.value).V)
			if len(refs) == 0 {
				t.Fatal("no ref on a discriminant path")
			}
			checkEntries(t, p, refs, entries)
		})
	}
}

// DECISIONS 606: Entry covers a let that a recursive record's argument reaches only by extending its parameter's path, Node(e.successor): the walk enters the inner Node again with its longer argument, and stops once its arguments cross nothing new.
func TestEntryRecursiveArgument(t *testing.T) {
	pkgs := analyzeE2E(t, entryRecursive)
	successor := fieldNamed(t, fieldNamed(t, valueOf(pkgs, "a", "root").V, "s"), "successor").(*value.Ref)
	steps := valueOf(pkgs, "a", "steps").V.(*value.Table).Entries
	checkEntries(t, irPackageNamed(t, pkgs, "a"), []*value.Ref{successor}, steps)
}

// analyzeE2E runs phases 1 to 7 over the project of the txtar at path, written to a temporary directory with its gen root, and wants it clean.
func analyzeE2E(t *testing.T, path string) []*ir.Package {
	t.Helper()
	a := openE2E(t, path)
	if n := a.Result().Summary.Errors; n > 0 {
		t.Fatalf("%d errors: %v", n, a.Result().List)
	}
	return a.IR()
}

// openE2E is analyzeE2E's analysis, its findings kept.
func openE2E(t *testing.T, path string) *build.Analysis {
	t.Helper()
	dir := t.TempDir()
	writeProject(t, dir, path)
	if err := os.MkdirAll(filepath.Join(dir, entryGenRoot), entryRootMode); err != nil {
		t.Fatal(err)
	}
	p, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// checkEntries calls p.Entry for every ref from entryReaders goroutines at once (a read-only index, safe for concurrent calls) and wants each ref's entry of the table, the record whose key is the ref's.
func checkEntries(t *testing.T, p *ir.Package, refs []*value.Ref, entries []*value.Record) {
	t.Helper()
	got := make([][]*value.Record, entryReaders)
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() {
			for _, r := range refs {
				got[i] = append(got[i], p.Entry(r))
			}
		})
	}
	wg.Wait()
	for i, r := range refs {
		k := slices.IndexFunc(entries, func(e *value.Record) bool { return e.Ident.Key == r.Key })
		if k < 0 {
			t.Fatalf("ref %s: no entry in %s", r.Key.Text(), entryEventTypes)
		}
		for _, reader := range got {
			if reader[i] != entries[k] {
				t.Errorf("Entry(%s) = %v, want the entry whose key is %s", r.Key.Text(), reader[i], r.Key.Text())
			}
		}
	}
}

// heistiaEvents are the eventType refs of heistia's tasks: Param(eventType)'s path crosses each.
func heistiaEvents(t *testing.T, v value.Value) []*value.Ref {
	t.Helper()
	var out []*value.Ref
	for _, task := range fieldNamed(t, v, "tasks").(*value.List).Elems {
		out = append(out, fieldNamed(t, task, "eventType").(*value.Ref))
	}
	return out
}

// hourlyKeys are the keys of adventurequest's hourlyTargets: HourlyTarget(e)'s SpecificKey(e) reads Param(e) through each.
func hourlyKeys(t *testing.T, v value.Value) []*value.Ref {
	t.Helper()
	var out []*value.Ref
	for _, k := range fieldNamed(t, v, "hourlyTargets").(*value.Map).Keys {
		out = append(out, k.(*value.Ref))
	}
	return out
}

// fieldNamed is the field name of the record value v.
func fieldNamed(t *testing.T, v value.Value, name string) value.Value {
	t.Helper()
	r, ok := v.(*value.Record)
	if !ok {
		t.Fatalf("%T is no record", v)
	}
	rt, ok := r.T.Base().(*types.RecordType)
	if !ok {
		t.Fatalf("%s is no plain record", r.T)
	}
	i := slices.IndexFunc(rt.Fields, func(f *types.Field) bool { return f.Name == name })
	if i < 0 {
		t.Fatalf("no field %s.%s", rt.Name, name)
	}
	return r.Fields[i]
}

// tableEntries are the entries of the vocab's eventTypes, as the build settled them.
func tableEntries(t *testing.T, pkgs []*ir.Package) []*value.Record {
	t.Helper()
	v := valueOf(pkgs, entryVocab, entryEventTypes)
	if v == nil {
		t.Fatalf("no value %s.%s", entryVocab, entryEventTypes)
	}
	return v.V.(*value.Table).Entries
}

// irPackageNamed is the package name of pkgs.
func irPackageNamed(t *testing.T, pkgs []*ir.Package, name string) *ir.Package {
	t.Helper()
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == name })
	if i < 0 {
		t.Fatalf("no package %s", name)
	}
	return pkgs[i]
}

// analyzeExample runs phases 1 to 7 over the selected example packages through internal/build, its evaluator the host, a copy of examples/ (fixture.Project) opened with every root redirected (examples/_fixtures/README.md): a root with a fixture directory reads it, any other outside the project is an empty directory.
func analyzeExample(t *testing.T, selected ...string) []*ir.Package {
	t.Helper()
	dir := fixture.Project(t, examplesDir)
	roots, out := map[string]string{}, t.TempDir()
	for _, r := range newWorld(t).proj.Roots {
		switch _, err := os.Stat(filepath.Join(dir, entryFixtures, r.Name)); {
		case err == nil:
			roots[r.Name] = filepath.ToSlash(filepath.Join(entryFixtures, r.Name))
		case strings.HasPrefix(r.Path, ".."):
			roots[r.Name] = filepath.ToSlash(filepath.Join(out, r.Name))
			if err := os.MkdirAll(filepath.Join(out, r.Name), entryRootMode); err != nil {
				t.Fatal(err)
			}
		}
	}
	p, err := build.Open(project.OS(), dir, build.Options{Roots: roots})
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.Analyze(context.Background(), selected)
	if err != nil {
		t.Fatal(err)
	}
	if a.Result().Summary.Errors > 0 {
		t.Fatalf("%d errors", a.Result().Summary.Errors)
	}
	return a.IR()
}
