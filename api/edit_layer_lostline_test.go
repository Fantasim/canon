package canon_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/diag"
)

// lostLineLaw is a list whose element a layer amends at a field of type TYPE, a record applied to a field or none.
const lostLineLaw = "/// D.\npackage d\n\n/// Kd.\nenum Kd { x, y }\n\n/// Ra.\nrecord Ra(q: Kd) {\n  /// M.\n  m: Int = 0\n  /// K.\n  k: Kd = q\n}\n\n" +
	"/// Pl.\nrecord Pl {\n  /// M.\n  m: Int = 0\n}\n\n/// R.\nrecord R {\n  /// Q.\n  q: Kd = x\n  /// Ea.\n  ea: TYPE = {}\n}\n\n/// Rs.\nlet rs: [R] = [{}]\n"

// lostLine is the finding of an edit emptying rs under the layer, whose fields are of type typ.
func lostLine(t *testing.T, typ string) canon.Finding {
	t.Helper()
	opts := project(map[string]string{
		"project.canon":     editLaw["project.canon"],
		"d/d.canon":         strings.Replace(lostLineLaw, "TYPE", typ, 1),
		"d/dev.layer.canon": "package d\nlayer dev\n\namend rs {\n  [0].ea: { m: 3 }\n}\n",
	})
	opts.Layers = []string{"dev"}
	p, err := canon.Open("/law", opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	_, err = p.Edit(context.Background(), canon.Edit{Ops: []canon.Op{canon.Set("d:rs", canon.List())}})
	var rejected *canon.RejectedError
	if !errors.As(err, &rejected) {
		t.Fatalf("API.md E19, %s: %v, want it rejected", typ, err)
	}
	i := slices.IndexFunc(rejected.Findings, isCode(diag.E1905.Def().Code))
	if i < 0 {
		t.Fatalf("EVALUATION.md §9.3, %s: %+v, want the line's own finding", typ, rejected.Findings)
	}
	return rejected.Findings[i]
}

// EVALUATION.md 9.3 step 2, API.md E19, X1: a base edit that takes away the element an active layer amends is rejected with
// that line's E1905, at the same place whether the amended field is a plain record or one applied to a field of the element.
func TestEditLostLineOfAppliedRecord(t *testing.T) {
	t.Parallel()
	plain, applied := lostLine(t, "Pl"), lostLine(t, "Ra(q)")
	for typ, f := range map[string]canon.Finding{"Pl": plain, "Ra(q)": applied} { //canon:unordered each is judged alone
		if f.File != "d/dev.layer.canon" || f.Line != 5 || f.Col != 3 {
			t.Errorf("EVALUATION.md §9.3, %s: at %s:%d:%d, want d/dev.layer.canon:5:3", typ, f.File, f.Line, f.Col)
		}
	}
	if plain.Message != applied.Message || plain.Path != applied.Path {
		t.Errorf("EVALUATION.md §9.3: %q at %q, want as a plain record %q at %q", applied.Message, applied.Path, plain.Message, plain.Path)
	}
}
