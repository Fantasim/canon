package ir_test

import (
	"bytes"
	"encoding/binary"
	"maps"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// appIn is the first dependent type r holds down its elements, through the field of each record it reaches named by fields in turn; nil when none.
func appIn(r *ir.TypeRef, fields []string) *ir.TypeRef {
	for r != nil && r.Kind != types.TypeApp {
		rec, isRec := r.Named.(*ir.Record)
		if r.Kind != types.Record || !isRec {
			r = r.Elem
			continue
		}
		i := -1
		if len(fields) > 0 {
			i = slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == fields[0] })
		}
		if i < 0 {
			return nil
		}
		r, fields = &rec.Fields[i].Type, fields[1:]
	}
	return r
}

// discSource is the source the discriminant of the dependent type value name holds (through the record fields named by fields) is read from.
func discSource(t *testing.T, pkgs []*ir.Package, name string, fields []string) ir.Source {
	t.Helper()
	v := valueOf(pkgs, "a", name)
	if v == nil {
		t.Fatalf("no value a.%s", name)
	}
	app := appIn(&v.Type, fields)
	if app == nil {
		t.Fatalf("a.%s holds no dependent type", name)
	}
	d := app.Named.(*ir.Dependent)
	return *app.Args[d.DiscParam]
}

// sourceCase is a value of package a, the record fields down to its dependent type, and the source its discriminant must read.
type sourceCase struct {
	value  string
	fields []string
	want   ir.Source
}

// checkSources wants each case's discriminant read from its source.
func checkSources(t *testing.T, pkgs []*ir.Package, cases []sourceCase) {
	t.Helper()
	for _, c := range cases {
		got := discSource(t, pkgs, c.value, c.fields)
		if got.From != c.want.From || got.Param != c.want.Param || got.KeyDepth != c.want.KeyDepth || !slices.Equal(got.WirePath, c.want.WirePath) {
			t.Errorf("%s %v reads %+v, want %+v", c.value, c.fields, got, c.want)
		}
	}
}

// TYPES.md §11.4, DECISIONS 606, 682 (FINGERPRINT.md §4.4; IMPLEMENTATION-PLAN §4.5): an application of a type function without a match is its expansion, and a source inside it reads what the application was given, as verification binds it: SK(b) in record HT(a, b) is param1; SK(e) and SK(j) in {e in evs: {j in ins: …}} are key(1) and key(0); an argument's path comes first, then the expansion's (key(0)["ev","x"], field["w","ev","x"]); a dependent map inside the expansion adds to the depth, and its binder shadows none of the application's (gShadow); a function applied inside another, and a record applied in one (FR), read the outer application's argument.
func TestSourceOfExpansion(t *testing.T) {
	pkgs := analyzeE2E(t, "testdata/e2e/expansion.txtar")
	checkSources(t, pkgs, []sourceCase{
		{"ht", []string{"v"}, ir.Source{From: types.ArgParam, Param: 1}},
		{"hu", []string{"v"}, ir.Source{From: types.ArgParam}},
		{"rp", []string{"v"}, ir.Source{From: types.ArgParam, WirePath: []string{"x"}}},
		{"rfs", []string{"v"}, ir.Source{From: types.ArgField, WirePath: []string{"e"}}},
		{"rfs", []string{"p"}, ir.Source{From: types.ArgField, WirePath: []string{"w", "ev", "x"}}},
		{"outer", nil, ir.Source{From: types.ArgKey, KeyDepth: 1}},
		{"inner", nil, ir.Source{From: types.ArgKey}},
		{"path", nil, ir.Source{From: types.ArgKey, WirePath: []string{"ev"}}},
		{"compose", nil, ir.Source{From: types.ArgKey, WirePath: []string{"ev", "x"}}},
		{"nested", nil, ir.Source{From: types.ArgKey, KeyDepth: 1}},
		{"gOuter", nil, ir.Source{From: types.ArgKey, KeyDepth: 1}},
		{"gShadow", nil, ir.Source{From: types.ArgKey, KeyDepth: 1}},
		{"gInner", nil, ir.Source{From: types.ArgKey, KeyDepth: 1}},
		{"gDeep", nil, ir.Source{From: types.ArgKey, KeyDepth: 2}},
		{"holdT", []string{"h", "v"}, ir.Source{From: types.ArgParam, Param: 1}},
	})
	if args := valueOf(pkgs, "a", "fr").Type.Elem.Elem.Args; len(args) != 1 || args[0].From != types.ArgKey || args[0].KeyDepth != 1 {
		t.Errorf("FR(e) applies RP to %+v, want key(1)", args)
	}
}

