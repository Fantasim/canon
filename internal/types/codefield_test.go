package types_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// stableField is a field named name of type t, marked `@stable` when stable.
func stableField(name string, t types.Type, stable bool) *types.Field {
	return &types.Field{Name: name, Type: t, Stable: stable}
}

// codedTable is a table, stable or not, of a record holding fields; elem wraps the record.
func codedTable(stable bool, elem func(*types.RecordType) types.Type, fields ...*types.Field) *types.TableType {
	rec := &types.RecordType{Pkg: "p", Name: "Item", Fields: fields}
	return &types.TableType{Elem: elem(rec), Stable: stable}
}

func plainRecord(r *types.RecordType) types.Type { return r }

func aliasedRecord(r *types.RecordType) types.Type {
	return &types.Alias{Pkg: "p", Name: "Entry", Def: r}
}

// LOCK.md §1, DECISIONS 619: a stable table's `@stable` integer field is its code.
func TestCodeField(t *testing.T) {
	positive := &types.Refined{Of: types.IntType, Range: &types.Bound{HasLo: true, Lo: types.Limit{I: 1}}}
	label := stableField("label", types.StringType, false)
	byte8 := stableField("code", types.UInt8Type, true)
	refined := stableField("rank", positive, true)
	aliased := stableField("tier", &types.Alias{Pkg: "p", Name: "Positive", Def: positive}, true)
	name := stableField("name", types.StringType, true)
	broken := stableField("broken", types.ErrorType, true)
	brokenRefined := stableField("lost", &types.Refined{Of: types.ErrorType}, true)
	optional := stableField("maybe", &types.OptionalType{Elem: types.UInt8Type}, true)
	unstable := stableField("count", types.UInt16Type, false)
	untyped := stableField("untyped", nil, true)
	cases := []struct {
		name  string
		table *types.TableType
		want  *types.Field
	}{
		{"one UInt8 @stable gives the field", codedTable(true, plainRecord, label, byte8), byte8},
		{"a refined Int(1..) gives the field", codedTable(true, plainRecord, label, refined), refined},
		{"an aliased Int(1..) gives the field", codedTable(true, plainRecord, aliased), aliased},
		{"the record through an alias", codedTable(true, aliasedRecord, byte8), byte8},
		{"@stable String does not count", codedTable(true, plainRecord, name, byte8), byte8},
		{"@stable String only gives nil", codedTable(true, plainRecord, label, name), nil},
		{"a non-stable table gives nil", codedTable(false, plainRecord, byte8), nil},
		{"an integer field without @stable gives nil", codedTable(true, plainRecord, unstable), nil},
		{"a field in error gives nil", codedTable(true, plainRecord, broken), nil},
		{"a refinement of a field in error gives nil", codedTable(true, plainRecord, brokenRefined), nil},
		{"a field in error is skipped", codedTable(true, plainRecord, broken, byte8), byte8},
		{"two integer @stable fields give the first", codedTable(true, plainRecord, byte8, refined), byte8},
		{"a field with no type is skipped", codedTable(true, plainRecord, untyped, byte8), byte8},
		{"an optional integer gives nil", codedTable(true, plainRecord, optional), nil},
		{"an element in error gives nil", &types.TableType{Elem: types.ErrorType, Stable: true}, nil},
		{"no table gives nil", nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := types.CodeField(c.table); got != c.want {
				t.Errorf("CodeField = %v, want %v", got, c.want)
			}
		})
	}
}
