package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// refInto is a ref into value of package pkg, through path.
func refInto(pkg, value string, path ...string) ir.TypeRef {
	return ir.TypeRef{Kind: types.Ref, Key: &ir.TypeRef{Kind: types.String}, Ref: &ir.RefTarget{Coll: types.CollLet, Pkg: pkg, Value: value, Path: path, Elem: &ir.Record{Pkg: pkg, Name: "Left"}}}
}

// around is a type of kind holding elem.
func around(kind types.Kind, elem ir.TypeRef) ir.TypeRef { return ir.TypeRef{Kind: kind, Elem: &elem} }

// inField is a class whose only field is of type t.
func inField(t ir.TypeRef) *ir.Record {
	return &ir.Record{Pkg: "snap", Name: "Held", Fields: []*ir.Field{{Name: "at", Type: t}}}
}

// inResult is a class whose only export fn, of kind, returns t.
func inResult(kind ir.FnKind, t ir.TypeRef) *ir.Record {
	return &ir.Record{Pkg: "snap", Name: "Held", Methods: []*ir.ExportFn{{Name: "at", Kind: kind, Result: t}}}
}

// snapPlan is the plan of package snap in data mode: a @reload table lefts, a table drafts opened alone, and for each of holders a value of Outer, which holds held, @reload or not.
func snapPlan(held *ir.Record, holders ...bool) (pl *ir.GoNamePlan, lefts *ir.Value, outer *ir.Record) {
	left := &ir.Record{Pkg: "snap", Name: "Left", Fields: []*ir.Field{{Name: "n", Type: ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}}}}
	outer = &ir.Record{Pkg: "snap", Name: "Outer", Fields: []*ir.Field{{Name: "held", Type: around(types.List, ir.TypeRef{Kind: types.Record, Named: held})}}}
	table := ir.TypeRef{Kind: types.Table, Elem: &ir.TypeRef{Kind: types.Record, Named: left}}
	lefts = &ir.Value{Name: "lefts", Reload: true, Type: table}
	p := &ir.Package{Name: "snap", Types: []ir.Type{left, held, outer}, Values: []*ir.Value{lefts, {Name: "drafts", Type: table}},
		Emits: []*ir.Emit{{Target: ir.TargetGo, Mode: ir.ModeData, GoPackage: "snap"}}}
	for i, reload := range holders {
		p.Values = append(p.Values, &ir.Value{Name: []string{"one", "two"}[i], Reload: reload, Type: ir.TypeRef{Kind: types.Record, Named: outer}})
	}
	return ir.PlanGoNames(p, p.Emits[0]), lefts, outer
}

// TestTakesSnapshot is DECISIONS 788 (CODEGEN.md §5.8, §5.11; BINARY.md §6.3): a class reads with the snapshot, and is looked up in it, when a @reload value holds it and it reads a ref into a @reload container, wherever the ref stands: always when only @reload values hold the class, only while a snapshot is read when a value opened alone holds it too, and never when no @reload value does.
func TestTakesSnapshot(t *testing.T) {
	ref := refInto("snap", "lefts")
	arm := &ir.Dependent{Pkg: "snap", Name: "Goal", Branches: []*ir.Branch{{Name: "a", Members: []int{0}, Type: ref}}}
	text := ir.TypeRef{Kind: types.String}
	for _, c := range []struct {
		name string
		held *ir.Record
	}{
		{"a field", inField(ref)},
		{"an optional", inField(around(types.Optional, ref))},
		{"a list below a list", inField(around(types.List, around(types.List, ref)))},
		{"a map's keys", inField(ir.TypeRef{Kind: types.Map, Key: &ref, Elem: &text})},
		{"a map's values", inField(ir.TypeRef{Kind: types.Map, Key: &text, Elem: &ref})},
		{"a map's lists", inField(ir.TypeRef{Kind: types.Map, Key: &text, Elem: &ir.TypeRef{Kind: types.List, Elem: &ref}})},
		{"a union", inField(ir.TypeRef{Kind: types.LitUnion, Elem: &ref})},
		{"an arm", inField(ir.TypeRef{Kind: types.TypeApp, Named: arm})},
		{"a stored result", inResult(ir.FnPrecomputed, ref)},
		{"a lookup's cells", inResult(ir.FnLookup, ref)},
	} {
		for _, h := range []struct {
			name    string
			holders []bool
			takes   bool
			check   ir.GoRefCheck
		}{
			{"a snapshot", []bool{true}, true, ir.GoRefSnapshot},
			{"two of a snapshot", []bool{true, true}, true, ir.GoRefSnapshot},
			{"a snapshot and a value opened alone", []bool{true, false}, true, ir.GoRefMaybeSnapshot},
			{"a value opened alone", []bool{false}, false, ir.GoRefUnchecked},
		} {
			pl, lefts, outer := snapPlan(c.held, h.holders...)
			check, target := pl.RefCheck(ref.Ref, c.held)
			if check != h.check || (target == lefts) != h.takes {
				t.Errorf("%s, held by %s: checked %d in %v, want %d", c.name, h.name, check, target, h.check)
			}
			if pl.TakesSnapshot(c.held) != h.takes || pl.TakesSnapshot(outer) != h.takes || pl.HoldsFile(lefts) != h.takes {
				t.Errorf("%s, held by %s: takes the snapshot %t, through its holder %t, keeps the file %t, want %t", c.name, h.name, pl.TakesSnapshot(c.held), pl.TakesSnapshot(outer), pl.HoldsFile(lefts), h.takes)
			}
		}
	}
}

