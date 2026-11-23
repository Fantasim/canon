package gogen

import (
	"fmt"
	"math"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// paramBounds are the integers parameter p of a package-level lookup takes: the limits of its sized type intersected with its range refinement, `a..b` ending at b − 1 (CODEGEN.md §5.10; DECISIONS 530 (D-INTLOOKUP)).
func paramBounds(p *ir.Param) (lo, hi int64) {
	lo, hi = math.MinInt64, math.MaxInt64
	if sized(p.Type) {
		lo, hi = sizedLimits(p.Type)
	}
	if b := p.Range; b != nil {
		if b.HasLo {
			lo = max(lo, b.Lo.I)
		}
		if b.HasHi {
			top := b.Hi.I
			if !b.HiIncluded {
				top--
			}
			hi = min(hi, top)
		}
	}
	return lo, hi
}

// sizedLimits are the limits of a sized integer type as int64: UInt64 stops at the largest int64, which an Int holds.
func sizedLimits(t ir.TypeRef) (lo, hi int64) {
	if t.Bits == int64Bits {
		return 0, math.MaxInt64
	}
	lo, hi, _ = types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}.Limits()
	return lo, hi
}

// intCount is how many integers lo..=hi holds, saturating at the largest int (CODEGEN.md §5.10).
func intCount(lo, hi int64) int {
	if hi < lo {
		return 0
	}
	if lo < 0 && hi > math.MaxInt64+lo {
		return math.MaxInt
	}
	return int(min(hi-lo, math.MaxInt-1)) + 1
}

// intIndex binds local, in prelude, to the index of integer parameter p named name in its table (CODEGEN.md §5.10; DECISIONS 530 (D-INTLOOKUP)): once, since a cell of an optional result is read twice.
func (g *gen) intIndex(prelude *strings.Builder, p *ir.Param, name, local string) string {
	fmt.Fprintf(prelude, defineFormat, local, g.intOffset(p, name))
	return local
}

// intOffset is the argument checked on entry as CONFORMANCE.md §2.3 checks a declared parameter, its sized type (E3201) then its range (E3204), less the lower bound.
func (g *gen) intOffset(p *ir.Param, name string) string {
	x := name
	if w := g.widthCheck(p.Type, x); w != "" {
		x = w
	}
	if r := g.rangeCheck(p.Type, p.Range, x); r != "" {
		x = r
	}
	lo, _ := paramBounds(p)
	switch {
	case lo == 0:
		return x
	case lo < 0 && lo != math.MinInt64:
		return x + plus + intText(-lo)
	}
	if lo < 0 { // only the least int64: x − lo wraps to the index for every x in the domain
		return x + minus + lparen + intText(lo) + rparen
	}
	return x + minus + intText(lo)
}
