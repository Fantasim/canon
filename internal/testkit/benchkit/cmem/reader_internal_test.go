//go:build linux

package cmem

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// readerPlants are regressions of the reader's text CM-07 and CBR-13 refuse, each with the problem that must name it.
var readerPlants = []struct{ name, text, want string }{
	{"a mutable static", "static int canon_planted;\nint *canon_planted_at(void);\nint *canon_planted_at(void) { return &canon_planted; }\n",
		"data sections [.bss"},
	{"a table of pointers", "extern const char *const canon_planted[2];\nconst char *const canon_planted[2] = {\"a\", \"b\"};\n",
		"relocations against data"},
	{"an undefined call", "void canon_planted_call(void);\nvoid canon_planted(void);\nvoid canon_planted(void) { canon_planted_call(); }\n",
		"undefined canon_planted_call"},
}

// PlantedReader shows CM-07 and CBR-13 failing on each of readerPlants on both targets, and passing without them; make
// bench-c-mem runs it, TestBenchCMem its caller.
func PlantedReader(t *testing.T) {
	cc.Find(t)
	p, e := cmemFixture(t, cmemDataEmit)
	for _, plant := range readerPlants {
		dir := writeGenerated(t, p, e)
		objects := readerObjects(t, dir)
		reader := objects[slices.Index(cm07Objects, cm07Reader)]
		at := filepath.Join(dir, reader.source)
		text, err := os.ReadFile(at)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, append(text, plant.text...), cmemFilePerm); err != nil {
			t.Fatal(err)
		}
		for _, target := range cmemTargets(t) {
			_, problems, _ := readerProblems(t, dir, target, reader)
			got := strings.Join(problems, "; ")
			if !strings.Contains(got, plant.want) {
				t.Errorf("CM-07 %s, %s: %q does not name %q", target.name, plant.name, got, plant.want)
			}
			t.Logf("planted %s, %s: %s", plant.name, target.name, got)
		}
	}
}

// IMPLEMENTATION-PLAN.md §7.6 CM-07: a section's figure past 1.25 times its recorded one, or missing or zero, fails.
func TestSizeProblems(t *testing.T) {
	at := func(id string, n uint64) map[string]uint64 {
		got := maps.Clone(cm07Recorded)
		got[id] = n
		return got
	}
	id := figureID(cm07Reader, cmemTargetNames[0], textSection)
	constants := figureID(cm07Reader, cmemTargetNames[0], rodataSection)
	doubled := 2 * cm07Recorded[id]
	if float64(doubled+cm07Recorded[constants]) > float64(cm07Recorded[id]+cm07Recorded[constants])*cm07Bound {
		t.Fatal("the doubled code is past the bound of the sum too: the case shows nothing")
	}
	bound := uint64(float64(cm07Recorded[id]) * cm07Bound)
	for name, c := range map[string]struct {
		got  map[string]uint64
		want string
	}{
		"recorded":   {at(id, cm07Recorded[id]), ""},
		"at bound":   {at(id, bound), ""},
		"past bound": {at(id, bound+1), "are past"},
		"code twice": {at(id, doubled), id + ":"},
		"zero":       {at(id, 0), id + ": not measured"},
		"nothing":    {nil, id + ": not measured"},
	} {
		got := strings.Join(sizeProblems(c.got), "; ")
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if n := len(sizeProblems(nil)); n != len(cm07Objects)*len(cmemTargetNames)*len(cm07Sections) {
		t.Errorf("an empty run has %d problems", n)
	}
}
