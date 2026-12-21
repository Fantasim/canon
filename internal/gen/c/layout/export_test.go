package clayout

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// LayoutRowMajor is Layout in CL-02's refused walk order, each generation's occurrences in the order met, for
// the measurement that fixed field-major (measure_test.go).
func LayoutRowMajor(p *ir.Package) (*Package, error) {
	return layout(p, func([]*occurrence) {})
}

// PoolOffset is where s lies in p.
func PoolOffset(p *Pool, s string) uint64 { return p.offset(s) }

// ByValueCycle is a class of p on a cycle of the class graph's by-value edges (a variant to its cases, a
// required field held directly), which C++'s closes refuses, or "" for none.
func ByValueCycle(p *ir.Package) string {
	g := newGraph(p)
	state := map[any]int{}
	var visit func(c any) bool
	visit = func(c any) bool {
		state[c] = 1
		for _, d := range byValue(c) {
			if state[d] == 1 || state[d] == 0 && visit(d) {
				return true
			}
		}
		state[c] = 2
		return false
	}
	for _, c := range g.own {
		if state[c] == 0 && visit(c) {
			return g.names[c]
		}
	}
	return ""
}

func byValue(c any) []any {
	if v, ok := c.(*ir.Variant); ok {
		return casesWithFields(v)
	}
	var out []any
	for _, f := range classFields(c) {
		if !f.Optional && (f.Type.Kind == types.Record || f.Type.Kind == types.Variant) && f.Type.Named != nil {
			out = append(out, f.Type.Named)
		}
	}
	return out
}
