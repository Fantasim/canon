package bingen_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	bingen "github.com/fantasim/canonlang/internal/gen/bin"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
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
	bad.Schema = ""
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

// WIRE.md §8.1, §8.6: Paths and Generate refuse the same selections.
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
	p.Values[1].Schema = schemaWith(p.Values[1], p.Fns)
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

// DECISIONS 128, WIRE.md §5.11: a stored package fn without its result is ErrFn.
func TestStoredFnWithoutResult(t *testing.T) {
	p := demo(intValue("carrier", 2))
	p.Fns, p.FnsValue = []*ir.ExportFn{{Name: "answer", Kind: ir.FnPrecomputed, Result: intType}}, "carrier"
	if _, err := bingen.Generate(p, binEmit()); !errors.Is(err, bingen.ErrFn) {
		t.Errorf("got %v, want ErrFn", err)
	}
}

// DECISIONS 128, WIRE.md §5.11: the `$` method index's failure is checked after each value (a stored method with no instance for its receiver; an instance listed twice) and after the loop.
func TestMethodIndexFailure(t *testing.T) {
	cases := []struct {
		name      string
		instances func(rec *value.Record) []*ir.Instance
		empty     bool
		want      error
	}{
		{"one instance per receiver", func(rec *value.Record) []*ir.Instance {
			return []*ir.Instance{{Recv: rec, Result: &value.Int{V: 1, T: types.IntType}}}
		}, false, nil},
		{"no instance for the receiver", func(*value.Record) []*ir.Instance { return nil }, false, bingen.ErrFn},
		{"an instance twice", func(rec *value.Record) []*ir.Instance {
			in := &ir.Instance{Recv: rec, Result: &value.Int{V: 1, T: types.IntType}}
			return []*ir.Instance{in, in}
		}, false, bingen.ErrFn},
		{"an instance twice, no value selected", func(rec *value.Record) []*ir.Instance {
			in := &ir.Instance{Recv: rec, Result: &value.Int{V: 1, T: types.IntType}}
			return []*ir.Instance{in, in}
		}, true, bingen.ErrFn},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := recordValue("origin")
			rec := v.Type.Named.(*ir.Record)
			rec.Methods = []*ir.ExportFn{{Name: "double", Kind: ir.FnPrecomputed, Result: intType, Instances: c.instances(v.V.(*value.Record))}}
			v.Schema = schemaWith(v, nil)
			p := demo(v)
			if c.empty {
				p.Types, p.Values = []ir.Type{rec}, nil
			}
			files, err := bingen.Generate(p, binEmit())
			if !errors.Is(err, c.want) {
				t.Errorf("got %d files, %v; want %v", len(files), err, c.want)
			}
		})
	}
}

// DECISIONS 128, 611: a Value.Schema other than the fingerprint of the file is ErrSchema; the carrier's covers the `$fns`.
func TestSchemaMustMatch(t *testing.T) {
	v := intValue("limit", 9)
	v.Schema = "demo.limit@00000000"
	if _, err := bingen.Generate(demo(v), binEmit()); !errors.Is(err, bingen.ErrSchema) {
		t.Errorf("got %v, want ErrSchema", err)
	}
	p := demo(intValue("carrier", 2))
	p.Fns, p.FnsValue = []*ir.ExportFn{storedFn()}, "carrier"
	if _, err := bingen.Generate(p, binEmit()); !errors.Is(err, bingen.ErrSchema) {
		t.Errorf("a carrier's schema without the fns: got %v, want ErrSchema", err)
	}
}
