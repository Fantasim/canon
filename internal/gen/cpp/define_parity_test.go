package cppgen_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// definesParityPackage is demo.defs: a table hits of Hit, whose fields ref the define table
// monsters (one, optional, a list, an optional list, a path, pairs), with a C++ data emit.
func definesParityPackage() *ir.Package {
	mon := ir.TypeRef{Kind: types.Ref, Key: &tString, Ref: &ir.RefTarget{Coll: types.CollDefines, Pkg: "demo.defs", Value: "monsters", Local: true}}
	optional := func(f *ir.Field) *ir.Field { f.Optional = true; return f }
	bonus := &ir.Record{Pkg: "demo.defs", Name: "Bonus", Fields: []*ir.Field{field("kind", "kind", "", mon), field("amount", "amount", "", tInt)}}
	hit := &ir.Record{Pkg: "demo.defs", Name: "Hit", Fields: []*ir.Field{
		field("monster", "monster", "", mon), optional(field("alt", "alt", "", mon)),
		field("all", "all", "", listOf(mon)), optional(field("maybe", "maybe", "", listOf(mon))),
		{Name: "deep", WirePath: []string{"legacy", "deep"}, Type: mon},
		{Name: "bonuses", Type: listOf(ir.TypeRef{Kind: types.Record, Named: bonus}), Pairs: &types.Pairs{Keys: [2]string{"k{i}", "a{i}"}, Slots: 2}},
	}}
	elem := ir.TypeRef{Kind: types.Record, Named: hit}
	hits := &ir.Value{Name: "hits", Schema: "demo.defs.Hit@00000001", IDs: []string{"a"}, Type: ir.TypeRef{Kind: types.Table, Elem: &elem}}
	cppEmit := &ir.Emit{Target: ir.TargetCpp, Out: "out/", Dir: "demo/defs/out", Mode: ir.ModeData, Namespace: "demo::defs"}
	return &ir.Package{
		Name: "demo.defs", Dir: "demo/defs", Types: []ir.Type{bonus, hit}, Values: []*ir.Value{hits}, Emits: []*ir.Emit{cppEmit},
		Defines: []*ir.DefineTable{{Pkg: "demo.defs", Value: "monsters", Names: []string{"MI_A", "MI_B"}, Values: []int64{7, 9}}},
	}
}

// definesHeld holds demo.defs' define table as binwire.Verdict's held set: the C++ reader looks each define key up as it reads it (CODEGEN.md §5.8; owed 112).
var definesHeld = binwire.Held{"demo.defs.monsters": {"MI_A": true, "MI_B": true}}

// defineParityRows are hits rows in the value notation (binread_values_test.go) and what the driver prints for them ("" for binwire.Verdict's refusal, `unknownValue`).
var defineParityRows = []struct{ name, rows, want string }{
	{
		"good", `"a": {"monster": "MI_A", "alt": "MI_B", "all": ["MI_A", "MI_B"], "maybe": null, "deep": "MI_B", "bonuses": [{"kind": "MI_B", "amount": 3}]},` +
			`"b": {"monster": "MI_B", "alt": null, "all": [], "maybe": ["MI_A"], "deep": "MI_A", "bonuses": []}`,
		"a monster=MI_A=7 alt=MI_B=9 all=[MI_A=7,MI_B=9] maybe=none deep=MI_B=9 bonuses=[MI_B=9:3]" +
			" | b monster=MI_B=9 alt=none all=[] maybe=[MI_A=7] deep=MI_A=7 bonuses=[]",
	},
	{"one", `"a": {"monster": "MI_Z", "all": [], "deep": "MI_A", "bonuses": []}`, ""},
	{"optional", `"a": {"monster": "MI_A", "alt": "mi_b", "all": [], "deep": "MI_A", "bonuses": []}`, ""},
	{"list", `"a": {"monster": "MI_A", "all": ["MI_B", "MI_C"], "deep": "MI_A", "bonuses": []}`, ""},
	{"optlist", `"a": {"monster": "MI_A", "all": [], "maybe": ["MI_"], "deep": "MI_A", "bonuses": []}`, ""},
	{"path", `"a": {"monster": "MI_A", "all": [], "deep": "MI_D", "bonuses": []}`, ""},
	{"pairs", `"a": {"monster": "MI_A", "all": [], "deep": "MI_A", "bonuses": [{"kind": "MI_A", "amount": 1}, {"kind": "MI_E", "amount": 2}]}`, ""},
}

// CODEGEN.md §5.8, §5.9: the binary reader looks define refs up as it reads them, from binwire's file: a key the program's table lacks is `unknownValue`, with binwire.Verdict's text given the table as held (BINARY.md §6.3). The Go driver and its JSON half went with the JSON data loaders (ADR-0028 §6.13).
func TestDefineParity(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles generated C++")
	}
	p := definesParityPackage()
	v := bvValue(t, p, "hits")
	dir := t.TempDir()
	args, wants := make([]string, len(defineParityRows)), make([]string, len(defineParityRows))
	for i, r := range defineParityRows {
		args[i] = filepath.Join(dir, r.name+binExt)
		file := bvFile(t, p, v, "{"+r.rows+"}")
		writeBytes(t, args[i], file)
		wants[i] = r.want
		if r.want == "" {
			wants[i] = "error " + bvVerdict(t, p, v, file, binwire.Reader{Label: args[i], Held: definesHeld})
		}
	}
	writeFiles(t, dir, generate(t, p))
	copyFile(t, filepath.Join("testdata", "main", "defines_main.cpp"), filepath.Join(dir, "main.cpp"), same)
	for _, out := range buildAndRun(t, dir, []string{"main.cpp", "defs.gen.cpp"}, args...) {
		got := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if len(got) != len(defineParityRows) {
			t.Fatalf("%d lines for %d files:\n%s", len(got), len(defineParityRows), out)
		}
		for i, r := range defineParityRows {
			if got[i] != wants[i] {
				t.Errorf("%s:\n got %s\nwant %s", r.name, got[i], wants[i])
			}
		}
	}
}
