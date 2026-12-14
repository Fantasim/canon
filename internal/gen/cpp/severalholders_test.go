package cppgen_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// severalHoldersFixture is Item, held by two @reload keyed lists, with a ref into "left" (CODEGEN.md §5.8, §5.11).
func severalHoldersFixture() *ir.Package {
	const pkg = "demo.holders"
	rec := &ir.Record{Pkg: pkg, Name: "Item", Fields: []*ir.Field{field("a", "a", "", tString)}}
	key := tString
	ref := ir.TypeRef{Kind: types.Ref, Key: &key, Ref: &ir.RefTarget{Coll: types.CollLet, Pkg: pkg, Value: "left", Elem: rec, Keyed: true}}
	rec.Fields = append(rec.Fields, field("peer", "peer", "", ref))
	elem := ir.TypeRef{Kind: types.Record, Named: rec}
	value := func(name string) *ir.Value {
		return &ir.Value{Name: name, Reload: true, Schema: "demo.holders.Item@00000001", Type: ir.TypeRef{
			Kind: types.List, Elem: &elem, KeyedBy: &ir.KeyField{Name: "a", WirePath: []string{"a"}},
		}}
	}
	emit := &ir.Emit{Target: ir.TargetCpp, Dir: "demo/holders/out", Mode: ir.ModeData, Namespace: "demo::holders"}
	return &ir.Package{
		Name: pkg, Dir: "demo/holders", Types: []ir.Type{rec},
		Values: []*ir.Value{value("left"), value("right")}, Emits: []*ir.Emit{emit},
	}
}

// severalHoldersFiles are the two snapshots' files by value, in the value notation (binread_values_test.go): good, whose right's peer is in left, and bad, whose right's peer names no row of left.
var severalHoldersFiles = []struct{ dir, left, right string }{
	{"good", `[{"a": "L1", "peer": "L1"}]`, `[{"a": "R1", "peer": "L1"}]`},
	{"bad", `[{"a": "L1", "peer": "L1"}]`, `[{"a": "R1", "peer": "nope"}]`},
}

// TestSeveralHoldersCompileAndRun: a good snapshot resolves the ref into the other value; a key that value lacks refuses the Reload with `noEntry` as it is read (CODEGEN.md §5.8, §5.9, §5.11; ADR-0028 §6.14, C2). The files are binwire's.
func TestSeveralHoldersCompileAndRun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := severalHoldersFixture()
	writeTree(t, dir, generate(t, p), "severalholders_main.cpp")
	for _, f := range severalHoldersFiles {
		writeBytes(t, filepath.Join(dir, f.dir, "left"+binExt), bvFile(t, p, p.Values[0], f.left))
		writeBytes(t, filepath.Join(dir, f.dir, "right"+binExt), bvFile(t, p, p.Values[1], f.right))
	}
	outs := buildAndRun(t, dir, []string{"holders.gen.cpp", "main.cpp"}, dir)
	for _, out := range outs {
		if !strings.Contains(out, "failures: 0\n") {
			t.Errorf("driver output:\n%s", out)
		}
		if !strings.Contains(out, "right.cbin: byte ") || !strings.Contains(out, ": no entry nope; rebuild the data") {
			t.Errorf("bad key refusal:\n%s\nwant noEntry for nope in right.cbin", out)
		}
	}
}
