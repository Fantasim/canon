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

// dumped are a package's list and map constants, its values its emit selects, then its fns: a stored result, a
// precomputed scalar, a lookup's cells in domain order and, for an integer lookup, its faults, as the driver prints them.
func dumped(t *testing.T, p *ir.Package, e *ir.Emit) ([]dumpedValue, string) {
	t.Helper()
	pl := ir.PlanCNames(p, e)
	m, _ := ir.DataMethods(p)
	var out []dumpedValue
	var want strings.Builder
	add := func(d dumpedValue) {
		dump := binwire.DumpValue(p, &d.v.Type, d.v.V, m)
		if dump == "" {
			t.Fatalf("%s.%s: DumpValue gives no reference", p.Name, d.v.Name)
		}
		out = append(out, d)
		want.WriteString("== " + p.Name + "." + d.v.Name + "\n" + dump + "\n")
	}
	for _, c := range p.Consts {
		if c.Type.Kind == types.List || c.Type.Kind == types.Map {
			add(dumpedValue{v: &ir.Value{Name: c.Name, Type: c.Type, V: c.V}, root: c.Name, bare: true})
		}
	}
	for _, v := range p.Values {
		add(dumpedValue{v: v, container: pl.Container(v), acquire: pl.Acquire(v), root: pl.RootPosition(v)})
	}
	for _, fn := range p.Fns {
		switch r := ir.FnResult(fn); {
		case fn.Kind == ir.FnLookup && fn.Table != nil:
			cells := &ir.Value{Name: fn.Name, Type: ir.TypeRef{Kind: types.List, Elem: &fn.Result}, V: &value.List{Elems: fn.Table.Cells}}
			add(dumpedValue{v: cells, container: pl.ResultContainer(fn), acquire: pl.ResultAcquire(fn), root: pl.ResultPosition(fn), fn: fn})
			for _, f := range faultsOf(t, p, fn, m) {
				out = append(out, dumpedValue{v: &ir.Value{Name: fn.Name + "!" + f.name}, fn: fn, fault: f})
				want.WriteString("== " + p.Name + "." + fn.Name + "!" + f.name + "\n" + f.want + "\n")
			}
		case fn.Kind == ir.FnPrecomputed && r != nil:
			add(dumpedValue{v: r, container: pl.ResultContainer(fn), acquire: pl.ResultAcquire(fn), root: pl.ResultPosition(fn)})
		case fn.Kind == ir.FnPrecomputed:
			add(dumpedValue{v: &ir.Value{Name: fn.Name, Type: fn.Result, V: fn.Value}, acquire: pl.FnName(fn)})
		}
	}
	return out, want.String()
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
				lay := layoutOf(t, p)
				values, want := dumped(t, p, &e)
				last := p.Name[strings.LastIndex(p.Name, ".")+1:]
				src := newDumper(p, &e, lay).source(last+".gen.h", values)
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
