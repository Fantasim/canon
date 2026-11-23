package conform

import "github.com/fantasim/canonlang/internal/ir"

// refusedReach memoises the translated fns that reach a refused one, which get no vector (CONFORMANCE.md §6.5, DECISIONS 523 (D-CTLREC), 579, 594).
type refusedReach map[*ir.ExportFn]bool

// reaches reports fn refused, holding a read of an enum with no member (DECISIONS 594), or calling, through translated fns, one that is; a lookup is data.
func (r refusedReach) reaches(fn *ir.ExportFn) bool {
	if fn.Body == nil {
		return true
	}
	if done, known := r[fn]; known {
		return done
	}
	r[fn] = false // a cycle has no body: the translator refused it, so none is met here
	found := readsNothing(fn.Body)
	seen := map[ir.PExpr]bool{}
	ir.Inspect(fn.Body, func(n ir.PExpr) bool {
		if found || seen[n] {
			return false
		}
		seen[n] = true
		if c, isCall := n.(*ir.CallFn); isCall && c.Fn.Kind == ir.FnTranslated {
			found = r.reaches(c.Fn)
		}
		return !found
	})
	r[fn] = found
	return found
}
