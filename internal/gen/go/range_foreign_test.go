package gogen_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// emberRanged is game.core and game.world (data) with a refinement on each position world's readers read through core's classes (CODEGEN.md §2.8, §5.15): a field, a list, its element, a case field, both dependent branches, a stored `$` result, a lookup cell and a table row's fields.
func emberRanged() []*ir.Package {
	c, w := emberfall(ir.ModeData)
	levels := c.levels.Fields
	levels[0].Type = within(intT, between(0, 9))
	levels[2].Type = within(listT(within(strT, between(1, 4))), upTo(2))
	c.reward.Cases[0].Fields[0].Type = within(intT, between(0, 100))
	c.param.Branches[0].Type = within(intT, between(0, 100))
	c.param.Branches[1].Type = within(strT, between(2, 8))
	c.width.Result = within(intT, between(0, 9))
	c.scaled.Result = within(intT, between(0, 9))
	c.marker.Fields[0].Type = within(strT, between(1, 3))
	c.marker.Fields[1].Type = within(intT, between(0, 9))
	return []*ir.Package{c.p, w}
}

// emberCase is a change of the zone forest's tree and the variant of binwire's refusal of the file encoded from it, "" for none.
type emberCase struct {
	name, variant string
	edit          func(c *core, forest, levels *value.Record)
}

// emberInstance is the instance of fn whose receiver is r.
func emberInstance(t *testing.T, fn *ir.ExportFn, r *value.Record) *ir.Instance {
	t.Helper()
	for _, in := range fn.Instances {
		if in.Recv == r {
			return in
		}
	}
	t.Fatalf("no instance of %s for the receiver", fn.Name)
	return nil
}

// emberCases are the zone forest changed at each position world's readers read through core's classes (CODEGEN.md §2.8, §5.15): a field, a list, its element, a band, a named level, a case field, both dependent branches, a stored `$` result, a lookup cell and a table row's fields.
func emberCases(t *testing.T) []emberCase {
	t.Helper()
	field := func(i int, v value.Value) func(c *core, forest, levels *value.Record) {
		return func(_ *core, _, levels *value.Record) { levels.Fields[i] = v }
	}
	strs := func(ss ...string) value.Value {
		l := &value.List{}
		for _, s := range ss {
			l.Elems = append(l.Elems, &value.Str{V: s})
		}
		return l
	}
	return []emberCase{
		{"ok", "", nil},
		{"field-hi", "value", field(0, &value.Int{V: 10})},
		{"field-lo", "value", field(0, &value.Int{V: -1})},
		{"field-in", "", field(0, &value.Int{V: 0})},
		{"labels-count", "elementCount", field(2, strs("a", "b", "c"))},
		{"labels-elem", "byteLength", field(2, strs("abcde"))},
		{"band-elem", "value", func(_ *core, forest, _ *value.Record) {
			forest.Fields[1].(*value.List).Elems[0].(*value.Record).Fields[0] = &value.Int{V: 20}
		}},
		{"named-value", "value", func(_ *core, forest, _ *value.Record) {
			forest.Fields[2].(*value.Map).Vals[0].(*value.Record).Fields[0] = &value.Int{V: 40}
		}},
		{"case-hi", "value", func(_ *core, forest, _ *value.Record) {
			forest.Fields[3].(*value.Record).Fields[0] = &value.Int{V: 300}
		}},
		{"case-lo", "value", func(_ *core, forest, _ *value.Record) { forest.Fields[3].(*value.Record).Fields[0] = &value.Int{V: -1} }},
		{"branch-str", "byteLength", func(_ *core, forest, _ *value.Record) { forest.Fields[5] = &value.Str{V: "w"} }},
		{"cell-hi", "value", func(c *core, _, levels *value.Record) {
			emberInstance(t, c.scaled, levels).Table.Cells[1] = &value.Int{V: 80}
		}},
		{"stored-hi", "value", func(c *core, _, levels *value.Record) { emberInstance(t, c.width, levels).Result = &value.Int{V: 40} }},
		{"marker-heal", "value", func(_ *core, forest, _ *value.Record) {
			forest.Fields[6].(*value.Table).Entries[0].Fields[1] = &value.Int{V: 50}
		}},
		{"marker-code", "byteLength", func(_ *core, forest, _ *value.Record) {
			forest.Fields[6].(*value.Table).Entries[0].Fields[0] = &value.Str{V: "gggg"}
		}},
	}
}

// CODEGEN.md §2.8, §5.15, BINARY.md §6.3: world's readers of core's classes refuse a value outside its refinement at every position they read, as binwire does (the readers are generated from the refined packages, each file is encoded from the unrefined tree: no refinement changes a $schema).
func TestGoRangeForeignReadersRun(t *testing.T) {
	t.Parallel()
	ranged := emberRanged()
	world := ranged[1]
	zones := world.Values[0]
	var cases []dataCase
	for _, c := range emberCases(t) {
		file := emberFile(t, "zones", func(core *core, w *ir.Package) {
			if c.edit != nil {
				forest, levels := emberForest(w)
				c.edit(core, forest, levels)
			}
		})
		cases = append(cases, dataCase{c.name, "zones", file.file, c.variant})
	}
	data := badCasesOf(t, func(string) binValue { return binValue{p: world, v: zones} }, emberHeld, cases)
	runData(t, withCases(t, generateData(t, ranged...)), emberWorld, "testdata/smoke/range_ember_test.go", data)
}
