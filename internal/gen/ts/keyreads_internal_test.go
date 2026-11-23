package tsgen

import (
	"errors"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// DECISIONS 531 (D-KEYREAD): a key read this generator cannot write, a @ts(bigint) field on the path, is refused loudly (ErrUnsupported), never written.
func TestKeyReadRefused(t *testing.T) {
	intT := ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	strT := ir.TypeRef{Kind: types.String}
	rec := &ir.Record{Name: "R", Pkg: "a", Fields: []*ir.Field{{Name: "x", Type: intT, BigInt: true}}}
	tab := &ir.Value{Name: "rs", V: &value.Table{}, Type: ir.TypeRef{Kind: types.Table, Elem: &ir.TypeRef{Kind: types.Record, Named: rec}}}
	one := &value.Int{V: 1, T: types.IntType}
	read := &ir.KeyRead{T: intT, Value: tab, Form: ir.KeyIndex, Key: &ir.ParamRef{T: strT}, Path: rec.Fields}
	fn := &ir.ExportFn{
		Name: "f", File: "a.canon", Kind: ir.FnTranslated, Result: intT,
		Params:  []*ir.Param{{Name: "k", Type: strT}},
		Body:    read,
		Vectors: []*ir.Vector{{Args: []value.Value{&value.Str{V: "a", T: types.StringType}}, Want: one, TSWant: one}},
	}
	p := &ir.Package{Name: "a", Dir: "a", Fns: []*ir.ExportFn{fn}, Types: []ir.Type{rec}, Values: []*ir.Value{tab}}
	_, err := Generate(p, &ir.Emit{Target: ir.TargetTS, Dir: "a/out", FileName: "a.ts", Mode: ir.ModeBaked})
	if !errors.Is(err, errUnsupported) {
		t.Errorf("Generate: %v, want ErrUnsupported", err)
	}
}
