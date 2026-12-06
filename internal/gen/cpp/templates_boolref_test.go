package cppgen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	boolRefTail      = ">"
	boolRefSchema    = "demo.board.Kind@00000001"
	boolRefCodeScale = 100
	boolRefWant      = "failures: 0\n"
	boolRefUserPkg   = "demo.tref"
	boolRefMainFmt   = "#include \"%s\"\n#include <cstdio>\nint main() {\n    std::printf(\"failures: %%d\\n\", %s());\n    return 0;\n}\n"
	boolRefBoardMain = "demo::board::conformance::RunBoardConformance"
	boolRefUserMain  = "demo::tref::conformance::RunTrefConformance"
)

// boolRefKeys are the keys of the coded table; the code of each entry is never written (CONFORMANCE.md §2.2).
var boolRefKeys = []string{"alpha", "beta"}

// boolRefTable is the coded table table `kinds` of boardPkg, its record holding a `code` Int field (a @stable coded table is GEN-CPP-CODED's, not covered here).
func boolRefTable() (*ir.Record, *ir.Value) {
	rec := &ir.Record{Pkg: boardPkg, Name: "Kind", Fields: []*ir.Field{field("code", "code", "", tInt)}}
	recT := recordType("Kind", "code")
	elem := ir.TypeRef{Kind: types.Record, Named: rec}
	var rows []*value.Record
	for i, k := range boolRefKeys {
		rows = append(rows, row(recT, "kinds", k, false, num(int64(i+1)*boolRefCodeScale)))
	}
	return rec, &ir.Value{Name: "kinds", IDs: boolRefKeys, Schema: boolRefSchema, Type: ir.TypeRef{Kind: types.Table, Elem: &elem}, V: &value.Table{Entries: rows}}
}

// boolRefFns are a template over a Bool parameter and one over a ref into kinds, chosen by an Int parameter, with the evaluator's text as vectors.
func boolRefFns(refT ir.TypeRef) []*ir.ExportFn {
	part := func(x ir.PExpr) ir.PExpr {
		return &ir.Template{T: tString, Parts: []ir.TemplatePart{{Text: "<", X: x}, {Text: boolRefTail}}}
	}
	pick := &ir.If{
		T: refT, Cond: bin(ir.OpEq, tBool, param(0, tInt), lit(tInt, num(0))),
		Then: lit(refT, key(boolRefKeys[0])), Else: lit(refT, key(boolRefKeys[1])),
	}
	flag := fnSpec{name: "flagText", params: params(tBool, "x"), result: tString, body: part(param(0, tBool)), vectors: vals2(
		vals(boolean(true), str("<true>")), vals(boolean(false), str("<false>")))}
	kind := fnSpec{name: "kindText", params: params(tInt, "x"), result: tString, body: part(pick), vectors: vals2(
		vals(num(0), str("<"+boolRefKeys[0]+boolRefTail)), vals(num(1), str("<"+boolRefKeys[1]+boolRefTail)))}
	// a Bool operand that is itself a ?: or a ?? must stay one operand of the text's own ?: (CONFORMANCE.md §2.2).
	cond := &ir.If{T: tBool, Cond: bin(ir.OpEq, tBool, param(0, tInt), lit(tInt, num(0))), Then: lit(tBool, boolean(true)), Else: lit(tBool, boolean(false))}
	branch := fnSpec{name: "branchText", params: params(tInt, "x"), result: tString, body: part(cond), vectors: vals2(
		vals(num(0), str("<true>")), vals(num(1), str("<false>")))}
	optBool := ir.TypeRef{Kind: types.Optional, Elem: &tBool}
	coalesce := fnSpec{name: "coalesceText", result: tString, body: part(&ir.Coalesce{T: tBool, X: &ir.ReadRef{T: optBool, Index: 0}, Y: lit(tBool, boolean(false))}),
		vectors: vals2(vals(str("<true>")), vals(str("<false>")))}.build()
	coalesce.Reads = []*ir.Read{{Name: "o", Path: []string{"o"}, Type: tBool, Optional: true}}
	coalesce.Vectors[0].Recv = []value.Value{boolean(true)}
	coalesce.Vectors[1].Recv = []value.Value{&value.None{}}
	return []*ir.ExportFn{flag.build(), kind.build(), branch.build(), coalesce}
}

