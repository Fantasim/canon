package cgen_test

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// handEnum is an enum of package hand, its members named and wired as given, in that order.
func handEnum(name string, members ...string) *ir.Enum {
	e := &ir.Enum{Pkg: "hand", Name: name}
	for i, m := range members {
		e.Members = append(e.Members, &ir.EnumMember{Name: m, Wire: m, Index: i})
	}
	return e
}

func handFiles(t *testing.T, types ...ir.Type) []ir.File {
	t.Helper()
	files, err := cgen.Generate(&ir.Package{Name: "hand", Dir: "hand", Types: types}, handEmit(ir.ModeTypes))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

var stampPattern = regexp.MustCompile(`hand_d_([A-Za-z]+)_L([0-9a-f]{16})`)

// stamps are each type's stamp in a generated header.
func stamps(t *testing.T, files []ir.File) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, m := range stampPattern.FindAllStringSubmatch(fileOf(t, files, ".gen.h"), -1) {
		out[m[1]] = m[2]
	}
	return out
}

// CODEGEN.md §8a.3 CS-04 rules 1 and 3, DECISIONS 748 (1): every enum has a type stamp object, defined in .gen.c, and its helpers are declared under stamped names behind wrappers; a stamp is the hash of its block with comment lines removed, so a doc edit moves none, and a reordered member moves its type's stamp alone.
func TestTypeStamps(t *testing.T) {
	a, b := handEnum("E", "a", "b"), handEnum("F", "x", "y")
	base := handFiles(t, a, b)
	got := stamps(t, base)
	if got["E"] == "" || got["F"] == "" || got["E"] == got["F"] {
		t.Fatalf("stamps %v", got)
	}
	src := fileOf(t, base, ".gen.c")
	for _, w := range []string{"const unsigned char hand_d_E_L" + got["E"] + " = 0;", "canon_str hand_d_E_ToName_L" + got["E"] + "(hand_E v) {"} {
		if !strings.Contains(src, w) {
			t.Errorf(".gen.c holds no %q", w)
		}
	}
	if h := fileOf(t, base, ".gen.h"); !strings.Contains(h, "static inline canon_str hand_E_"+cruntime.CToName+"(hand_E v) { return hand_d_E_ToName_L"+got["E"]+"(v); }") {
		t.Error("ToName has no wrapper of its stamped name")
	}
	docs := handEnum("E", "a", "b")
	docs.Doc, docs.Members[0].Doc = "A documented enum.", "A documented member."
	if s := stamps(t, handFiles(t, docs, b)); s["E"] != got["E"] || s["F"] != got["F"] {
		t.Errorf("a doc edit moved a stamp: %v, then %v", got, s)
	}
	block := handEnum("E", "a", "b")
	block.Doc = "A doc in a block comment \\\nthat ends */ inside."
	if s := stamps(t, handFiles(t, block, b)); s["E"] != got["E"] {
		t.Errorf("a block-comment doc moved E's stamp: %v, then %v", got, s)
	}
	if !retireStampsHold(t) {
		t.Error("retiring a member moved a stamp no header count reads, or adding the first retired member did not")
	}
	if s := stamps(t, handFiles(t, handEnum("E", "b", "a"), b)); s["E"] == got["E"] || s["F"] != got["F"] {
		t.Errorf("reordering E's members: %v, then %v", got, s)
	}
}

// CODEGEN.md §8a.3 CS-04 rule 3, §8a.11 CT-10, CT-17: a consumer compiled against a header of E {a, b} and linked with the data object of E {b, a} fails with undefined symbols, as it links with its own object; a consumer that only names an enumerator references nothing and links with either (the documented exception).
func TestStaleHeaderFailsToLink(t *testing.T) {
	old, rebuilt := handFiles(t, handEnum("E", "a", "b")), handFiles(t, handEnum("E", "b", "a"))
	sources := map[string]string{
		"consumer.c":  driver(t, "stale_consumer.c", "hand.gen.h", "hand_E_"+cruntime.CToName, "hand_E_a"),
		"enum_only.c": driver(t, "enum_only.c", "hand.gen.h", "hand_E_b"),
	}
	oldDir, newDir := writeFiles(t, old, sources), writeFiles(t, rebuilt, nil)
	row := hostedC99(t)[0]
	oldObj, newObj := cc.Object(t, oldDir, row, "hand.gen.c"), cc.Object(t, newDir, row, "hand.gen.c")
	consumer, enumOnly := cc.Object(t, oldDir, row, "consumer.c"), cc.Object(t, oldDir, row, "enum_only.c")
	link := func(objs ...string) (string, error) {
		out, err := exec.Command(row.Compiler, append(objs, "-o", filepath.Join(t.TempDir(), "prog"))...).CombinedOutput()
		return string(out), err
	}
	if out, err := link(consumer, oldObj); err != nil {
		t.Fatalf("the consumer does not link with its own object: %v\n%s", err, out)
	}
	out, err := link(consumer, newObj)
	if err == nil || !strings.Contains(out, "hand_d_E_ToName_L"+stamps(t, old)["E"]) {
		t.Errorf("a stale header linked, or failed for another reason: %v\n%s", err, out)
	}
	for _, obj := range []string{oldObj, newObj} {
		if out, err := link(enumOnly, obj); err != nil {
			t.Errorf("an enumerator-only consumer does not link: %v\n%s", err, out)
		}
	}
	if slices.Equal([]byte(fileOf(t, old, ".gen.h")), []byte(fileOf(t, rebuilt, ".gen.h"))) {
		t.Error("the rebuilt header did not change")
	}
}

// retireStampsHold reports DECISIONS 748 (1)'s rule: moving which member is retired, the live count unchanged, moves no stamp (every helper reading retired bits is in .gen.c), while retiring a first member, which adds the live count to the header, moves it.
func retireStampsHold(t *testing.T) bool {
	t.Helper()
	retired := func(i int) *ir.Enum {
		e := handEnum("E", "a", "b", "c")
		if i >= 0 {
			e.Members[i].Retired = true
		}
		return e
	}
	none, first, second := stamps(t, handFiles(t, retired(-1))), stamps(t, handFiles(t, retired(0))), stamps(t, handFiles(t, retired(1)))
	return first["E"] == second["E"] && none["E"] != first["E"]
}
