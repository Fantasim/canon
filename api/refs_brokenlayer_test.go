package canon_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/diag"
)

const (
	// brokenTargetSrc is p: aa is broken (line 16), pk's map has no "zz", which the layer's line 9 amends.
	brokenTargetSrc = "package p\n\nrecord S {\n  name: String\n  w: Int = 0\n}\n\nrecord H {\n  m: {String: S}\n}\n\n" +
		"fn mk() -> {String: S} {\n  return { \"a\": { name: \"a\" } }\n}\n\nlet aa: S = { name: 1 }\n\nlet pk: H = { m: mk() }\n"
	brokenTargetLayer = "package p\nlayer dev\n\namend aa {\n  w: 1\n}\n\namend pk {\n  m[\"zz\"].w: 2\n}\n"
	// siblingSrc is p: k is broken (line 9); bb and pk are sound.
	siblingSrc = "package p\n\nrecord S {\n  name: String\n  w: Int = 0\n}\n\nfn k() -> Int {\n  return \"x\"\n}\n\n" +
		"let bb: S = { name: \"b\" }\n\nlet pk: S = { name: \"c\" }\n"
	pkW3 = "\n\namend pk {\n  w: 3\n}\n"
)

// placeOf is code at file:line, as causeOf and errorPlaces print a finding.
func placeOf(code diag.Code, file string, line int) string {
	return fmt.Sprintf("%s %s:%d", code, file, line)
}

// sortedErrors is the error findings of p's Check, as places, sorted.
func sortedErrors(t *testing.T, ctx context.Context, files map[string]string, layers []string) []string {
	t.Helper()
	p, _ := sharedOpen(t, files, layers)
	res, err := p.Check(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return slices.Sorted(slices.Values(errorPlaces(res.Findings)))
}

// TYPES.md §1, DECISIONS 514: a layer amending a broken let is not broken; its other lines apply and report.
func TestLayerAmendingBrokenLetApplies(t *testing.T) {
	ctx := context.Background()
	files := map[string]string{srcMain: formatted(t, srcMain, brokenTargetSrc), sharedLayer: brokenTargetLayer}
	e1905 := placeOf(diag.E1905.Def().Code, sharedLayer, 9)
	want := []string{e1905, placeOf(diag.E3002.Def().Code, srcMain, 16)}
	for _, layers := range [][]string{{"dev"}, nil} {
		if got := sortedErrors(t, ctx, files, layers); !slices.Equal(got, want) {
			t.Errorf("EVALUATION.md §9.3, layers %v: Check's errors are %q, want %q", layers, got, want)
		}
	}
	p, _ := sharedOpen(t, files, []string{"dev"})
	_, err := p.Value(ctx, "p:pk")
	if got := causeOf(t, "Value", "p:pk", err); !slices.Equal(got, []string{e1905}) {
		t.Errorf("API.md R6: pk's cause is %q, want its own line's %q", got, e1905)
	}
	off, _ := sharedOpen(t, files, nil)
	if _, err := off.Value(ctx, "p:pk"); err != nil {
		t.Errorf("EVALUATION.md §9.3: without the layer pk gives %v, want its value", err)
	}
}

// API.md R6, DECISIONS 514: a let a broken active layer amends takes the layer's errors, else what it names, as its cause.
func TestBrokenLayerSiblingCause(t *testing.T) {
	ctx := context.Background()
	rows := []struct {
		name, line string
		want       string
	}{
		{"a sibling line calling a broken fn", "w: k()", placeOf(diag.E3002.Def().Code, srcMain, 9)},
		{"a sibling line in error", "w: \"x\"", placeOf(diag.E3002.Def().Code, sharedLayer, 5)},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			files := map[string]string{srcMain: formatted(t, srcMain, siblingSrc), sharedLayer: "package p\nlayer dev\n\namend bb {\n  " + row.line + "\n}" + pkW3}
			p, _ := sharedOpen(t, files, []string{"dev"})
			_, err := p.Value(ctx, "p:pk")
			if got := causeOf(t, "Value", "p:pk", err); !slices.Equal(got, []string{row.want}) {
				t.Errorf("API.md R6: pk's cause is %q, want %q", got, row.want)
			}
			off, _ := sharedOpen(t, files, nil)
			if _, err := off.Value(ctx, "p:pk"); err != nil {
				t.Errorf("EVALUATION.md §9.3: without the layer pk gives %v, want its value", err)
			}
		})
	}
}

