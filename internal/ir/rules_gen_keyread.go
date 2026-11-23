package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
)

// keyValues are the values fn's body reads by key, each once, in the order first read (DECISIONS 531 (D-KEYREAD)).
func keyValues(fn *ExportFn) []*Value {
	var out []*Value
	Inspect(fn.Body, func(n PExpr) bool {
		if k, isKey := n.(*KeyRead); isKey && !slices.Contains(out, k.Value) {
			out = append(out, k.Value)
		}
		return true
	})
	return out
}

// checkUnselectedTableReads is E8019 `UnselectedTableRead` once per translated fn of u that reads by key a value the baked emit's `values` leaves out: its generated code would have no value to read (CODEGEN.md §5.10; DECISIONS 531 (D-KEYREAD)).
func (s *stage) checkUnselectedTableReads(u *unit, es *emitSite) {
	for _, site := range s.ownFns(u) {
		if slices.ContainsFunc(keyValues(site.fn), func(v *Value) bool { return !emitSelects(es.e, v.Name) }) {
			u.reportGenConstruct(es, site.span(), diag.KindUnselectedTableRead)
		}
	}
}
