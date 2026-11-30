package edit

import (
	"context"
	"errors"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/types"
)

// API.md E19, E22, V13 (DECISIONS 474 clarified, 508), a pin: on a root with no value, an inverse whose old
// value is neither held in error nor typed as a Source refuses an edit with the root's error; a Draft, which
// builds no Undo, carries nothing back and is not refused.
func TestCarryBackDraft(t *testing.T) {
	ctx := context.Background()
	fsys := rowsFS{
		"law/project.canon":  {Data: []byte("project acme {\n  canon: \"0.2\"\n}\n")},
		"law/d/d.canon":      {Data: []byte("package d\n\n/// An item.\nrecord Item {\n  /// N.\n  n: Int = 0\n}\n\n/// Items.\nlet items: table Item = load.dir(\"items/*.json\")\n")},
		"law/d/items/a.json": {Data: []byte("{\"n\": \"x\"}\n")},
	}
	p, err := build.Open(fsys, "/law", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	an, err := p.Analyze(ctx, []string{"d"})
	if err != nil {
		t.Fatal(err)
	}
	s := NewSnapshot(an)
	r, err := s.lookup(Path{Package: "d", Root: "items"})
	if err != nil {
		t.Fatal(err)
	}
	ty := fieldsOf(baseOf(r.obj.Type()).(*types.TableType).Elem)[0].Type
	old := oldValue{text: []byte(`"x"`), display: "d/other.json", cause: ErrNoValue}
	for _, draft := range []bool{false, true} {
		x := &opCtx{a: newApplier(ctx, Env{Project: p, Host: build.EditHost}, s), res: resolution{root: r}, w: newWork()}
		x.a.draft = draft
		_, err := x.carryBack(Operation{Kind: OpSet, Path: "d:items.a.n"}, old, ty, nil)
		if got := errors.Is(err, ErrNoValue); got == draft || len(x.w.undo) != 0 {
			t.Errorf("Draft %v: %v, %d inverses; want the root's ErrNoValue only as an edit, no inverse", draft, err, len(x.w.undo))
		}
	}
}
