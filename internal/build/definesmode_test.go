package build_test

import (
	"context"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
)

const (
	definesProject = "project acme {\n  canon: \"0.1\"\n  roots {\n    out: \"out\"\n  }\n}\n"
	definesHeader  = "p/out/cpp/a.defines.gen.h"
	definesBody    = "/// A.\npackage a\n\n/// Kinds.\nenum Kind @cpp(defines: \"AK_\") {\n  /// One.\n  one\n}\n\n"
	definesBaked   = definesBody + "emit cpp { out: \"@out/cpp\", mode: baked }\n"
	definesOnly    = definesBody + "emit cpp { out: \"@out/cpp\", mode: defines }\n"
)

// definesCodes builds fsys under /p with check as asked and returns the codes it finds.
func definesCodes(t *testing.T, fsys mapFS, check bool) []diag.Code {
	t.Helper()
	return codes(buildTree(t, fsys, build.BuildOptions{Check: check}).List)
}

// CODEGEN.md §2.3, §2.4, DECISIONS 569: a defines switch leaves the old files stray, never deleted.
func TestDefinesModeSwitch(t *testing.T) {
	fsys := mapFS{"p/project.canon": file(definesProject), "p/a/a.canon": file(definesBaked)}
	if got := definesCodes(t, fsys, false); len(got) != 0 {
		t.Fatalf("baked build: %v", got)
	}
	before := string(fsys[definesHeader].Data)
	fsys["p/a/a.canon"] = file(definesOnly)
	want := []diag.Code{diag.W8030.Def().Code, diag.W8030.Def().Code, diag.W8030.Def().Code}
	res := buildTree(t, fsys, build.BuildOptions{})
	if got := codes(res.List); !slices.Equal(got, want) {
		t.Errorf("DECISIONS 569: switched build: %v, want three strays", got)
	}
	if got := statusOf(t, res, "@out/cpp/a.defines.gen.h"); got != build.StatusUnchanged {
		t.Errorf("DECISIONS 569: the defines header is %v, want unchanged", got)
	}
	stale := []string{"p/out/cpp/a.gen.h", "p/out/cpp/a.gen.cpp", "p/out/cpp/canon_runtime.h"}
	for _, name := range stale {
		if fsys[name] == nil {
			t.Errorf("DECISIONS 356: %s was deleted", name)
		}
	}
	if string(fsys[definesHeader].Data) != before {
		t.Errorf("DECISIONS 569: the defines header changed:\n%s", fsys[definesHeader].Data)
	}
	want = []diag.Code{diag.E8029.Def().Code, diag.E8029.Def().Code, diag.E8029.Def().Code}
	if got := definesCodes(t, fsys, true); !slices.Equal(got, want) {
		t.Errorf("DECISIONS 356: --check: %v, want three strays", got)
	}
	for _, name := range stale {
		delete(fsys, name)
	}
	if got := definesCodes(t, fsys, true); len(got) != 0 {
		t.Errorf("DECISIONS 569: --check after deleting them: %v", got)
	}
}

// CODEGEN.md §2.8, DECISIONS 569: an importer of a defines-only package gets the same finding in check and build.
func TestDefinesImporterFindings(t *testing.T) {
	const importer = "/// B.\npackage b\n\nimport a { Kind }\n\n/// Holder.\nrecord Holder {\n  /// Kind.\n  kind: Kind\n}\n\nemit cpp { out: \"@out/b\" }\n"
	fsys := mapFS{"p/project.canon": file(definesProject), "p/a/a.canon": file(definesOnly), "p/b/b.canon": file(importer)}
	p, err := build.Open(fsys, "/p", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	checked, err := p.Check(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	built := buildTree(t, fsys, build.BuildOptions{})
	bag := diag.NewBag(&source.FileSet{}, "b")
	diag.E8004.AtDefinesOnly(source.Span{}, "a.Kind", "a").Report(bag)
	text := bag.Findings()[0].Message
	if len(checked.List) != 1 || len(built.List) != 1 {
		t.Fatalf("DECISIONS 569: check %d findings, build %d, want one each", len(checked.List), len(built.List))
	}
	c, b := checked.List[0], built.List[0]
	if c.Code != b.Code || c.Message != b.Message {
		t.Errorf("DECISIONS 569: check %s %q, build %s %q", c.Code, c.Message, b.Code, b.Message)
	}
	if b.Code != diag.E8004.Def().Code || b.Message != text {
		t.Errorf("DECISIONS 569: finding %s %q, want definesOnly %q", b.Code, b.Message, text)
	}
}

// CODEGEN.md §2.8, DECISIONS 569: a defines copy under a moved root includes nothing, so no cross-root finding.
func TestDefinesEmitNoCrossRoots(t *testing.T) {
	const (
		project = "project acme {\n  canon: \"0.1\"\n  roots {\n    gen: \"../gen\"\n    web: \"../web\"\n  }\n}\n"
		local   = "project acme {\n  roots {\n    web: \"../far/web\"\n  }\n}\n"
		core    = "/// Core.\npackage core\n\n/// A colour.\nenum Tone { red, blue }\n\nemit cpp { out: \"@gen/core\" }\n"
		app     = "/// App.\npackage app\n\nimport core { Tone }\n\n/// A badge.\nrecord Badge {\n  /// Its colour.\n  tone: Tone\n}\n\n" +
			"/// Kinds.\nenum Kind @cpp(defines: \"AK_\") {\n  /// One.\n  one\n}\n\n"
	)
	for _, c := range []struct {
		mode string
		want []diag.Code
	}{
		{"baked", []diag.Code{diag.E8022.Def().Code}},
		{"defines", nil},
	} {
		fsys := mapFS{
			"p/project.canon": file(project), "p/project.local.canon": file(local),
			"gen/README": file(""), "far/web/README": file(""),
			"p/core/core.canon": file(core), "p/app/app.canon": file(app + "emit cpp { out: \"@web/app\", mode: " + c.mode + " }\n"),
		}
		if got := definesCodes(t, fsys, false); !slices.Equal(got, c.want) {
			t.Errorf("DECISIONS 569: mode %s: %v, want %v", c.mode, got, c.want)
		}
	}
}
