package jsongen_test

import (
	"slices"
	"testing"

	jsongen "github.com/fantasim/canonlang/internal/gen/json"
	"github.com/fantasim/canonlang/internal/ir"
)

// WIRE.md §8.6, DECISIONS 611: the data-mode link is E8153 on emit bin, ir's alone, so an emit json beside a data-mode emit or an @reload value it does not write generates its own values; each teamboard emit lists `intents`, the `$fns` carrier whose Schema covers the fns, first (WIRE.md §5.11).
func TestJSONNoDataLink(t *testing.T) {
	cases := []struct {
		name  string
		p     func() *ir.Package
		setup func(p *ir.Package) *ir.Emit
		want  []string
	}{
		{"@reload value in file mode under another name", pipeline, func(p *ir.Package) *ir.Emit {
			p.Emits[0].FileName = "items.json"
			return p.Emits[0]
		}, []string{"items.json"}},
		{"@reload value not selected", teamboard, func(p *ir.Package) *ir.Emit {
			p.Values[5].Reload = true
			return jsonEmit("data", "intents", "deck")
		}, []string{"intents.json", "deck.json"}},
		{"data-mode go emit of every value", teamboard, func(p *ir.Package) *ir.Emit {
			p.Emits[0].Mode = ir.ModeData
			return jsonEmit("data", "intents", "statuses")
		}, []string{"intents.json", "statuses.json"}},
		{"data-mode ts emit of a value not selected", teamboard, func(p *ir.Package) *ir.Emit {
			p.Emits[1].Mode, p.Emits[1].Values = ir.ModeData, []string{"areas"}
			return jsonEmit("data", "intents", "statuses")
		}, []string{"intents.json", "statuses.json"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := c.p()
			e := c.setup(p)
			files, err := jsongen.Generate(p, e)
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			var got []string
			for _, f := range files {
				got = append(got, f.Path)
			}
			paths, err := jsongen.Paths(p, e)
			if !slices.Equal(got, c.want) || err != nil || !slices.Equal(paths, c.want) {
				t.Errorf("Generate wrote %v, Paths %v (%v); want %v", got, paths, err, c.want)
			}
		})
	}
}