// TestTakesNoSnapshot is DECISIONS 788 (CODEGEN.md §5.8): a ref through a `let` path, into a value opened alone or into another package's is looked up in no snapshot, so the class of a @reload value that holds no other reads without it.
func TestTakesNoSnapshot(t *testing.T) {
	for _, ref := range []ir.TypeRef{refInto("snap", "lefts", "zones"), refInto("snap", "drafts"), refInto("lib", "lefts"), refInto("snap", "gone")} {
		held := inField(ref)
		pl, lefts, outer := snapPlan(held, true)
		if check, target := pl.RefCheck(ref.Ref, held); check != ir.GoRefUnchecked || target != nil {
			t.Errorf("a ref into %s.%s%q: checked %d in %v, want unchecked", ref.Ref.Pkg, ref.Ref.Value, ref.Ref.Path, check, target)
		}
		if pl.TakesSnapshot(held) || pl.TakesSnapshot(outer) || pl.HoldsFile(lefts) || pl.TakesSnapshot(nil) {
			t.Errorf("a ref into %s.%s%q takes the snapshot", ref.Ref.Pkg, ref.Ref.Value, ref.Ref.Path)
		}
	}
}

// TestTakesRows is CODEGEN.md §5.8: a class one table opened alone holds reads with that table when it, or a class it holds, resolves a ref into its rows, in a lookup's cell too, which Walks leaves out (E8019 ResolvedLookupResult); one a @reload table holds, or no table, does not.
func TestTakesRows(t *testing.T) {
	for _, c := range []struct {
		name       string
		kind       ir.FnKind
		reload     bool
		rows, walk bool
	}{{"a stored result", ir.FnPrecomputed, false, true, true}, {"a lookup's cells", ir.FnLookup, false, true, false}, {"a lookup's cells of a snapshot", ir.FnLookup, true, false, false}} {
		held := inResult(c.kind, refInto("snap", "steps"))
		step := &ir.Record{Pkg: "snap", Name: "Step", Fields: []*ir.Field{{Name: "held", Type: ir.TypeRef{Kind: types.Record, Named: held}}}}
		steps := &ir.Value{Name: "steps", Reload: c.reload, Type: ir.TypeRef{Kind: types.Table, Elem: &ir.TypeRef{Kind: types.Record, Named: step}}}
		p := &ir.Package{Name: "snap", Types: []ir.Type{held, step}, Values: []*ir.Value{steps}, Emits: []*ir.Emit{{Target: ir.TargetGo, Mode: ir.ModeData, GoPackage: "snap"}}}
		pl := ir.PlanGoNames(p, p.Emits[0])
		if pl.TakesRows(held) != c.rows || pl.TakesRows(step) != c.rows || pl.Walks(step) != c.walk || pl.TakesSnapshot(step) != c.reload {
			t.Errorf("%s: takes the rows %t, through its holder %t, walks %t, takes the snapshot %t", c.name, pl.TakesRows(held), pl.TakesRows(step), pl.Walks(step), pl.TakesSnapshot(step))
		}
	}
	held := inResult(ir.FnLookup, refInto("snap", "drafts"))
	if pl, _, outer := snapPlan(held, false); pl.TakesRows(held) || pl.TakesRows(outer) {
		t.Error("a record opened alone has no rows")
	}
}
