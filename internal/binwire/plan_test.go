package binwire_test

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// BINARY.md §4.5 (BIN-06): Vector 2's Opts: hp presence 0, alive presence 1 and value 2, $hasHp value 3, 4 bits.
func TestPlan(t *testing.T) {
	_, v := valueIn(t, analyze(t, vectorsDir, nil), "vec", "opts")
	rec := v.Type.Named.(*ir.Record)
	plan := binwire.PlanOf(rec.Fields, rec.Methods)
	type bits struct{ presence, value int }
	want := map[string]bits{"name": {-1, -1}, "hp": {0, -1}, "alive": {1, 2}, "tags": {-1, -1}, "flags": {-1, -1}, "hasHp": {-1, 3}}
	if plan.Bits != 4 || len(plan.Slots) != len(want) {
		t.Fatalf("plan %+v, want 4 bits and %d slots", plan, len(want))
	}
	for i, s := range plan.Slots {
		name := ""
		if s.Field != nil {
			name = s.Field.Name
		} else {
			name = s.Fn.Name
		}
		if w := want[name]; s.Presence != w.presence || s.Value != w.value || i >= len(rec.Fields) && s.Fn == nil {
			t.Errorf("slot %d %s: presence %d value %d, want %d %d", i, name, s.Presence, s.Value, w.presence, w.value)
		}
	}
}

// BINARY.md §4.5, §6.3 (DECISIONS 690; CODEGEN.md §4.4): Never is each optional Never field's presence bit, in slot order, and Reads holds for an area with any other bit: fix.nev's n at bit 0 beside b's two bits; two Never? fields alone (no bit read); nfn.R's stored Never? result alone; vec.opts' Bools, no Never.
func TestPlanNever(t *testing.T) {
	never := func(name string) *ir.Field {
		return &ir.Field{Name: name, Optional: true, Type: ir.TypeRef{Kind: types.Never}}
	}
	_, nev := valueIn(t, analyze(t, fixturesProject, nil), "fix", "nev")
	_, opts := valueIn(t, analyze(t, vectorsDir, nil), "vec", "opts")
	_, nfn := valueIn(t, analyze(t, fixturesProject, nil), "nfn", "r")
	nevRec, optsRec, nfnRec := nev.Type.Named.(*ir.Record), opts.Type.Named.(*ir.Record), nfn.Type.Named.(*ir.Record)
	for _, c := range []struct {
		name  string
		plan  *binwire.Plan
		never []int
		reads bool
	}{
		{"fix.Nev", binwire.PlanOf(nevRec.Fields, nevRec.Methods), []int{0}, true},
		{"two Never? fields", binwire.PlanOf([]*ir.Field{never("n"), never("m")}, nil), []int{0, 1}, false},
		{"vec.Opts", binwire.PlanOf(optsRec.Fields, optsRec.Methods), nil, true},
		{"nfn.R's stored Never? result", binwire.PlanOf(nfnRec.Fields, nfnRec.Methods), []int{0}, false},
	} {
		if got := c.plan.Never(); !slices.Equal(got, c.never) || c.plan.Reads() != c.reads {
			t.Errorf("%s: Never %v, Reads %v; want %v, %v", c.name, got, c.plan.Reads(), c.never, c.reads)
		}
	}
}

// BINARY.md §4.5, §6.3: Pairs are the presence and value bit of each optional Bool slot in slot order, and no other slot's: an optional Int has a presence bit alone, a plain Bool a value bit alone.
func TestPlanPairs(t *testing.T) {
	field := func(name string, kind types.Kind, optional bool) *ir.Field {
		return &ir.Field{Name: name, Optional: optional, Type: ir.TypeRef{Kind: kind}}
	}
	plan := binwire.PlanOf([]*ir.Field{field("a", types.Bool, true), field("b", types.Int, true), field("c", types.Bool, false), field("d", types.Bool, true)}, nil)
	if got, want := plan.Pairs(), []int{0, 1, 4, 5}; !slices.Equal(got, want) {
		t.Errorf("Pairs %v, want %v", got, want)
	}
	if got := binwire.PlanOf([]*ir.Field{field("n", types.Never, true)}, nil).Pairs(); got != nil {
		t.Errorf("Pairs of a Never? field %v, want none", got)
	}
}

