package ir_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"golang.org/x/tools/txtar"
)

// unwrapsFixture holds the narrowed optional reads TestUnwrapsTyped walks, each path registered first by another use.
const unwrapsFixture = "testdata/translate/unwraps.txtar"

// unwrapsTyped is IMPLEMENTATION-PLAN §4.5's Unwrap{T, X} as every generator reads it: X is optional and T is its element type, never the zero TypeRef a second use of a read would leave (TYPES.md §6.6); it adds the types of p's Unwraps to got by fn, in body order.
func unwrapsTyped(t *testing.T, p *ir.Package, got map[string][]string) {
	t.Helper()
	for _, fn := range exportFns(p) {
		ir.Inspect(fn.Body, func(n ir.PExpr) bool {
			if u, ok := n.(*ir.Unwrap); ok {
				from := u.X.Type()
				if from.Kind != types.Optional || from.Elem == nil || typeText(&u.T) != typeText(from.Elem) {
					t.Errorf("%s: Unwrap of %s is typed %s", fn.Name, typeText(&from), typeText(&u.T))
				}
				got[fn.Name] = append(got[fn.Name], typeText(&u.T))
			}
			return true
		})
	}
}

// TestUnwrapsTyped is IMPLEMENTATION-PLAN §4.5 (Unwrap{T, X}: T is X's element type), DECISIONS 525 (D-OPTPARAM): a narrowed read of self or a structured parameter is typed by its read wherever the path was met first.
func TestUnwrapsTyped(t *testing.T) {
	ar, err := txtar.ParseFile(unwrapsFixture)
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld(t)
	for _, f := range ar.Files {
		if f.Name != bodiesFile {
			w.add(t, f.Name, f.Data)
		}
	}
	got := map[string][]string{}
	for _, p := range w.build(t) {
		unwrapsTyped(t, p, got)
	}
	for _, tt := range []struct {
		fn   string
		want []string
	}{
		{"bits", []string{"Int8"}},                       // a bit function's argument, the read met first by its presence test
		{"ints", []string{"Int", "Int"}},                 // a let, then a call argument
		{"floats", []string{"Float", "Float"}},           // a product, then a comparison's right side
		{"widened", []string{"Float32", "Float32"}},      // a let, then a widening Convert's operand
		{"text", []string{"String", "String", "String"}}, // a comparison, a template, a return
		{"toned", []string{"a.Tone", "a.Tone"}},          // a match scrutinee, a template part
		{"later", []string{"Duration", "Duration"}},      // narrowed by an early return: a let, then a sum
		{"sbits", []string{"Int8", "Int8"}},              // a structured parameter's path, twice
		{"stoned", []string{"String", "a.Tone"}},
		{"nested", []string{"Int", "Int"}},
		{"nested2", []string{"Int", "Int"}},
		{"cased", []string{"Int", "Int"}},
		{"snested", []string{"Int", "Int"}},
	} {
		t.Run(tt.fn, func(t *testing.T) {
			if !slices.Equal(got[tt.fn], tt.want) {
				t.Errorf("Unwrap types %v, want %v", got[tt.fn], tt.want)
			}
		})
	}
}
