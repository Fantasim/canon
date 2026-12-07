package binwire

import (
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// inBound reports n within the range b, nil holding everything (TYPES.md §7.4).
func inBound(b *types.Bound, n int64) bool {
	switch {
	case b == nil:
		return true
	case b.HasLo && n < b.Lo.I:
		return false
	case !b.HasHi:
		return true
	case b.HiIncluded:
		return n <= b.Hi.I
	}
	return n < b.Hi.I
}

// inBoundF reports f within the range b of a Float, nil holding everything; a Float32 is compared widened.
func inBoundF(b *types.Bound, f float64) bool {
	switch {
	case b == nil:
		return true
	case b.HasLo && f < b.Lo.F:
		return false
	case !b.HasHi:
		return true
	case b.HiIncluded:
		return f <= b.Hi.F
	}
	return f < b.Hi.F
}

// refine is `value` at at, with the current site and t's refinement, for a value outside it (CODEGEN.md §5.15).
func (d *decoder) refine(t *ir.TypeRef, at int, ok bool) error {
	if ok || t.Range == nil || !kept(vValue) {
		return nil
	}
	return refuseAt(vValue, int64(at), d.site.text(), ir.RangeText(t))
}

// refineLength is variant (`byteLength`, `elementCount`) at at for a length n outside t's refinement.
func (d *decoder) refineLength(t *ir.TypeRef, at int, n int64, variant string) error {
	if inBound(t.Range, n) || !kept(variant) {
		return nil
	}
	return refuseAt(variant, int64(at), d.site.text(), ir.RangeText(t))
}
