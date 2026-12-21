package clayout

import (
	"cmp"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
)

// LayoutFieldMajor is Layout with CL-02's other candidate walk order: within each generation, one field over
// all rows before the next field, for the measurement that fixes the order (measure_test.go).
func LayoutFieldMajor(p *ir.Package, f StringForm) (*Package, error) {
	return layout(p, f, func(gen []*occurrence) {
		slices.SortStableFunc(gen, func(a, b *occurrence) int { return cmp.Compare(a.ordinal, b.ordinal) })
	})
}

// PoolOffset is where s lies in p.
func PoolOffset(p *Pool, s string) uint64 { return p.offset(s) }
