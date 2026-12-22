package clayout_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

// wantGraphs are the recursive classes and cuts of every example and fixture package that has one.
var wantGraphs = []struct {
	pkg     string
	classes string
}{
	{"features.binary", "features.binary.Node [kids]"},
	{"features.c", "features.c.Node [next kids]; features.c.Shape []; features.c.Shape.forest [kids]; features.c.A [b]; features.c.B [a]"},
	{"r", strings.Join(wantClasses, "; ")},
}

// CODEGEN.md §8a.2 CL-02: the class graph (ir's copy, owed 10) pins its classes; no by-value cycle, as C++'s rules.
func TestClassGraph(t *testing.T) {
	pkgs := slices.Concat(exampleIR(t), fixtureIR(t, recursiveDir), fixtureIR(t, dependentDir))
	var got []string
	for _, p := range pkgs {
		if c := clayout.ByValueCycle(p); c != "" {
			t.Errorf("%s: %s is on a by-value cycle", p.Name, c)
		}
		lay, err := clayout.Layout(p)
		if err != nil {
			continue
		}
		var classes []string
		for _, c := range lay.Classes {
			classes = append(classes, fmt.Sprintf("%s %v", c.Name, c.Cuts))
		}
		if len(classes) > 0 {
			got = append(got, p.Name+": "+strings.Join(classes, "; "))
		}
	}
	var want []string
	for _, w := range wantGraphs {
		want = append(want, w.pkg+": "+w.classes)
	}
	if !slices.Equal(got, want) {
		t.Errorf("class graphs:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
