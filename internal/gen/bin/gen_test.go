package bingen_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	bingen "github.com/fantasim/canonlang/internal/gen/bin"
	"github.com/fantasim/canonlang/internal/ir"
)

func demo(values ...*ir.Value) *ir.Package {
	return &ir.Package{Name: pkgName, Values: values}
}

// WIRE.md §8.6: each file is binwire.Encode of its value, named `<value>.cbin`, in the selection's order.
func TestGenerateMatchesBinwire(t *testing.T) {
	cases := []struct {
		name string
		emit *ir.Emit
		want []string
	}{
		{"every public value, declaration order", binEmit(), []string{"origin.cbin", "rows.cbin", "limit.cbin"}},
		{"values listed", binEmit("limit", "origin"), []string{"limit.cbin", "origin.cbin"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := demo(recordValue("origin"), listValue("rows", 3), intValue("limit", 9))
			files, err := bingen.Generate(p, c.emit)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range files {
				got = append(got, f.Path)
				v := valueOf(p, f.Path[:len(f.Path)-len(".cbin")])
				want, err := binwire.Encode(&binwire.Input{Pkg: p, Value: v})
				if err != nil || !bytes.Equal(f.Content, want) {
					t.Errorf("%s: %d bytes, want %d (%v)", f.Path, len(f.Content), len(want), err)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("files %v, want %v", got, c.want)
			}
		})
	}
}

func valueOf(p *ir.Package, name string) *ir.Value {
	for _, v := range p.Values {
		if v.Name == name {
			return v
		}
	}
	return nil
}

// DECISIONS 355: Paths names Generate's files, in its order, without encoding: a value Encode refuses is still named.
func TestPathsDoesNotEncode(t *testing.T) {
	bad := recordValue("broken")
	bad.Schema = "not a schema"
	p := demo(recordValue("origin"), bad)
	e := binEmit()
	if _, err := binwire.Encode(&binwire.Input{Pkg: p, Value: bad}); err == nil {
		t.Fatal("the fixture's value encodes")
	}
	if _, err := bingen.Generate(p, e); !errors.Is(err, bingen.ErrInternal) {
		t.Errorf("Generate: %v, want ErrInternal", err)
	}
	got, err := bingen.Paths(p, e)
	if want := []string{"origin.cbin", "broken.cbin"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Paths: %v, %v; want %v", got, err, want)
	}
}

// Paths and Generate refuse the same selections.
func TestSelectionRefusals(t *testing.T) {
	cases := []struct {
		name string
		p    *ir.Package
		e    *ir.Emit
		want error
	}{
		{"nil package", nil, binEmit(), bingen.ErrEmit},
		{"nil emit", demo(), nil, bingen.ErrEmit},
		{"json emit", demo(), &ir.Emit{Target: ir.TargetJSON}, bingen.ErrEmit},
		{"unknown value", demo(intValue("a", 1)), binEmit("b"), bingen.ErrValues},
		{"value twice", demo(intValue("a", 1)), binEmit("a", "a"), bingen.ErrValues},
		{"duplicate declaration", demo(intValue("a", 1), intValue("a", 2)), binEmit(), bingen.ErrValues},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := bingen.Generate(c.p, c.e); !errors.Is(err, c.want) {
				t.Errorf("Generate: %v, want %v", err, c.want)
			}
			if _, err := bingen.Paths(c.p, c.e); !errors.Is(err, c.want) {
				t.Errorf("Paths: %v, want %v", err, c.want)
			}
		})
	}
}

// BINARY.md §5.7: flag bit 0 is set only in the file of Package.FnsValue.
func TestFnsOnCarrierOnly(t *testing.T) {
	p := demo(intValue("first", 1), intValue("carrier", 2), recordValue("last"))
	p.Fns, p.FnsValue = []*ir.ExportFn{storedFn()}, "carrier"
	files, err := bingen.Generate(p, binEmit())
	if err != nil {
		t.Fatal(err)
	}
	flagAt := len(binwire.Magic) + len([4]byte{}) + 1
	for _, f := range files {
		carries := f.Content[flagAt]&binwire.FlagFns != 0
		if want := f.Path == "carrier.cbin"; carries != want {
			t.Errorf("%s: flag bit 0 is %v, want %v", f.Path, carries, want)
		}
	}
}

// A stored fn without its result is ErrFn.
func TestStoredFnWithoutResult(t *testing.T) {
	p := demo(intValue("carrier", 2))
	p.Fns, p.FnsValue = []*ir.ExportFn{{Name: "answer", Kind: ir.FnPrecomputed, Result: intType}}, "carrier"
	if _, err := bingen.Generate(p, binEmit()); !errors.Is(err, bingen.ErrFn) {
		t.Errorf("got %v, want ErrFn", err)
	}
}

// BINARY.md §7: a file past the size limit is returned as the encoder's *LimitError, wrapped.
func TestLimitErrorIsWrapped(t *testing.T) {
	v := listValue("rows", 3)
	v.Schema = "demo.Point@00000000" + string(bytes.Repeat([]byte("x"), binwire.MaxSchemaBytes))
	_, err := bingen.Generate(demo(v), binEmit())
	var limit *binwire.LimitError
	if !errors.As(err, &limit) || limit.What != binwire.LimitSchema || errors.Is(err, bingen.ErrInternal) {
		t.Errorf("got %v, want a wrapped *binwire.LimitError", err)
	}
}
