package ir_test

import (
	"maps"

	"github.com/fantasim/canonlang/internal/ir"
)

const (
	goPackageScope = "package" // the Go plan's package scope, "" among declaredNames' scopes
	cppToJSON      = "to_json"
	cppFromJSON    = "from_json"
)

// goCodedRoles are every table a coded id's plan may declare, closed or opened (CODEGEN.md §5.2, §5.3).
var goCodedRoles = []string{ir.GoTableNames, ir.GoTableByWire, ir.GoTableCodeOf, ir.GoTableCodeSlots, ir.GoTableCodes, ir.GoTableByCode, ir.GoTableKeys, ir.GoTableNumbers, ir.GoTableMembers}

// goCodedMethods are every method and field a coded id's plan may declare in its type's scope.
var goCodedMethods = []string{ir.GoCode, ir.GoString, ir.GoWire, ir.GoRetired, ir.GoKnown, "MarshalText", "UnmarshalText", "Position", "position"}

// goCodedPending are the names the Go plan holds for coded ids and @codes enums' direct tables ahead of gen/go (CODEGEN.md §5.2, §5.3; DECISIONS 619, 620), per plan scope: the Go comparisons drop one the generator does not write yet (withoutPending), as optReadPending does for C++, and this goes once gen/go writes them.
func goCodedPending(p *ir.Package, pl *ir.GoNamePlan) map[string][]string {
	out := map[string][]string{}
	for _, v := range p.Values {
		rec, ok := tableElem(v)
		if !ok || v.Type.Coded == nil {
			continue
		}
		id := pl.IDTypeName(rec)
		names := []string{pl.ParseName(id), pl.MembersName(id), pl.LiveMembersName(id), pl.FromCodeName(id), pl.CountName(id)}
		for _, key := range v.IDs {
			names = append(names, pl.IDMemberName(rec, key))
		}
		for _, role := range goCodedRoles {
			names = append(names, pl.TableName(role, id))
		}
		out[goPackageScope] = append(out[goPackageScope], names...)
		out[id] = append(out[id], goCodedMethods...)
	}
	for _, t := range p.Types {
		if e, ok := t.(*ir.Enum); ok && e.Codes != nil {
			out[goPackageScope] = append(out[goPackageScope], pl.TableName(ir.GoTableCodeSlots, pl.TypeName(e)))
		}
	}
	return out
}

// goWithoutPending is withoutPending over a Go plan's scopes, whose package scope declaredNames keys "".
func goWithoutPending(want, generated map[string]map[string]bool, pending map[string][]string) map[string]map[string]bool {
	gen := maps.Clone(generated)
	gen[goPackageScope] = generated[""]
	return withoutPending(want, gen, pending)
}

// cppCodedPending are the names the C++ plan of namespace ns holds for coded ids and @codes enums ahead of gen/cpp, per scope (goCodedPending's twin).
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
