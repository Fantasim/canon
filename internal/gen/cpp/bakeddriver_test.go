package cppgen_test

import (
	"bytes"
	"errors"
	"testing"

	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// bakedShop is a baked cpp emit of a package with the value v.
func bakedShop(v *ir.Value) (*ir.Package, *ir.Emit) {
	emit := &ir.Emit{Target: ir.TargetCpp, Dir: "shop/out", Mode: ir.ModeBaked, Namespace: "shop"}
	return &ir.Package{Name: "shop", Dir: "shop", Values: []*ir.Value{v}, Emits: []*ir.Emit{emit}}, emit
}

// bakedLimit is an Int value of that emit.
func bakedLimit() *ir.Value {
	return &ir.Value{Name: "limit", Type: ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}, V: &value.Int{V: 3}}
}

// ADR-0030 §7.1 CT-01 (J11): BakedDriverSource refuses what is no baked cpp emit, and IR naming no element for a table, with an error and no file.
func TestBakedDriverSourceRefusals(t *testing.T) {
	p, emit := bakedShop(bakedLimit())
	data := *emit
	data.Mode = ir.ModeData
	goEmit := *emit
	goEmit.Target = ir.TargetGo
	bad, badEmit := bakedShop(&ir.Value{Name: "rows", Type: ir.TypeRef{Kind: types.Table}, V: &value.Table{}})
	for _, c := range []struct {
		name string
		p    *ir.Package
		e    *ir.Emit
		want error
	}{
		{"nil package", nil, emit, cppgen.ErrTarget},
		{"nil emit", p, nil, cppgen.ErrTarget},
		{"go emit", p, &goEmit, cppgen.ErrTarget},
		{"data mode", p, &data, cppgen.ErrMalformed},
		{"table without element", bad, badEmit, cppgen.ErrMalformed},
	} {
		files, err := cppgen.BakedDriverSource(c.p, c.e)
		if !errors.Is(err, c.want) || files != nil {
			t.Errorf("%s: %d files, error %v, want %v", c.name, len(files), err, c.want)
		}
	}
}

// DOCTRINE §5: the same IR gives the same driver.
func TestBakedDriverSourceDeterminism(t *testing.T) {
	p, emit := bakedShop(bakedLimit())
	first, err := cppgen.BakedDriverSource(p, emit)
	if err != nil {
		t.Fatal(err)
	}
	second, err := cppgen.BakedDriverSource(p, emit)
	if err != nil || len(first) != 1 || len(second) != 1 || first[0].Path != second[0].Path || !bytes.Equal(first[0].Content, second[0].Content) {
		t.Errorf("the second driver differs: %v", err)
	}
}
