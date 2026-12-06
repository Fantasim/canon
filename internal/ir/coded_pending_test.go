package ir_test

import (
	"maps"

	"github.com/fantasim/canonlang/internal/ir"
)

const (
	cppToJSON   = "to_json"
	cppFromJSON = "from_json"
)

// cppCodedPending are the names the C++ plan of namespace ns holds for coded ids and @codes enums ahead of gen/cpp, per scope (CODEGEN.md §5.2, §5.3; DECISIONS 619, 620): the C++ comparison drops one the generator does not write yet (withoutPending), as optReadPending does, and this goes once gen/cpp writes them.
func cppCodedPending(p *ir.Package, pl *ir.CppNamePlan, ns string) map[string][]string {
	out := map[string][]string{}
	out[ns] = append(out[ns], ir.CppToPosition, ir.CppToWire, ir.CppIsRetired, ir.CppToName, ir.CppIsKnown, ir.CppToCode, cppToJSON, cppFromJSON)
	for _, v := range p.Values {
		rec, ok := tableElem(v)
		if !ok || v.Type.Coded == nil {
			continue
		}
		id := pl.IDName(rec)
		h := pl.EnumHelpers(id)
		out[ns] = append(out[ns], id, h.FromWire, h.FromCode, h.Members, h.LiveMembers)
		out[optReadDetail] = append(out[optReadDetail], h.Ordinal, h.OrdinalOfCode, h.CodeSlots, h.Codes, h.CodeOrdinals, h.Wires, h.ByWire, h.Retired, h.WireCodes, h.CodeAt)
		out[id] = append(out[id], id, ir.CppOpenWire)
		for _, key := range v.IDs {
			out[id] = append(out[id], pl.IDMember(key))
		}
	}
	for _, t := range p.Types {
		if e, ok := t.(*ir.Enum); ok && e.Codes != nil {
			h := pl.EnumHelpers(pl.TypeName(e))
			out[optReadDetail] = append(out[optReadDetail], h.OrdinalOfCode, h.CodeSlots)
		}
	}
	return out
}

// withoutPending is want less each pending name of a scope that generated lacks: a name the generator writes stays compared.
func withoutPending(want, generated map[string]map[string]bool, pending map[string][]string) map[string]map[string]bool {
	out := maps.Clone(want)
	for scope, names := range pending { //canon:unordered each scope alone
		if _, planned := out[scope]; !planned {
			continue
		}
		var drop []string
		for _, n := range names {
			if !generated[scope][n] {
				drop = append(drop, n)
			}
		}
		out[scope] = withoutNames(out[scope], drop)
	}
	return out
}
