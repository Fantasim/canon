package ir

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// cRefConstRow is a list constant of refs into table "things" of package "a", whose emit has mode.
type cRefConstRow struct {
	name    string
	mode    Mode
	coded   bool
	kind    types.Kind
	ints    bool
	refused bool
}

var cRefConstRows = []cRefConstRow{
	{name: "a ref into a baked table has its id", mode: ModeBaked, kind: types.List},
	{name: "a ref into a types-mode table has no id", mode: ModeTypes, kind: types.List, refused: true},
	{name: "a ref into a data-mode table has no id (CS-15)", mode: ModeData, kind: types.List, refused: true},
	{name: "a ref into a coded data-mode table has its id (CS-15)", mode: ModeData, coded: true, kind: types.List},
	{name: "a ref into a coded types-mode table has its id", mode: ModeTypes, coded: true, kind: types.List},
	{name: "a map value of a ref into a types-mode table has no id", mode: ModeTypes, kind: types.Map, refused: true},
	{name: "a list of Ints holds no ref", mode: ModeTypes, kind: types.List, ints: true},
}

// DECISIONS 759 (3), CODEGEN.md §8a.9: a list or map constant holding a ref whose C type is no id is CRefNoId at the constant (check never writes one from source today, E3015, so the predicate is pinned on the IR).
func TestCRefConstRefNoID(t *testing.T) {
	rec := &Record{Name: "Thing"}
	for _, row := range cRefConstRows {
		t.Run(row.name, func(t *testing.T) {
			tbl := TypeRef{Kind: types.Table, Elem: &TypeRef{Kind: types.Record, Named: rec}}
			if row.coded {
				tbl.Coded = &IDSet{}
			}
			p := &Package{Name: "a", Values: []*Value{{Name: "things", Type: tbl}}}
			elem := TypeRef{Kind: types.Ref, Ref: &RefTarget{Coll: types.CollLet, Pkg: "a", Value: "things", Elem: rec}}
			if row.ints {
				elem = TypeRef{Kind: types.Int}
			}
			c := &Const{Name: "PICKS", Type: TypeRef{Kind: row.kind, Elem: &elem}, V: &value.List{}}
			if row.kind == types.Map {
				c.Type = TypeRef{Kind: types.Map, Key: &TypeRef{Kind: types.String}, Elem: &elem}
			}
			es := &emitSite{e: &Emit{Target: TargetC, Mode: row.mode}}
			if got := cConstRefNoID(p, es, c); got != row.refused {
				t.Errorf("refused %v, want %v", got, row.refused)
			}
		})
	}
}

// cParamRow is a lookup with one ref parameter into table "things" (or a defines table), under an emit of mode.
type cParamRow struct {
	name    string
	mode    Mode
	defines bool
	bad     bool
}

var cParamRows = []cParamRow{
	{name: "a parameter into a baked table has its id", mode: ModeBaked},
	{name: "a parameter into a types-mode table has no id", mode: ModeTypes, bad: true},
	{name: "a parameter into a defines table is DefineKey's", mode: ModeBaked, defines: true},
}

// DECISIONS 759 (3), 761 (3): a lookup's ref parameter with no C id is refused, but a load.defines one; source reaches it only in types mode, which E8014 judges first, so cBadRefs is pinned on the IR.
func TestCBadRefsParam(t *testing.T) {
	rec := &Record{Name: "Thing"}
	for _, row := range cParamRows {
		t.Run(row.name, func(t *testing.T) {
			p := &Package{Name: "a", Values: []*Value{{Name: "things", Type: TypeRef{Kind: types.Table, Elem: &TypeRef{Kind: types.Record, Named: rec}}}}}
			ref := TypeRef{Kind: types.Ref, Ref: &RefTarget{Coll: types.CollLet, Pkg: "a", Value: "things", Elem: rec}}
			if row.defines {
				ref.Ref.Coll = types.CollDefines
			}
			fn := &ExportFn{Kind: FnLookup, Params: []*Param{{Name: "t", Type: ref}}}
			if got := len(cBadRefs(p, &Emit{Target: TargetC, Mode: row.mode}, fn)) > 0; got != row.bad {
				t.Errorf("refused %v, want %v", got, row.bad)
			}
		})
	}
}

// cRefModeRow is a ref held under an emit of mode into table "things" of its own package, or of package "b" whose c emit has mode owner, and its C type.
type cRefModeRow struct {
	name        string
	mode, owner Mode // owner ModeNone: the package's own table
	coded       bool
	want        cRefType
}

var cRefModeRows = []cRefModeRow{
	{name: "data: its own table's key", mode: ModeData, want: cRefString},
	{name: "data: its own coded table's id", mode: ModeData, coded: true, want: cRefID},
	{name: "data: a baked package's id", mode: ModeData, owner: ModeBaked, want: cRefID},
	{name: "data: a data package's key", mode: ModeData, owner: ModeData, want: cRefString},
	{name: "data: a data package's coded id", mode: ModeData, owner: ModeData, coded: true, want: cRefID},
	{name: "baked: a data package's key", mode: ModeBaked, owner: ModeData, want: cRefString},
	{name: "baked: its own table's id", mode: ModeBaked, want: cRefID},
}

// CODEGEN.md §8a.2, §8a.5 CS-15: a ref into the package's own table is its id in baked mode and its key in data mode, one into another package's table its id when that package's c emit is baked and its key otherwise, and one into a coded table its id in every mode.
func TestCRefOfModes(t *testing.T) {
	rec := &Record{Name: "Thing"}
	for _, row := range cRefModeRows {
		t.Run(row.name, func(t *testing.T) {
			tbl := TypeRef{Kind: types.Table, Elem: &TypeRef{Kind: types.Record, Named: rec}}
			ref := TypeRef{Kind: types.Ref, Ref: &RefTarget{Coll: types.CollLet, Pkg: "a", Value: "things", Elem: rec}}
			if row.coded {
				tbl.Coded, ref.Coded = &IDSet{}, &IDSet{}
			}
			p := &Package{Name: "a", Values: []*Value{{Name: "things", Type: tbl}}}
			if row.owner != ModeNone {
				ref.Ref.Pkg = "b"
				p.Imports = []*PackageRef{{Name: "b", Emits: []*Emit{{Target: TargetC, Mode: row.owner}}}}
			}
			if got := cRefOf(p, &Emit{Target: TargetC, Mode: row.mode}, ref); got != row.want {
				t.Errorf("C type %v, want %v", got, row.want)
			}
		})
	}
}
