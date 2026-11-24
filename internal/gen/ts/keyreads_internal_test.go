package tsgen

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// DECISIONS 595, 531 (D-KEYREAD), 540 (D-TSBIGFN): a key read through a @ts(bigint) field, which only a fn with @ts(bigint) holds (E9006 `bigintRead` elsewhere), is written: its helper returns the field's bigint, which the fn returns as it is.
func TestKeyReadBigint(t *testing.T) {
	intT := ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	strT := ir.TypeRef{Kind: types.String}
	rec := &ir.Record{Name: "R", Pkg: "a", Fields: []*ir.Field{{Name: "x", Type: intT, BigInt: true}}}
	tab := &ir.Value{Name: "rs", V: &value.Table{}, Type: ir.TypeRef{Kind: types.Table, Elem: &ir.TypeRef{Kind: types.Record, Named: rec}}}
	one := &value.Int{V: 1, T: types.IntType}
	read := &ir.KeyRead{T: intT, Value: tab, Form: ir.KeyIndex, Key: &ir.ParamRef{T: strT}, Path: rec.Fields}
	fn := &ir.ExportFn{
		Name: "f", File: "a.canon", Kind: ir.FnTranslated, Result: intT, BigInt: true,
		Params:  []*ir.Param{{Name: "k", Type: strT}},
		Body:    read,
		Vectors: []*ir.Vector{{Args: []value.Value{&value.Str{V: "a", T: types.StringType}}, Want: one, TSWant: one}},
	}
	p := &ir.Package{Name: "a", Dir: "a", Fns: []*ir.ExportFn{fn}, Types: []ir.Type{rec}, Values: []*ir.Value{tab}}
	files, err := Generate(p, &ir.Emit{Target: ir.TargetTS, Dir: "a/out", FileName: "a.ts", Mode: ir.ModeBaked})
	if err != nil || len(files) == 0 {
		t.Fatalf("Generate: %d files, %v", len(files), err)
	}
	module, helper := string(files[0].Content), ir.KeyHelperName(read)
	for _, want := range []string{"function " + helper + "($k: string): bigint {", "return " + helper + "(k);", "[\"a\", 1n, \"\"],"} {
		if !strings.Contains(module+string(files[len(files)-1].Content), want) {
			t.Errorf("no %q in\n%s", want, module)
		}
	}
}
