package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

// valueOf finds a value of the built packages.
func valueOf(pkgs []*ir.Package, pkg, name string) *ir.Value {
	for _, p := range pkgs {
		for _, v := range p.Values {
			if p.Name == pkg && v.Name == name {
				return v
			}
		}
	}
	return nil
}

// schemaFixtures are the sources of vectors 6, 9, 11 and 12 the examples do not hold, and the values of the coded tables vectors 4, 10, 11 and 12 reach (the world decodes values, it does not evaluate them).
var schemaFixtures = []string{"testdata/schemas/flow.txtar", "testdata/schemas/fpdemo.txtar", "testdata/schemas/ids.txtar", "testdata/schemas/coded_values.txtar"}

// FINGERPRINT.md §7 (DECISIONS 621): stage E's Value.Schema of each vector's value, built from its checked source (types converted, `$` fns classified, `$fns` for the json emit's first value, a coded table's IDSet from its value), the twelve canon-fp v2 identifiers.
func TestSchemasOfTheVectors(t *testing.T) {
	w := newWorld(t)
	w.examples(t, "teamboard", "sovcommon", "pipeline", "resource", "balance", "game")
	for _, name := range schemaFixtures {
		cases, err := golden.Load(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range cases[0].Archive.Files {
			w.add(t, f.Name, f.Data)
		}
	}
	pkgs := w.build(t)
	vectors := []struct{ pkg, value, want string }{
		{"pipeline", "potions", "pipeline.Potion@4a455977"},
		{"teamboard", "statuses", "teamboard.Status@a6f7545a"},
		{"resource.events", "eventConfig", "resource.events.EventConfig@3d726fd6"},
		{"resource.heistia", "heistia", "resource.heistia.HeistiaConfig@49408e82"},
		{"balance.parity", "plan", "balance.parity.Plan@223ee7f9"},
		{"fpdemo", "skills", "fpdemo.Skill@d2d373e5"},
		{"teamboard", "deck", "teamboard.Deck@76c0f00f"},
		{"teamboard", "assigneeMinRole", "sovcommon.roles.Role@0866d8d5"},
		{"flow", "statuses", "flow.Status@ef8c2811"},
		{"resource.adventurequest", "adventureQuests", "resource.adventurequest.AdventureQuestConfig@8ae63d5d"},
		{"features.ids", "badges", "features.ids.Badge@df51d334"},
		{"features.ids", "rewards", "features.ids.Reward@798c3e66"},
	}
	for i, c := range vectors {
		v := valueOf(pkgs, c.pkg, c.value)
		switch {
		case v == nil:
			t.Errorf("vector %d: no value %s.%s", i+1, c.pkg, c.value)
		case v.Schema != c.want:
			text, err := ir.Fingerprint(&v.Type, nil)
			t.Errorf("vector %d: Schema %q, want %q\n%s%v", i+1, v.Schema, c.want, text, err)
		}
	}
}