// FINGERPRINT.md §3, §4.4, §5 (TYPES.md §11.4; DECISIONS 682): an expansion's text is the expansion's with the application's arguments in place, so HT (SK(b)) and HU (SK(a)), and SK(e) and SK(j) under two dependent maps, differ in text and hash; SK0(b) writes the text TS(b) writes.
func TestFingerprintExpansion(t *testing.T) {
	pkgs := analyzeE2E(t, "testdata/e2e/expansion.txtar")
	arms := `["k"],"one"=ref(String),"two"=ref(String))`
	field := func(src, before, after string) string {
		return `  field ["v"] ` + before + `dep(` + src + `,` + arms + after + ` opt=0 none=- unit=- enc=-`
	}
	applied := func(src string) string {
		return fpLines("canon-fp v2", "root map(ref(String),map(ref(String),@0<key(1),key(0)>))", "type @0 record params=2", field(src, "union(", `,"default")`))
	}
	want := map[string]string{
		"ht":    applied("param1"),
		"hu":    applied("param0"),
		"outer": fpLines("canon-fp v2", `root map(ref(String),map(ref(String),union(dep(key(1),`+arms+`,"default")))`),
		"inner": fpLines("canon-fp v2", `root map(ref(String),map(ref(String),union(dep(key(0),`+arms+`,"default")))`),
		"gDeep": fpLines("canon-fp v2", `root map(ref(String),map(ref(String),map(ref(String),union(dep(key(2),`+arms+`,"default"))))`),
		"holdT": fpLines("canon-fp v2", "root @0", "type @0 record params=0",
			`  field ["a"] ref(String) opt=0 none=- unit=- enc=-`, `  field ["b"] ref(String) opt=0 none=- unit=- enc=-`,
			`  field ["h"] @1<field["a"],field["b"]> opt=0 none=- unit=- enc=-`, "type @1 record params=2", field("param1", "", "")),
	}
	text := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		got, err := ir.Fingerprint(&valueOf(pkgs, "a", name).Type, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if text[name] = string(got); text[name] != want[name] {
			t.Errorf("%s:\n%s\nwant:\n%s", name, got, want[name])
		}
	}
	for _, pair := range [][2]string{{"ht", "hu"}, {"outer", "inner"}} {
		a, b := valueOf(pkgs, "a", pair[0]).Schema, valueOf(pkgs, "a", pair[1]).Schema
		if schemaHash(a) == schemaHash(b) {
			t.Errorf("%s and %s read different arguments and share a hash: %s, %s", pair[0], pair[1], a, b)
		}
	}
	if a, b := valueOf(pkgs, "a", "holdT").Schema, valueOf(pkgs, "a", "holdD").Schema; schemaHash(a) != schemaHash(b) {
		t.Errorf("SK0(b) and TS(b) differ: %s, %s", a, b)
	}
}

// BINARY.md §4.11, DECISIONS 606, 682 (TYPES.md §11.4): in {e in evs: {i in ins: L(e)}}, L's expansion T(e) reads the outer key, so Entry indexes evs, whose entries an encoder reads there, and not ins, which no discriminant path crosses (as TestEntryOuterKey for T(e) itself).
func TestEntryThroughExpansion(t *testing.T) {
	pkgs := analyzeE2E(t, "testdata/e2e/entryexpansion.txtar")
	p := irPackageNamed(t, pkgs, "a")
	outer := valueOf(pkgs, "a", "outer").V.(*value.Map)
	var evs []*value.Ref
	for _, k := range outer.Keys {
		evs = append(evs, k.(*value.Ref))
	}
	checkEntries(t, p, evs, valueOf(pkgs, "a", "evs").V.(*value.Table).Entries)
	for _, k := range outer.Vals[0].(*value.Map).Keys {
		if e := p.Entry(k.(*value.Ref)); e != nil {
			t.Errorf("Entry(%s) = %v: no discriminant path crosses ins", k.(*value.Ref).Key.Text(), e)
		}
	}
}