// layerShapes are the broken layer files of DECISIONS 556 (D-LAYERCAUSE) around two blocks: the first's (a body line of
// the block amending firstRoot) and pk's (pkLine), with the error's place in them.
func layerShapes(firstRoot, firstLine, pkLine string) []struct{ name, layer, want string } {
	first := "package p\nlayer dev\n\namend " + firstRoot + " {\n  " + firstLine + "\n}\n"
	pk := "amend pk {\n  " + pkLine + "\n}\n"
	return []struct{ name, layer, want string }{
		{"a syntax error after the blocks", "package p\nlayer dev\n\n" + pk + "\n}}} garbage\n", placeOf(diag.E1127.Def().Code, sharedLayer, 8)},
		{"a syntax error between the blocks", first + "\n%%%\n\n" + pk, placeOf(diag.E1116.Def().Code, sharedLayer, 8)},
		{"a declaration in the layer file", "package p\nlayer dev\n\n" + pk + "\nlet zz: Int = 1\n", placeOf(diag.E1127.Def().Code, sharedLayer, 8)},
	}
}

// API.md R6, DECISIONS 556 (D-LAYERCAUSE): a broken active layer file is read whole; its errors
// outside the amend blocks are the cause of every root it amends (both roots when the error lies between two blocks).
func TestBrokenLayerOutsideBlocksCause(t *testing.T) {
	ctx := context.Background()
	for _, row := range layerShapes("bb", "w: 1", "w: 3") {
		t.Run(row.name, func(t *testing.T) {
			files := map[string]string{srcMain: formatted(t, srcMain, siblingSrc), sharedLayer: row.layer}
			p, _ := sharedOpen(t, files, []string{"dev"})
			roots := []string{"p:pk"}
			if strings.Contains(row.layer, "amend bb") {
				roots = append(roots, "p:bb")
			}
			for _, root := range roots {
				_, err := p.Value(ctx, root)
				if got := causeOf(t, "Value", root, err); !slices.Equal(got, []string{row.want}) {
					t.Errorf("API.md R6, DECISIONS 556 (D-LAYERCAUSE): %s's cause is %q, want %q", root, got, row.want)
				}
			}
		})
	}
}

// API.md R7, R15, DECISIONS 556 (D-LAYERCAUSE): Refs and Graph fail with the errors outside the blocks of a
// broken layer that amends pk, as TestRefsFailureCarriesLayerFindings does for a line in a block.
func TestRefsGraphBrokenLayerOutsideBlocks(t *testing.T) {
	ctx := context.Background()
	for _, row := range layerShapes("uu", "x.w: 1", "pick: tt.x") {
		t.Run(row.name, func(t *testing.T) {
			files := map[string]string{srcMain: formatted(t, srcMain, layerPoisonSrc), sharedLayer: row.layer}
			p, _ := sharedOpen(t, files, []string{"dev"})
			_, err := p.Refs(ctx, "p:tt[x]")
			if got := causeOf(t, "Refs", "p:pk", err); !slices.Equal(got, []string{row.want}) {
				t.Errorf("API.md R7, DECISIONS 556 (D-LAYERCAUSE): Refs fails with %q, want %q", got, row.want)
			}
			err = p.Graph(ctx, func(canon.GraphItem) error { return nil })
			if got := causeOf(t, "Graph", "p:pk", err); !slices.Equal(got, []string{row.want}) {
				t.Errorf("API.md R15, DECISIONS 556 (D-LAYERCAUSE): Graph fails with %q, want %q", got, row.want)
			}
		})
	}
}

// API.md R6, DECISIONS 556 (D-LAYERCAUSE) pins: a broken layer file is read whole only when it is active and
// amends the root; otherwise pk, broken by itself, keeps exactly its own error.
func TestBrokenLayerScopePins(t *testing.T) {
	ctx := context.Background()
	own := strings.Replace(siblingSrc, "let pk: S = { name: \"c\" }", "let pk: S = { name: 1 }", 1)
	want := []string{placeOf(diag.E3002.Def().Code, srcMain, 14)}
	rows := []struct {
		name, layer string
		layers      []string
	}{
		{"an active broken layer amending only bb", "package p\nlayer dev\n\namend bb {\n  w: 1\n}\n\n%%%\n", []string{"dev"}},
		{"an inactive broken layer amending pk", "package p\nlayer dev\n\namend pk {\n  w: 3\n}\n\n}}} garbage\n", nil},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			files := map[string]string{srcMain: formatted(t, srcMain, own), sharedLayer: row.layer}
			p, _ := sharedOpen(t, files, row.layers)
			_, err := p.Value(ctx, "p:pk")
			if got := causeOf(t, "Value", "p:pk", err); !slices.Equal(got, want) {
				t.Errorf("API.md R6, DECISIONS 556 (D-LAYERCAUSE): pk's cause is %q, want its own %q", got, want)
			}
		})
	}
}
