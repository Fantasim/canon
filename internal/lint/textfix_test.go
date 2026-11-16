package lint_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/ir"
)

const (
	textFixName  = "doc.json" // the file the @text fn of textFixProject writes
	oldName      = "dwLevel"
	newName      = "level"
	jsonMark     = `@json("dwLevel")`
	wantFindings = 2 // Item.dwLevel and Plain.dwCount
)

// textFixProject has Item reached only by a @text result, Plain by nothing.
func textFixProject() mapFS {
	return mapFS{
		"p/project.canon": file(projectSource),
		"p/a/a.canon": file(`package a

record Item {
  dwLevel: Int
}

record Plain {
  dwCount: Int
}

@text("doc.json")
export fn doc() -> Item {
  return Item { dwLevel: 1 }
}

emit text { out: "out" }
`),
	}
}

// textFile is the bytes of the text file a build of fsys writes, built without writing anything.
func textFile(t *testing.T, fsys mapFS) []byte {
	t.Helper()
	p, err := build.Open(fsys, projectDir, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Build(context.Background(), build.BuildOptions{Check: true, Targets: []ir.Target{ir.TargetText}})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range res.Outputs {
		if strings.HasSuffix(o.Path, textFixName) {
			return o.Content
		}
	}
	t.Fatalf("the build wrote no %s: %d outputs, summary %+v", textFixName, len(res.Outputs), res.Summary)
	return nil
}

// API.md L10 and DECISIONS 549: a field a @text result reaches carries the rename fix, applying it adds the
// old wire name with @json, and the text file is byte-identical; a field nothing reaches keeps the plain fix.
func TestTextReachedFieldFix(t *testing.T) {
	fsys := textFixProject()
	before := textFile(t, fsys)
	l := analyzed(t, fsys, nil)
	if got := len(l.res.Findings); got != wantFindings || len(l.res.Fixes) != got {
		t.Fatalf("findings %d, fixes %d: want a fix per finding (%d)", got, len(l.res.Fixes), wantFindings)
	}
	out := applyFirst(t, l)
	if !strings.Contains(out, "0 errors") {
		t.Errorf("after the fix: %s", out)
	}
	src := string(l.fsys["p/a/a.canon"].Data)
	if !strings.Contains(src, jsonMark) || !strings.Contains(src, newName+": Int") || strings.Contains(src, oldName+":") {
		t.Errorf("the rename did not add %s:\n%s", jsonMark, src)
	}
	if after := textFile(t, l.fsys); !bytes.Equal(before, after) {
		t.Errorf("the text file changed:\n%s\nbecame\n%s", before, after)
	}
}
