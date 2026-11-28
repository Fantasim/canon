package types

import "math"

// FnStored reports an export fn stored as a value or a lookup table, not translated, read from its signature (SPEC §9.4, DECISIONS 529).
func FnStored(sig *FuncType, method bool) bool {
	if sig == nil {
		return true
	}
	cells, ref := int64(1), false
	for _, p := range sig.Params {
		if r, isRef := p.Base().(*RefType); isRef {
			if !tableRef(r) {
				return false
			}
			ref = true
			continue
		}
		n, ok := DomainSize(p, method)
		if !ok {
			return false
		}
		cells = saturatedProduct(cells, n)
	}
	return ref || cells <= MaxLookupCells
}

// DomainSize is how many values a finite parameter takes, false for a ref, whose count is its table's (SPEC §9.4, DECISIONS 530).
func DomainSize(t Type, method bool) (int64, bool) {
	switch b := t.Base().(type) {
	case *EnumType:
		return int64(len(b.Members)), true
	case Basic:
		if b.K == Bool {
			return boolValues, true
		}
	}
	if method {
		return 0, false
	}
	lo, hi, ok := IntDomain(t)
	if !ok {
		return 0, false
	}
	return domainCount(lo, hi), true
}

// IntDomain is lo..=hi, the integers t's entry checks pass, when finite (CONFORMANCE.md §2.3, DECISIONS 530).
func IntDomain(t Type) (lo, hi int64, ok bool) {
	d := intBounds{lo: math.MinInt64, hi: maxInt}
	for {
		switch x := t.(type) {
		case *Refined:
			if x.Where != nil {
				return 0, 0, false
			}
			d.narrow(x.Range)
			t = x.Of
		case *Alias:
			t = x.Def
		case Basic:
			return d.sized(x)
		default:
			return 0, 0, false
		}
	}
}

// intBounds is an integer domain being narrowed: lo..=hi, each side set by a sized type or a range (TYPES.md §7.2, §7.4).
type intBounds struct {
	lo, hi       int64
	hasLo, hasHi bool
	empty        bool
}

// narrow intersects the domain with a range refinement; `..b` excludes b, and nothing lies below the least int64.
func (d *intBounds) narrow(b *Bound) {
	if b == nil {
		return
	}
	if b.HasLo {
		d.lo, d.hasLo = max(d.lo, b.Lo.I), true
	}
	if !b.HasHi {
		return
	}
	hi := b.Hi.I
	if !b.HiIncluded {
		d.empty = d.empty || hi == math.MinInt64
		hi--
	}
	d.hi, d.hasHi = min(d.hi, hi), true
}

// sized intersects the domain with the limits of b, a sized integer type; `Int` has none (TYPES.md §7.2).
func (d *intBounds) sized(b Basic) (lo, hi int64, ok bool) {
	if b.K != Int {
		return 0, 0, false
	}
	if b != IntType {
		l, h, _ := b.Limits()
		d.lo, d.hi, d.hasLo, d.hasHi = max(d.lo, l), min(d.hi, h), true, true
	}
	if !d.hasLo || !d.hasHi || d.empty || d.lo > d.hi {
		return 0, 0, false
	}
	return d.lo, d.hi, true
}

// tableRef reports a ref into a table: not a keyed list, not a `local let` table (SPEC §9.4, DECISIONS 36, 296), not a table a let path reaches, whose key is a string in every mode (CODEGEN.md §5.8).
func tableRef(r *RefType) bool {
	c := r.Target
	return c != nil && c.KeyedBy == nil && (!c.Local || c.Kind != CollLet) && len(c.FieldPath) == 0
}

// domainCount is hi − lo + 1 for lo ≤ hi, saturating at the largest int64 (DECISIONS 530).
func domainCount(lo, hi int64) int64 {
	if lo < 0 && hi > maxInt+lo {
		return maxInt
	}
	return min(hi-lo, maxInt-1) + 1
}

// saturatedProduct multiplies two counts, saturating at the largest int64 (DECISIONS 529).
func saturatedProduct(a, b int64) int64 {
	if b != 0 && a > maxInt/b {
		return maxInt
	}
	return a * b
}
