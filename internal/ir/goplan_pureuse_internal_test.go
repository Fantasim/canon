package ir

import (
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

// CONFORMANCE.md §2.3, §3 (DECISIONS 534 (D-F32ARITH)): rt for a rounding Convert, Float32 of a Float and binary32 operations; none for a widening, Float32 of an Int, or a Float32 result or store, already rounded.
func TestFloat32ImportsRT(t *testing.T) {
	f64 := TypeRef{Kind: types.Float, Bits: types.FloatType.Bits}
	f32 := TypeRef{Kind: types.Float, Bits: types.Float32Type.Bits}
	i64 := TypeRef{Kind: types.Int, Bits: types.IntType.Bits, Signed: true}
	read32 := &ReadRef{T: f32}
	ranged := f32
	ranged.Range = &types.Bound{Hi: types.Limit{F: float64(float32(0.1))}, HasHi: true, HiIncluded: true}
	for _, c := range []struct {
		name string
		body PExpr
		res  TypeRef
		rt   bool
	}{
		{"read returned", read32, f32, false},
		{"round", &Convert{T: f32, X: &ReadRef{T: f64}}, f32, true},
		{"widen", &Convert{T: f64, X: read32}, f64, false},
		{"present round", &Coalesce{T: f32, X: &Convert{T: f32, X: &ReadRef{T: f64}}, Y: read32}, f32, true},
		{"present widen", &Coalesce{T: f64, X: &Convert{T: f64, X: read32}, Y: &ReadRef{T: f64}}, f64, false},
		{"optional round", presentAt(f32, f64, read32), f32, true},
		{"optional widen", presentAt(f64, f32, &ReadRef{T: f64}), f64, false},
		{"Float32 of an Int", &Call{T: f32, Fn: BuiltinFloat32, Args: []PExpr{&ReadRef{T: i64}}}, f32, false},
		{"Float32 of a Float", &Call{T: f32, Fn: BuiltinFloat32, Args: []PExpr{&ReadRef{T: f64}}}, f32, true},
		{"binary32 product", &Binary{T: f32, Op: OpMul, X: read32, Y: read32}, f32, true},
		{"binary32 comparison", &Binary{T: TypeRef{Kind: types.Bool}, Op: OpLt, X: read32, Y: read32}, TypeRef{Kind: types.Bool}, false},
		{"Float32 store", &Block{T: f32, Stmts: []Stmt{&VarStmt{Name: "s", T: f32, Value: read32, Check: &f32}, &ReturnStmt{X: &LocalRef{T: f32, Name: "s"}}}}, f32, false},
		{"refined Float32 store", &Block{T: f32, Stmts: []Stmt{&LetStmt{Name: "s", Value: read32, Check: &ranged}, &ReturnStmt{X: read32}}}, f32, true},
	} {
		u := &goImportUse{std: map[string]bool{}, pkgs: map[string]bool{}}
		u.translated(&ExportFn{Name: c.name, Kind: FnTranslated, Result: c.res, Body: c.body}, false)
		if u.std[GoRT] != c.rt {
			t.Errorf("%s: rt imported = %v, want %v", c.name, u.std[GoRT], c.rt)
		}
	}
}

// presentAt is `x ?? y`, x an optional parameter of width from changing to the width to (CONFORMANCE.md §2.3): If(IsNone(x), y, Convert(Unwrap(x))).
func presentAt(to, from TypeRef, y PExpr) PExpr {
	x := &ParamRef{T: TypeRef{Kind: types.Optional, Elem: &from}}
	return &If{T: to, Cond: &IsNone{T: TypeRef{Kind: types.Bool}, X: x}, Then: y, Else: &Convert{T: to, X: &Unwrap{T: from, X: x}}}
}

// CONFORMANCE.md §2.6, §3 (DECISIONS 525-527): rt for an index (rt.Index, E4002) and for a record literal's field whose store checks, none for a copy, a length, a wrap or an absence test; a built record of another package, and the enum of a none, import that package, and a node of this package's types imports none. DECISIONS 531 (D-KEYREAD): rt for `c[k]` (rt.KeyNotFound, E4002), none for a get or a key test, and the package of its result's enum.
func TestStructuredNodesImports(t *testing.T) {
	i64 := TypeRef{Kind: types.Int, Bits: types.IntType.Bits, Signed: true}
	i8 := TypeRef{Kind: types.Int, Bits: 8, Signed: true}
	list := TypeRef{Kind: types.List, Elem: &i64}
	own := &Record{Pkg: "a", Name: "Plain", Fields: []*Field{{Name: "n", Type: i64}, {Name: "s", Type: i8}}}
	foreign := &Record{Pkg: "b", Name: "Spot", Fields: []*Field{{Name: "x", Type: i64}}}
	tone := TypeRef{Kind: types.Optional, Elem: &TypeRef{Kind: types.Enum, Named: &Enum{Pkg: "c", Name: "Tone"}}}
	ownT, foreignT := TypeRef{Kind: types.Record, Named: own}, TypeRef{Kind: types.Record, Named: foreign}
	read := &ReadRef{T: i64}
	rates := &Value{Name: "rates"}
	for _, c := range []struct {
		name string
		body PExpr
		rt   bool
		pkg  string
	}{
		{"index", &Index{T: i64, X: &ReadRef{T: list}, I: read}, true, ""},
		{"length", &Len{T: i64, X: &ReadRef{T: list}}, false, ""},
		{"unchecked field", &RecordLit{T: ownT, Fields: []RecordField{{Index: 0, X: read}}}, false, ""},
		{"sized field", &RecordLit{T: ownT, Fields: []RecordField{{Index: 1, X: read}}}, true, ""},
		{"copy", &RecordLit{T: ownT, Copy: true, Fields: []RecordField{{Index: 1, X: read}}}, false, ""},
		{"foreign record", &RecordLit{T: foreignT, Fields: []RecordField{{Index: 0, X: read}}}, false, "b"},
		{"none of a foreign enum", &NoneLit{T: tone}, false, "c"},
		{"wrap and absence", &IsNone{T: TypeRef{Kind: types.Bool}, X: &Wrap{T: TypeRef{Kind: types.Optional, Elem: &i64}, X: read}}, false, ""},
		{"key index", &KeyRead{T: i64, Value: rates, Form: KeyIndex, Key: read}, true, ""},
		{"key get", &KeyRead{T: TypeRef{Kind: types.Optional, Elem: &i64}, Value: rates, Form: KeyGet, Key: read}, false, ""},
		{"key test", &KeyRead{T: TypeRef{Kind: types.Bool}, Value: rates, Form: KeyHas, Key: read}, false, ""},
		{"key index of a foreign enum", &KeyRead{T: *tone.Elem, Value: rates, Form: KeyIndex, Key: read}, true, "c"},
	} {
		u := &goImportUse{own: "a", std: map[string]bool{}, pkgs: map[string]bool{}}
		u.pexpr(c.body)
		if u.std[GoRT] != c.rt || c.pkg != "" && !u.pkgs[c.pkg] || c.pkg == "" && len(u.pkgs) > 0 {
			t.Errorf("%s: rt imported = %v, packages %v; want rt %v and package %q", c.name, u.std[GoRT], u.pkgs, c.rt, c.pkg)
		}
	}
}

// CONFORMANCE.md §3 (template), ADR-0027 §10.1: rt for a template part that is a Float of either width or a Duration or has a spec, strconv for an Int part written by strconv.FormatInt and a Bool part by strconv.FormatBool, neither for a String, an enum or a table ref part, written by its id's String() (DECISIONS 646 (D-TPLBOOLREF)).
func TestTemplatePartsImports(t *testing.T) {
	i64 := TypeRef{Kind: types.Int, Bits: types.IntType.Bits, Signed: true}
	f32 := TypeRef{Kind: types.Float, Bits: types.Float32Type.Bits}
	f64 := TypeRef{Kind: types.Float, Bits: types.FloatType.Bits}
	str := TypeRef{Kind: types.String}
	row := TypeRef{Kind: types.Ref, Key: &str, Ref: &RefTarget{Coll: types.CollLet, Pkg: "a", Value: "rows"}}
	for _, c := range []struct {
		name         string
		x            TypeRef
		spec         *FormatSpec
		rt, strconv_ bool
	}{
		{"string", str, nil, false, false},
		{"int", i64, nil, false, true},
		{"int hex", i64, &FormatSpec{Hex: true, Decimals: NoDecimals}, true, false},
		{"int decimals", i64, &FormatSpec{Decimals: 2}, true, false},
		{"int width", i64, &FormatSpec{Width: 5, Decimals: NoDecimals}, true, true},
		{"int plus hex", i64, &FormatSpec{Plus: true, Hex: true, Decimals: NoDecimals}, true, false},
		{"float", f64, nil, true, false},
		{"float32", f32, nil, true, false},
		{"float32 decimals", f32, &FormatSpec{Decimals: 1}, true, false},
		{"duration", TypeRef{Kind: types.Duration}, nil, true, false},
		{"bool", TypeRef{Kind: types.Bool}, nil, false, true},
		{"table ref", row, nil, false, false},
	} {
		u := &goImportUse{std: map[string]bool{}, pkgs: map[string]bool{}}
		u.pexpr(&Template{T: str, Parts: []TemplatePart{{X: &ReadRef{T: c.x}, Spec: c.spec}}})
		if u.std[GoRT] != c.rt || u.std[goStrconv] != c.strconv_ {
			t.Errorf("%s: rt %v, strconv %v; want %v, %v", c.name, u.std[GoRT], u.std[goStrconv], c.rt, c.strconv_)
		}
	}
}

// DECISIONS 524 (D-STRUCTPARAM), CODEGEN.md §5.10: a Duration read is converted by rt.DurationToMs in the public function of a method and of a split structured fn alike, so both import rt; an Int read imports none. It fails when a structured fn's Duration read is left unmarked (owed 48): its rt would meet a Canon import named rt with no E8005.
func TestDurationReadImportsRT(t *testing.T) {
	i64 := TypeRef{Kind: types.Int, Bits: types.IntType.Bits, Signed: true}
	spot := TypeRef{Kind: types.Record, Named: &Record{Pkg: "a", Name: "Spot"}}
	for _, c := range []struct {
		name   string
		read   types.Kind
		params []*Param
		method bool
		rt     bool
	}{
		{"method, Duration read", types.Duration, nil, true, true},
		{"structured fn, Duration read", types.Duration, []*Param{{Name: "s", Type: spot}}, false, true},
		{"structured fn, Int read", types.Int, []*Param{{Name: "s", Type: spot}}, false, false},
		{"method, Int read", types.Int, nil, true, false},
	} {
		read := &Read{Name: "s_wait", Type: TypeRef{Kind: c.read}, Param: len(c.params)}
		u := &goImportUse{std: map[string]bool{}, pkgs: map[string]bool{}}
		u.translated(&ExportFn{Name: c.name, Kind: FnTranslated, Params: c.params, Result: i64, Reads: []*Read{read}, Body: &ReadRef{T: i64}}, c.method)
		if u.std[GoRT] != c.rt {
			t.Errorf("%s: rt imported = %v, want %v", c.name, u.std[GoRT], c.rt)
		}
	}
}
