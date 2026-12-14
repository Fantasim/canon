package gogen_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// emberHeld is game.core's baked table statuses, whose closed id a Go reader of game.world holds (BINARY.md §6.3); core's keyed list ranks is no table.
var emberHeld = binwire.Held{"game.core.statuses": {"open": true, "closed": true}}

// emberOwners is emberHeld with core's keyed list ranks, which core's hooks resolve refs into, so a reader refuses a key it lacks (CODEGEN.md §2.8, §5.9).
var emberOwners = binwire.Held{"game.core.statuses": emberHeld["game.core.statuses"], "game.core.ranks": {"r1": true, "r2": true}}

// emberFile is game.world's value name in data mode, its tree built (emberfall) and changed by edit, then encoded.
func emberFile(t *testing.T, name string, edit func(c *core, w *ir.Package)) binValue {
	t.Helper()
	c, w := emberfall(ir.ModeData)
	if edit != nil {
		edit(c, w)
	}
	return encodeValue(t, w, name)
}

// emberForest is the zone forest of w's zones, and its levels.
func emberForest(w *ir.Package) (*value.Record, *value.Record) {
	forest := w.Values[0].V.(*value.Table).Entries[0]
	return forest, forest.Fields[0].(*value.Record)
}

// emberData is the data game.world's data run tests read: the three values as built, and the refusals of a key core's hook would resolve to no entry, of a cell of a lookup or a stored fn, of a case no variant has (CODEGEN.md §2.8, §5.14; BINARY.md §6.3).
func emberData(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string]binValue{"zones": emberFile(t, "zones", nil), "bands": emberFile(t, "bands", nil), "start": emberFile(t, "start", nil)}
	str := func(value, label, s string) []byte {
		bv := files[value]
		return sealed(bv.file, replaceAt(bv.itemAt(t, label)+1, s))
	}
	data := badCasesOf(t, func(name string) binValue { return files[name] }, emberHeld, []dataCase{
		{"status", "start", str("start", "start.status", "nope"), "unknownValue"},
		{"rank", "start", str("start", "start.rank", "zz"), ownerVariant},
		{"alts", "start", str("start", "start.alts[1]", "zz"), ownerVariant},
		{"rankcell", "start", str("start", "start.$rankFor[1]", "zz"), ownerVariant},
		{"statuscell", "start", str("start", "start.$statusFor[0]", "nope"), "unknownValue"},
		{"ranksfor", "start", str("start", "start.$ranksFor[0][1]", "zz"), ownerVariant},
		{"boost", "start", str("start", "start.boosts[0].rank", "zz"), ownerVariant},
		{"mark", "start", str("start", "start.marks[0]", "nope"), "unknownValue"},
		{"rankat", "zones", str("zones", "zones[0].reward.$rankAt[1]", "zz"), ownerVariant},
		{"reward", "zones", sealed(files["zones"].file, setByte(files["zones"].itemAt(t, "zones[0].reward"), 9)), "case"},
	})
	files["zones"], files["start"] = emberFile(t, "zones", emberSmoke), emberFile(t, "start", emberSmoke)
	for name, bv := range files { //canon:unordered each file alone
		data["good/"+name+".cbin"] = bv.file
	}
	return data
}

// emberSmoke gives the good files what the data smoke test reads beyond the baked literals: a present hint and two labels at the start, a hinted band, a labelled named band and a ranked coins reward in the forest, so that an optional String, a list and an optional ref of core's classes are read present.
func emberSmoke(_ *core, w *ir.Package) {
	start := w.Values[2].V.(*value.Record)
	start.Fields[2] = &value.List{Elems: []value.Value{&value.Str{V: "a"}, &value.Str{V: "b"}}}
	start.Fields[5] = &value.Str{V: "go"}
	forest, _ := emberForest(w)
	forest.Fields[1].(*value.List).Elems[0].(*value.Record).Fields[5] = &value.Str{V: "low"}
	forest.Fields[2].(*value.Map).Vals[0].(*value.Record).Fields[2] = &value.List{Elems: []value.Value{&value.Str{V: "n"}}}
	forest.Fields[3].(*value.Record).Fields[1] = &value.Ref{Key: value.Key{S: "r1"}}
}
