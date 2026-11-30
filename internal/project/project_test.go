package project_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
)

// GRAMMAR.md §7.1, NFR-03: this compiler reads 0.2 only; 0.1 is retired (DECISIONS 568); another minor or major is refused.
func TestVersions(t *testing.T) {
	if got := project.SupportedVersions(); !slices.Equal(got, []project.Version{{Major: 0, Minor: 2}}) {
		t.Errorf("SupportedVersions() = %v", got)
	}
	for _, v := range []project.Version{{Major: 0, Minor: 1}, {Major: 1, Minor: 2}, {Major: 0, Minor: 0}} {
		if v.Supported() {
			t.Errorf("%s is supported", v)
		}
	}
	if s := (project.Version{Major: 12, Minor: 30}).String(); s != "12.30" {
		t.Errorf("String() = %q", s)
	}
}

// GRAMMAR.md §7.1: lookups by root name; an empty Languages still has a source language.
func TestLookups(t *testing.T) {
	p := project.New("acme", project.Version{Minor: 2})
	p.Roots = []project.Root{{Name: "a", Path: "x"}, {Name: "b", Path: "y"}}
	p.GoModules = []project.GoModule{{Root: "b", Module: "example.com/b"}}
	p.Studio = project.Package{Path: "studio"}
	if r, ok := p.Root("b"); !ok || r.Path != "y" {
		t.Errorf("Root(b) = %v, %v", r, ok)
	}
	if _, ok := p.Root("c"); ok {
		t.Error("Root(c) found")
	}
	if _, ok := p.GoModule("a"); ok {
		t.Error("GoModule(a) found")
	}
	p.Languages = nil
	if p.SourceLanguage() != project.DefaultLanguage || p.Studio.Path != "studio" || p.Name != "acme" {
		t.Errorf("project %+v", p)
	}
}

// meta/decisions/log-2026-09-24.md "load.dir round 2": RootDirs is every declared root's
// resolved directory, sorted, --root overrides applied.
func TestLayoutRootDirs(t *testing.T) {
	p := project.New("acme", project.Version{Minor: 2})
	p.Roots = []project.Root{{Name: "b", Path: "y"}, {Name: "a", Path: "x"}}
	layout, ok := project.NewLayout(p, "/proj", map[string]string{"a": "/elsewhere/x"}, diag.NewBag(nil, ""))
	if !ok {
		t.Fatal("layout")
	}
	if got := layout.RootDirs(); !slices.Equal(got, []string{"/elsewhere/x", "/proj/y"}) {
		t.Errorf("RootDirs() = %v", got)
	}
}

// GRAMMAR.md §7, §9.1: Load keeps the declaration's doc comment text, "" for none.
func TestLoadDoc(t *testing.T) {
	for text, want := range map[string]string{
		"/// The law.\n/// Two lines.\nproject a {\n  canon: \"0.2\"\n}\n": "The law.\nTwo lines.",
		"project a {\n  canon: \"0.2\"\n}\n":                               "",
	} {
		set := &source.FileSet{}
		src, _ := set.Add(project.FileName, "/p/project.canon", []byte(text))
		p, err := project.Load(src, diag.NewBag(set, ""))
		if err != nil || p.Doc != want {
			t.Errorf("Load(%q) doc %q, %v, want %q", text, p.Doc, err, want)
		}
	}
}
