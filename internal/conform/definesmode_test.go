package conform_test

import (
	"context"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
)

// CONFORMANCE.md §7.1, DECISIONS 569 (D-CPPDEFINESONLY): a defines emit is no code target; a package whose only emit is one fills no vector and reports no E9008 or E9009. The IR of a real defines emit holds no translated fn, so the package is built with a cpp emit and its mode switched, which keeps the fns.
func TestFillSkipsDefinesEmit(t *testing.T) {
	src := strings.Replace(potion, `emit ts { out: "@features/pipeline/potion.ts" }`, "", 1)
	w := newWorld(t, "pipeline/potion.canon", src)
	if len(w.pkgs) != 1 || len(w.pkgs[0].Emits) != 1 {
		t.Fatalf("the package has another emit: %d packages", len(w.pkgs))
	}
	w.pkgs[0].Emits[0].Mode = ir.ModeDefines
	e := &wrapped{reference: &reference{w: w}}
	if err := conform.Fill(context.Background(), w.prog, w.pkgs, e, w.bags); err != nil {
		t.Fatal(err)
	}
	heal, _ := w.fn(t, "pipeline", "Potion", "healFor")
	out := w.findings(t)
	if len(e.modes) != 0 || heal.Vectors != nil || strings.Contains(out, "["+string(diag.E9008.Def().Code)+"]") || strings.Contains(out, "["+string(diag.E9009.Def().Code)+"]") {
		t.Errorf("%d evaluations, %d vectors, findings:\n%s", len(e.modes), len(heal.Vectors), out)
	}
}
