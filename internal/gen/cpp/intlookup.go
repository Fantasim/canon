package cppgen

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// intSpan is an integer parameter's domain lo..=hi and the limits of its sized type, which its entry checks test in that order (CONFORMANCE.md §2.3; DECISIONS 530 (D-INTLOOKUP)).
type intSpan struct {
	lo, hi           int64
	widthLo, widthHi int64
}

// intDomain is a package-level lookup's integer parameter of type t over values, its domain ascending from its lower bound, keyed by canonical decimal (CODEGEN.md §5.10; WIRE.md §5.11).
func (g *gen) intDomain(t ir.TypeRef, values []value.Value) domain {
	keys := make([]string, len(values))
	ints := make([]int64, len(values))
	for i, v := range values {
		n, ok := v.(*value.Int)
		if !ok {
			g.malformed(fmt.Sprintf(valueFormat, v), g.at)
			return domain{}
		}
		keys[i], ints[i] = strconv.FormatInt(n.V, decimalBase), n.V
	}
	wlo, whi, _ := types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}.Limits()
	if len(ints) == 0 { // stage E leaves the values out past the cap, in a table of no cell (DECISIONS 593): its bounds are the type's
		lo, hi := typeSpan(t, wlo, whi)
		return domain{num: &intSpan{lo: lo, hi: hi, widthLo: wlo, widthHi: whi}}
	}
	return domain{keys: keys, num: &intSpan{lo: ints[0], hi: ints[len(ints)-1], widthLo: wlo, widthHi: whi}}
}

// typeSpan is t's domain, its sized type's limits wlo..=whi narrowed by its range refinement (`..b` excludes b; TYPES.md §7.2, §7.4).
func typeSpan(t ir.TypeRef, wlo, whi int64) (lo, hi int64) {
	lo, hi = wlo, whi
	if r := t.Range; r != nil && r.HasLo {
		lo = max(lo, r.Lo.I)
	}
	if r := t.Range; r != nil && r.HasHi {
		h := r.Hi.I
		if !r.HiIncluded {
			h--
		}
		hi = min(hi, h)
	}
	return lo, hi
}

// intOrdinalLines check an integer argument in the function, as CONFORMANCE.md §2.3 checks a declared parameter (its sized type, E3201, then its range, E3204), each failure making it the lower bound once a handler returns, then compute its ordinal x − lo: a call on the error path keeps a lookup constexpr, and a constant evaluation outside the domain does not compile (CODEGEN.md §5.10; DECISIONS 530 (D-INTLOOKUP)).
func intOrdinalLines(s *intSpan, arg, ord string) []string {
	var out []string
	lower := intLit(s.lo)
	if c := outsideSpan(arg, s.widthLo, s.widthHi, math.MinInt64, math.MaxInt64); c != "" {
		out = append(out, fmt.Sprintf(faultFormat, c, widthFault, arg, lower))
	}
	if c := outsideSpan(arg, s.lo, s.hi, s.widthLo, s.widthHi); c != "" {
		out = append(out, fmt.Sprintf(faultFormat, c, rangeFault, arg, lower))
	}
	return append(out, fmt.Sprintf(ordinalFormat, ord, offset(arg, s.lo)))
}

// outsideSpan is the test that arg lies outside lo..=hi, each side written only where it narrows from..=to; "" when neither does.
func outsideSpan(arg string, lo, hi, from, to int64) string {
	var conds []string
	if lo > from {
		conds = append(conds, fmt.Sprintf(compareFormat, arg, opText[ir.OpLt], intLit(lo)))
	}
	if hi < to {
		conds = append(conds, fmt.Sprintf(compareFormat, arg, opText[ir.OpGt], intLit(hi)))
	}
	return strings.Join(conds, orSep)
}

// offset is x − lo in unsigned arithmetic, so no in-domain x overflows, a 593 zero-cell lookup's full-width integer included (x itself when lo is 0, CODEGEN.md §5.10).
func offset(arg string, lo int64) string {
	if lo == 0 {
		return arg
	}
	return fmt.Sprintf(unsignedOffsetFormat, arg, intLit(lo))
}
