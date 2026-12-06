package tsgen_test

import (
	"errors"
	"slices"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/diag"
	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
)

// twoLookups has two String @stable fields whose lookups are both findByAB: String, so no integer field makes the table coded or meets E6003 `codes` (DECISIONS 619).
const twoLookups = "/// R.\nrecord R {\n  /// A.\n  a_b: String @stable\n  /// B.\n  aB: String @stable\n}\n\n/// Rs.\nlet rs: stable table R = {\n  x { a_b: \"p\", aB: \"q\" }\n}\n"

// CODEGEN.md §5.9, DECISIONS 369: FindBy + UpperCamel(f) names one lookup per @stable field; two fields making the same name are E8005 at stage E, and the generator handed that IR anyway refuses it with a sentinel, never writing a duplicate member.
func TestFindByNameCollisionIsRefused(t *testing.T) {
	w := buildWorld(t, []txtar.File{{Name: "a/a.canon", Data: []byte(collisionPrefix + twoLookups + collisionSuffix)}})
	all, _ := w.findings(t)
	if !slices.ContainsFunc(all, func(f diag.Finding) bool { return f.Code == diag.E8005.Def().Code }) {
		t.Errorf("stage E does not refuse the collision: %v", all)
	}
	generated := 0
	for _, p := range w.pkgs {
		for _, e := range p.Emits {
			if e.Target != ir.TargetTS {
				continue
			}
			generated++
			if _, err := tsgen.Generate(ir.CopyOf(w.proj, p, e), e); !errors.Is(err, tsgen.ErrMalformed) {
				t.Errorf("%s: %v, want ErrMalformed", p.Name, err)
			}
		}
	}
	if generated == 0 {
		t.Fatal("no ts emit was generated: the test looks at nothing")
	}
}
