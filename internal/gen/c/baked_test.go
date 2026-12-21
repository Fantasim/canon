package cgen_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/memo"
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

// dumped are a package's values its emit selects, then its fns' stored results, as the driver prints them.
func dumped(t *testing.T, p *ir.Package, e *ir.Emit) ([]dumpedValue, string) {
	t.Helper()
	pl := ir.PlanCNames(p, e)
	m, _ := ir.DataMethods(p)
	var out []dumpedValue
	var want strings.Builder
	add := func(v *ir.Value, container, acquire, root string) {
		dump := binwire.DumpValue(p, &v.Type, v.V, m)
		if dump == "" {
			t.Fatalf("%s.%s: DumpValue gives no reference", p.Name, v.Name)
		}
		out = append(out, dumpedValue{v, container, acquire, root})
		want.WriteString("== " + p.Name + "." + v.Name + "\n" + dump + "\n")
	}
	for _, v := range p.Values {
		add(v, pl.Container(v), pl.Acquire(v), pl.RootPosition(v))
	}
	for _, fn := range p.Fns {
		if r := ir.FnResult(fn); r != nil {
			add(r, pl.ResultContainer(fn), pl.ResultAcquire(fn), pl.ResultPosition(fn))
		}
	}
	return out, want.String()
}

// CODEGEN.md §8a.11 CT-01, §8a.5 CS-11, CS-12, CS-13, CS-17, CS-23, DECISIONS 750 (3), (4): every baked fixture value, read through its field, nested-row, variant, dependent and optional-scalar getters, its recursive segments' Read and ReadRec, cursors and lookups, is DumpValue's.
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