func vals2(vs ...[]value.Value) [][]value.Value { return vs }

// boolRefOwn is boardPkg with its coded table and the two fns, in a mode.
func boolRefOwn(mode ir.Mode, emitDir string) *ir.Package {
	rec, tbl := boolRefTable()
	return &ir.Package{
		Name: boardPkg, Dir: "demo/board", Types: []ir.Type{rec}, Values: []*ir.Value{tbl},
		Fns:   boolRefFns(boardRef("kinds", rec)),
		Emits: []*ir.Emit{{Target: ir.TargetCpp, Out: "out/", Dir: emitDir, Mode: mode, Namespace: "demo::board"}},
	}
}

// boolRefOwner is boardPkg baked with its coded table and no fn; boolRefUser imports it and writes a ref into it, whose id enum is declared in the owner's header.
func boolRefOwner() *ir.Package {
	rec, tbl := boolRefTable()
	return &ir.Package{
		Name: boardPkg, Dir: "demo/board", Types: []ir.Type{rec}, Values: []*ir.Value{tbl},
		Emits: []*ir.Emit{{Target: ir.TargetCpp, Out: "out/", Dir: "demo/board/out", Mode: ir.ModeBaked, Namespace: "demo::board"}},
	}
}

func boolRefUser(owner *ir.Package) *ir.Package {
	rec, _ := boolRefTable()
	return &ir.Package{
		Name: boolRefUserPkg, Dir: "demo/tref", Fns: boolRefFns(boardRef("kinds", rec)),
		Imports: []*ir.PackageRef{{Name: owner.Name, Dir: owner.Dir, Emits: owner.Emits}},
		Emits:   []*ir.Emit{{Target: ir.TargetCpp, Out: "out/", Dir: "demo/tref/out", Mode: ir.ModeData, Namespace: "demo::tref"}},
	}
}

// CONFORMANCE.md §2.2, §3, STDLIB.md §9.1 (DECISIONS 646 (D-TPLBOOLREF)): a Bool in a translated template writes `true` or `false` and a ref into a coded table writes its key, never its code, equal to the evaluator's text, under every compiler and run set: the id an enum class in a baked emit (ToWire), a std::string in a data and a types emit (itself), and an enum class declared in another package's header (ToWire found by its namespace).
func TestTemplateBoolAndRefEqualTheEvaluator(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		pkgs     []*ir.Package
		sources  []string
		header   string
		runEntry string
	}{
		{"baked", []*ir.Package{boolRefOwn(ir.ModeBaked, "demo/board/out")}, []string{"demo/board/out/board.gen.cpp", "demo/board/out/board_conformance.gen.cpp"}, "demo/board/out/board.gen.h", boolRefBoardMain},
		{"data", []*ir.Package{boolRefOwn(ir.ModeData, "demo/board/out")}, []string{"demo/board/out/board.gen.cpp", "demo/board/out/board_conformance.gen.cpp"}, "demo/board/out/board.gen.h", boolRefBoardMain},
		{"types", []*ir.Package{boolRefOwn(ir.ModeTypes, "demo/board/out")}, []string{"demo/board/out/board.gen.cpp", "demo/board/out/board_conformance.gen.cpp"}, "demo/board/out/board.gen.h", boolRefBoardMain},
		{"imported id enum", []*ir.Package{boolRefOwner(), boolRefUser(boolRefOwner())}, []string{"demo/board/out/board.gen.cpp", "demo/tref/out/tref.gen.cpp", "demo/tref/out/tref_conformance.gen.cpp"}, "demo/tref/out/tref.gen.h", boolRefUserMain},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for _, p := range c.pkgs {
				out := filepath.Join(dir, filepath.FromSlash(cppEmit(p).Dir))
				if err := os.MkdirAll(out, 0o755); err != nil {
					t.Fatal(err)
				}
				writeFiles(t, out, generate(t, p))
			}
			main := fmt.Sprintf(boolRefMainFmt, c.header, c.runEntry)
			if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(main), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, got := range buildAndRun(t, dir, append(c.sources, "main.cpp")) {
				if got != boolRefWant {
					t.Errorf("got %q, want %q", got, boolRefWant)
				}
			}
		})
	}
}
