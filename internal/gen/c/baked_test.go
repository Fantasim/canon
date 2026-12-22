package cgen_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/memo"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const bakedDir = "testdata/baked"

var bakedIR memo.Memo[[]*ir.Package]

// bakedPackages are the baked fixtures' packages, each with its emit c.
func bakedPackages(t *testing.T) []*ir.Package {
	t.Helper()
	return bakedIR.Get(t, "the baked fixtures' IR", func() []*ir.Package {
		return analyzed(t, bakedDir, map[string]string{"out": t.TempDir()}, true)
	})
}

// dumpSource is cgen.DumpSource's driver of p's emit e, including header, and what it must print: each list and map
// constant, value and fn result's name and DumpValue, a lookup's cells as a list and, for an integer lookup, its
// faults, in the driver's order.
func dumpSource(t *testing.T, p *ir.Package, e *ir.Emit, header string) (string, string) {
	t.Helper()
	m, _ := ir.DataMethods(p)
	var want strings.Builder
	add := func(name string, typ *ir.TypeRef, v value.Value) {
		dump := binwire.DumpValue(p, typ, v, m)
		if dump == "" {
			t.Fatalf("%s.%s: DumpValue gives no reference", p.Name, name)
		}
		want.WriteString("== " + p.Name + "." + name + "\n" + dump + "\n")
	}
	for _, c := range p.Consts {
		if c.Type.Kind == types.List || c.Type.Kind == types.Map {
			add(c.Name, &c.Type, c.V)
		}
	}
	for _, v := range p.Values {
		add(v.Name, &v.Type, v.V)
	}
	faults := map[string][]cgen.Fault{}
	for _, fn := range p.Fns {
		switch r := ir.FnResult(fn); {
		case fn.Kind == ir.FnLookup && fn.Table != nil:
			add(fn.Name, &ir.TypeRef{Kind: types.List, Elem: &fn.Result}, &value.List{Elems: fn.Table.Cells})
			for _, f := range faultsOf(t, p, fn, m) {
				faults[fn.Name] = append(faults[fn.Name], cgen.Fault{Name: f.name, Args: f.args})
				want.WriteString("== " + p.Name + "." + fn.Name + "!" + f.name + "\n" + f.want + "\n")
			}
		case fn.Kind == ir.FnPrecomputed && r != nil:
			add(r.Name, &r.Type, r.V)
		case fn.Kind == ir.FnPrecomputed:
			add(fn.Name, &fn.Result, fn.Value)
		}
	}
	src, err := cgen.DumpSource(p, e, header, faults)
	if err != nil {
		t.Fatal(err)
	}
	return src, want.String()
}

// CODEGEN.md §8a.11 CT-01, §8a.5 CS-11, CS-12, CS-13, CS-17, CS-23, §8a.7 CS-24, CS-25, DECISIONS 750 (3), (4): every baked fixture value and fn result, read through its field, nested-row, variant, dependent and optional-scalar getters, its recursive segments' Read and ReadRec, cursors and lookups, is DumpValue's.
func TestBakedValuesRead(t *testing.T) {
	for _, p := range bakedPackages(t) {
		for _, header := range []ir.CHeader{ir.CHeaderInline, ir.CHeaderStable} {
			t.Run(p.Name+headerNames[header], func(t *testing.T) {
				t.Parallel()
				e := *cEmit(p)
				e.CHeader = header
				files, err := cgen.Generate(p, &e)
				if err != nil {
					t.Fatal(err)
				}
				last := p.Name[strings.LastIndex(p.Name, ".")+1:]
				src, want := dumpSource(t, p, &e, last+".gen.h")
				dir := writeFiles(t, files, map[string]string{"dump.c": src})
				for _, row := range hostedC99(t) {
					if got := run(t, dir, row, "dump.c", last+".gen.c"); got != want {
						t.Errorf("%s read:\n%s\nwant:\n%s", row.Name, got, want)
					}
				}
			})
		}
	}
}

// layoutOf is p's C layout.
func layoutOf(t *testing.T, p *ir.Package) *clayout.Package {
	t.Helper()
	lay, err := clayout.Layout(p)
	if err != nil {
		t.Fatal(err)
	}
	return lay
}

var headerNames = map[ir.CHeader]string{ir.CHeaderInline: "/inline", ir.CHeaderStable: "/stable"}