// BINARY.md §4.5 (BIN-06), IMPLEMENTATION-PLAN §4.9: Slot's four fields, Plan's two, and the exported constants.
func TestPlanShape(t *testing.T) {
	shapes := []struct {
		typ  reflect.Type
		want []string
	}{
		{reflect.TypeFor[binwire.Slot](), []string{"Field *ir.Field", "Fn *ir.ExportFn", "Presence int", "Value int"}},
		{reflect.TypeFor[binwire.Plan](), []string{"Bits int", "Slots []binwire.Slot"}},
	}
	for _, sh := range shapes {
		typ, want := sh.typ, sh.want
		var got []string
		for i := range typ.NumField() {
			got = append(got, typ.Field(i).Name+" "+typ.Field(i).Type.String())
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", typ, got, want)
		}
	}
	consts := []struct {
		name      string
		got, want any
	}{
		{"Magic", binwire.Magic, [8]byte{0x89, 'C', 'N', 'B', '\r', '\n', 0x1A, '\n'}},
		{"Version", binwire.Version, 1}, {"ChunkRows", binwire.ChunkRows, 256}, {"MinHeadBytes", binwire.MinHeadBytes, 32},
		{"MaxFileBytes", binwire.MaxFileBytes, 1 << 30}, {"MaxCount", binwire.MaxCount, 16_777_215},
		{"MaxDepth", binwire.MaxDepth, 512}, {"MaxSchemaBytes", binwire.MaxSchemaBytes, 486},
		{"MarkerBytes", binwire.MarkerBytes, 512}, {"FormatVersion", binwire.FormatVersion, "canon-bin/1"},
		{"kinds", []int{binwire.KindValue, binwire.KindList, binwire.KindKeyed, binwire.KindTable}, []int{0, 1, 2, 3}},
		{"FlagFns", binwire.FlagFns, 1},
	}
	for _, c := range consts {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

// BINARY.md §6.5 (BIN-24): the static sites.
func TestSiteOf(t *testing.T) {
	for _, c := range []struct {
		owner, field string
		levels       []binwire.Level
		want         string
	}{
		{"Item", "tags", []binwire.Level{binwire.LevelElem}, "Item.tags[]"},
		{"Item", "m", []binwire.Level{binwire.LevelKey}, "Item.m{key}"},
		{"Item", "m", []binwire.Level{binwire.LevelValue}, "Item.m{value}"},
		{"Reward.item", "count", nil, "Reward.item.count"},
		{"", "scores", []binwire.Level{binwire.LevelElem}, "scores[]"},
		{"Status", "$weight()", nil, "Status.$weight()"},
	} {
		if got := binwire.SiteOf(c.owner, c.field, c.levels); got != c.want {
			t.Errorf("SiteOf(%q, %q, %v) = %q, want %q", c.owner, c.field, c.levels, got, c.want)
		}
	}
}

// BINARY.md §4.12 (BIN-13): Vector 7's ref domains are written closed, open, stale, and its cells 08 00, whatever the entry order the domains come in.
func TestRefDomainSorted(t *testing.T) {
	p, v := valueIn(t, analyze(t, vectorsDir, nil), "flow", "statuses")
	want, err := os.ReadFile(filepath.Join(vectorsDir, "flow.statuses"+types.BinaryDataExt))
	if err != nil {
		t.Fatal(err)
	}
	fns, err := ir.PackageFns(p.Fns)
	if err != nil {
		t.Fatal(err)
	}
	for _, perm := range [][]int{{0, 1, 2}, {2, 1, 0}, {1, 2, 0}} {
		in := inputOf(t, p, v)
		in.Fns = []wire.Fn{reordered(fns[0], perm)}
		got, err := binwire.Encode(in)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("domains in order %v: %v\n%x\nwant\n%x", perm, err, got, want)
		}
	}
}

// reordered is the two-parameter lookup fn with both domains in perm's order, its cells moved with them.
func reordered(fn wire.Fn, perm []int) wire.Fn {
	n := len(fn.Domains[0])
	out := wire.Fn{Name: fn.Name, Cells: make([]value.Value, len(fn.Cells))}
	for _, d := range fn.Domains {
		nd := make([]value.Value, n)
		for i, j := range perm {
			nd[i] = d[j]
		}
		out.Domains = append(out.Domains, nd)
	}
	for i, a := range perm {
		for j, b := range perm {
			out.Cells[i*n+j] = fn.Cells[a*n+b]
		}
	}
	return out
}

// BINARY.md §4.2 (BIN-04): `[soulbound, tradable]` and `[tradable, soulbound]` both write the mask 05.
func TestBitsMask(t *testing.T) {
	p, v := valueIn(t, analyze(t, vectorsDir, nil), "vec", "opts")
	opts := v.V.(*value.Record)
	flags := slices.IndexFunc(v.Type.Named.(*ir.Record).Fields, func(f *ir.Field) bool { return f.Name == "flags" })
	list := opts.Fields[flags].(*value.List)
	for _, elems := range [][]value.Value{list.Elems, {list.Elems[1], list.Elems[0]}} {
		fields := slices.Clone(opts.Fields)
		fields[flags] = &value.List{T: list.T, Elems: elems}
		swapped := *v
		swapped.V = &value.Record{T: opts.T, Fields: fields}
		in := inputOf(t, p, v)
		in.Value = &swapped
		in.Methods = func(*value.Record) []wire.Fn { return []wire.Fn{{Name: "hasHp", Result: &value.Bool{V: true}}} }
		got, err := binwire.Encode(in)
		if err != nil || len(got) != 80 || got[0x4c] != 0x05 {
			t.Errorf("flags %v: %v, %x", elems, err, got)
		}
	}
}
