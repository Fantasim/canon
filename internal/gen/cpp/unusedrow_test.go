package cppgen_test

import (
	"path/filepath"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const unusedPkg = "demo.unused"

// unusedRowPackage is a baked package whose keyed list holds rows that write nothing: its only field is an input (read from the environment, never baked), so Build has no statement to put in a row's block.
func unusedRowPackage() *ir.Package {
	slot := field("slot", "slot", "", tString)
	slot.Input = &types.Input{Env: "UNUSED_SLOT"}
	rec := &ir.Record{Pkg: unusedPkg, Name: "Empty", Fields: []*ir.Field{slot}}
	rt := recordType("Empty", "slot")
	rt.Pkg = unusedPkg
	coll := &types.Collection{Kind: types.CollLet, Pkg: unusedPkg, Name: "empties"}
	row := func(k string) value.Value {
		return &value.Record{T: rt, Fields: []value.Value{str(k)}, Ident: &value.Identity{Coll: coll, Key: value.Key{S: k}}}
	}
	rows := []value.Value{row("a"), row("b")}
	elem := ir.TypeRef{Kind: types.Record, Named: rec}
	v := &ir.Value{Name: "empties", Type: ir.TypeRef{Kind: types.List, Elem: &elem, KeyedBy: &ir.KeyField{Name: "slot", WirePath: []string{"slot"}}}, V: list(rows...)}
	return &ir.Package{
		Name: unusedPkg, Dir: "demo/unused",
		Types:  []ir.Type{rec},
		Values: []*ir.Value{v},
		Emits:  []*ir.Emit{{Target: ir.TargetCpp, Out: "out/", Dir: "demo/unused/out", Mode: ir.ModeBaked, Namespace: "demo::unused"}},
	}
}

// CODEGEN.md §5.9, §9 (-Wall -Wextra -Werror): a row that Build has nothing to write into gets no block, so no row local is left unused.
func TestBakedRowWithNothingToWriteHasNoBlock(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, generate(t, unusedRowPackage()))
	compileOnly(t, dir, []string{"unused.gen.cpp"})
}

// CODEGEN.md §5.9, §9 (-Wall -Wextra -Werror): from Canon source, a list element, a variant case and a nested list element whose fields are all absent get no local alias, so Build leaves none unused; a case with nothing to write is still emplaced.
func TestBakedElementsWithNothingToWriteFromSource(t *testing.T) {
	t.Parallel()
	files, err := buildFixture("testdata/unusedrow/src", lkBaked)
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := stLayout(t, files, "int main() { return 0; }\n")
	compilers, include := cxx.Toolchain(t)
	for _, cc := range compilers {
		args := append(append([]string(nil), cxx.Flags...), "-I", dir, "-I", include, "-fsyntax-only", "u/u.gen.cpp")
		if out, err := compile(cc, args, dir); err != nil {
			t.Fatalf("%s: %v\n%s", filepath.Base(cc), err, out)
		}
	}
}
