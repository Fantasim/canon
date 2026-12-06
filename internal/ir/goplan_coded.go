package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/types"
)

// OpenID reports a coded table value v that emit e opens: a types-mode emit naming its let in `open` (CODEGEN.md §2.1, §5.3; DECISIONS 619).
func OpenID(e *Emit, v *Value) bool {
	return v.Type.Coded != nil && e.Mode == ModeTypes && slices.Contains(e.Open, v.Name)
}

// CountName is <Id>Count of a coded id, its entries retired ones included (CODEGEN.md §5.3).
func (pl *GoNamePlan) CountName(id string) string { return id + goCountSuffix }

// declareCodedID declares coded table value v's id, rec's <Rec>ID, in every mode (CODEGEN.md §5.3, DECISIONS 619): an opened one as an opened @codes enum, else the baked id's names with Code, <Id>FromCode, <Id>Count, <Id>Members, <Id>LiveMembers and the tables enumCodeOf_ and those of its CodeIndexOf strategy.
func (pl *GoNamePlan) declareCodedID(top *nameScope, v *Value, rec *Record) {
	name, origin := pl.IDTypeName(rec), pl.valueOrigin(v)
	pl.declareFrom(top, origin, v, derivation{rec, func() string { return pl.IDTypeName(rec) }})
	for _, id := range v.IDs {
		pl.declareFrom(top, origin+qnameSep+id, v, derivation{rec, func() string { return pl.IDMemberName(rec, id) }})
	}
	fns := []func(string) string{pl.ParseName, pl.MembersName, pl.LiveMembersName, pl.FromCodeName}
	if !OpenID(pl.e, v) {
		fns = append(fns, pl.CountName)
	}
	for _, fn := range fns {
		pl.declareFrom(top, origin, v, derivation{rec, func() string { return fn(pl.IDTypeName(rec)) }})
	}
	if OpenID(pl.e, v) {
		pl.declareTables(top, name, origin, v, openIDRoles(v.Type.Coded)...)
		pl.declareMethods(name, origin, v, goOpenCodesMethods)
		return
	}
	pl.declareTables(top, name, origin, v, codedIDRoles(v.Type.Coded)...)
	pl.declareMethods(name, origin, v, goCodedIDMethods)
	pl.declare(pl.scope(name), goPositionField, origin, v)
}

// codedIDRoles are a closed coded id's tables: the baked id's, its codes in entry order, and its CodeIndexOf strategy's (CODEGEN.md §5.2, §5.3; DECISIONS 620).
func codedIDRoles(set *IDSet) []string {
	return append([]string{GoTableNames, GoTableByWire, GoTableCodeOf}, codeIndexRoles(set.Index.Kind)...)
}

// codeIndexRoles are the tables a strategy reads: direct its slots, search the codes ascending beside their positions.
func codeIndexRoles(k CodeIndexKind) []string {
	switch k {
	case CodeDirect:
		return []string{GoTableCodeSlots}
	case CodeSearch:
		return []string{GoTableCodes, GoTableByCode}
	case CodeOffset: // code − first: no table
	}
	return nil
}

// openIDRoles are an opened coded id's tables, an opened @codes enum's whose names are its wires: the keys, the codes in key order and, when they are not dense, the sorted codes and their indexes, the members (CODEGEN.md §5.2, §5.3).
func openIDRoles(set *IDSet) []string {
	roles := []string{GoTableKeys, GoTableNumbers}
	if len(set.Codes) == 0 || set.Index.Kind != CodeOffset {
		roles = append(roles, GoTableCodes, GoTableByCode)
	}
	return append(roles, GoTableMembers)
}

// codeField reports f the code field of coded table value v, its @stable integer field (CODEGEN.md §5.3, §5.9; DECISIONS 619).
func codeField(v *Value, f *Field) bool {
	return v.Type.Coded != nil && f.Stable && f.Type.Kind == types.Int
}