// BINARY.md §4.11, DECISIONS 606 (TYPES.md §11.4, §11.6): holdT's h.v, SK0(b) for b = i1 of kind two, is judged against TS's arm `two` (ref ins), while a = e1 is of kind one and both arms are a ref keyed by a String; the encoder writes the member verification judges, so holdT's chunk is holdD's byte for byte, whose h.v is TS(b) itself (their heads differ by the schema name). A source naming a instead (param0) writes member one: a value read under the wrong arm without a failure.
func TestBinaryExpansionMember(t *testing.T) {
	sameChunks(t, "testdata/e2e/expansion.txtar", [2]string{"holdT", "holdD"})
}

// sameChunks encodes each pair of values of package a of the archive at path and wants their chunks alike, byte for byte (BINARY.md §5.2, §5.4).
func sameChunks(t *testing.T, path string, pairs ...[2]string) {
	t.Helper()
	pkgs := analyzeE2E(t, path)
	p := irPackageNamed(t, pkgs, "a")
	methods, _ := ir.DataMethods(p)
	chunks := func(name string) []byte {
		b, err := binwire.Encode(&binwire.Input{Pkg: p, Value: valueOf(pkgs, "a", name), Methods: methods})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return b[binary.LittleEndian.Uint32(b[16:]):] // the head size at offset 16 (BINARY.md §5.2)
	}
	for _, pair := range pairs {
		if a, b := chunks(pair[0]), chunks(pair[1]); !bytes.Equal(a, b) {
			t.Errorf("%s encodes another member than %s:\n%x\n%x", pair[0], pair[1], a, b)
		}
	}
}

// TYPES.md §11.4, DECISIONS 606, 682 (BINARY.md §4.11): L2(k) is W2(k), whose arms share one shape: RR's f, L2(b), reads param1; L2(o) as a dependent map's value reads key(0), one map further in key(1); L2(e) in a record without parameters reads field["e"]. Encoded, krr, lone, deep and rws write the member their twins applying W2 itself write: krr wrote member flag, read from a, when its source was param0, and the others were refused (ErrInternal) when it named a parameter that is not there.
func TestExpansionMembers(t *testing.T) {
	path := "testdata/e2e/expansionmembers.txtar"
	pkgs := analyzeE2E(t, path)
	checkSources(t, pkgs, []sourceCase{
		{"krr", []string{"f"}, ir.Source{From: types.ArgParam, Param: 1}},
		{"lone", nil, ir.Source{From: types.ArgKey}},
		{"deep", nil, ir.Source{From: types.ArgKey, KeyDepth: 1}},
		{"rws", []string{"w"}, ir.Source{From: types.ArgField, WirePath: []string{"e"}}},
	})
	sameChunks(t, path, [2]string{"krr", "krrD"}, [2]string{"lone", "loneD"}, [2]string{"deep", "deepD"}, [2]string{"rws", "rwd"})
}

// DECISIONS 350, TYPES.md §11.4 (CODEGEN.md §5.6): RW's w, L2(e), is W2(e) reading the earlier ref field e, so it has the build-time branch table RD's w, W2(e) itself, has, and a cpp loader reads it: no E8019 (analyzeE2E wants no error), where a source naming a parameter RW does not have left it DependentType.
func TestExpansionBranches(t *testing.T) {
	pkgs := analyzeE2E(t, "testdata/e2e/expansionrules.txtar")
	table := func(name string) *ir.BranchTable {
		rec := valueOf(pkgs, "a", name).Type.Elem.Named.(*ir.Record)
		return rec.Fields[1].Branches
	}
	rw, rd := table("rws"), table("rwd")
	if rw == nil || rd == nil || !slices.Equal(rw.Keys, rd.Keys) || !slices.Equal(rw.Branches, rd.Branches) {
		t.Errorf("RW.w branches %+v, RD.w %+v: want one table", rw, rd)
	}
}
