package ir_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

const (
	fnsPkg    = "f"
	fnsFile   = "f/f.canon"
	fnsSource = `package f

/// The first.
let a: Int = 1

/// The second.
let b: Int = 2

/// A stored package function.
export fn total() -> Int { return 3 }

`
	fnsBothEmits = `emit json { out: "out/", values: [a, b] }
emit bin { out: "bin/", values: [b, a] }
`
	fnsBinEmit = `emit bin { out: "bin/", values: [b, a] }
`
)

// fnsCase is the emits of fnsSource's package and the value that carries its `$fns`.
type fnsCase struct{ name, emits, want, other string }

// WIRE.md §8.6, BINARY.md §5.7 (DECISIONS 611): stage E reads `emit bin` as ir.TargetBin; the package's `$fns` carrier, Package.FnsValue, is the first value of its emit json, else of its emit bin; that value's Schema alone covers the package functions, whatever order emit bin lists the values in.
func TestFnsValue(t *testing.T) {
	for _, c := range []fnsCase{
		{"emit json first", fnsBothEmits, "a", "b"},
		{"emit bin alone", fnsBinEmit, "b", "a"},
	} {
		w := newWorld(t)
		w.add(t, fnsFile, []byte(fnsSource+c.emits))
		pkgs := w.build(t)
		i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == fnsPkg })
		if i < 0 {
			t.Fatalf("%s: no package %s", c.name, fnsPkg)
		}
		p := pkgs[i]
		if !slices.ContainsFunc(p.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetBin }) {
			t.Errorf("%s: stage E reads no emit of target bin", c.name)
		}
		if p.FnsValue != c.want {
			t.Errorf("%s: FnsValue %q, want %q", c.name, p.FnsValue, c.want)
		}
		if len(p.Fns) == 0 {
			t.Fatalf("%s: package %s has no stored fn", c.name, fnsPkg)
		}
		carrier, other := valueOf(pkgs, fnsPkg, c.want), valueOf(pkgs, fnsPkg, c.other)
		if carrier == nil || other == nil {
			t.Fatalf("%s: values %s and %s not built", c.name, c.want, c.other)
		}
		if schemaOf(t, p, carrier, p.Fns) == schemaOf(t, p, carrier, nil) {
			t.Fatalf("%s: the package fns do not change %s's identifier", c.name, c.want)
		}
		if want := schemaOf(t, p, carrier, p.Fns); carrier.Schema != want {
			t.Errorf("%s: %s.Schema %q, want %q (with the package fns)", c.name, c.want, carrier.Schema, want)
		}
		if want := schemaOf(t, p, other, nil); other.Schema != want {
			t.Errorf("%s: %s.Schema %q, want %q (without the package fns)", c.name, c.other, other.Schema, want)
		}
	}
}

// schemaOf is v's identifier computed with fns.
func schemaOf(t *testing.T, p *ir.Package, v *ir.Value, fns []*ir.ExportFn) string {
	t.Helper()
	id, err := ir.Schema(p.Name, v.Name, &v.Type, fns)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
