package ir_test

import (
	"testing"
)

// datalinkPlaces is a package of one keyed-list value, which data mode emits; its emits follow.
const datalinkPlaces = `package a

/// A place.
record Place {
  /// Its key.
  id: String
}

/// Every place.
`

// TestDataLinkBinOnly is WIRE.md §8.6 (DECISIONS 611): every value a data-mode code emit selects, and each @reload value, is written by the package's emit bin, which needs no emit json beside it: E8153 judges emit bin alone, so these packages have no finding.
func TestDataLinkBinOnly(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"data-mode go emit", "let places: [Place] keyed by id = [{ id: \"home\" }]\n\n" +
			"emit go { out: \"@features/a\", package: \"a\", mode: data }\nemit bin { out: \"out/\" }\n"},
		{"@reload value of a data-mode go emit", "@reload let places: [Place] keyed by id = [{ id: \"home\" }]\n\n" +
			"emit go { out: \"@features/a\", package: \"a\", mode: data }\nemit bin { out: \"out/\", values: [places] }\n"},
		{"@reload value, emit bin copies", "@reload let places: [Place] keyed by id = [{ id: \"home\" }]\n\n" +
			"emit bin { out: [\"@features/a/\", \"@sovcommon/a/\"] }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, "a/a.canon", []byte(datalinkPlaces+tc.src))
			w.calls = w.fixtureCalls
			w.build(t)
			out := w.findings(t)
			if got := reFindingCode.FindAllString(out, -1); len(got) > 0 {
				t.Errorf("findings %v, want none:\n%s", got, out)
			}
		})
	}
}
