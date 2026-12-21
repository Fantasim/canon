package cgen_test

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// freshBasic is the basic fixture analyzed anew, so a test may edit its IR.
func freshBasic(t *testing.T) *ir.Package {
	t.Helper()
	for _, p := range analyzed(t, bakedDir, map[string]string{"out": t.TempDir()}, true) {
		if p.Name == "basic" {
			return p
		}
	}
	t.Fatal("no basic fixture")
	return nil
}

func genWith(t *testing.T, p *ir.Package, header ir.CHeader) []ir.File {
	t.Helper()
	e := *cEmit(p)
	e.CHeader = header
	files, err := cgen.Generate(p, &e)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// valueStamp is value V's stamp in a header: its stamp object's hash (CS-04).
func valueStamp(t *testing.T, files []ir.File, container string) string {
	t.Helper()
	m := regexp.MustCompile("basic_d_" + container + "_L([0-9a-f]{16})").FindStringSubmatch(fileOf(t, files, ".gen.h"))
	if m == nil {
		t.Fatalf("no stamp object of %s", container)
	}
	return m[1]
}

// setInts sets the elements of int list value name.
func setInts(t *testing.T, p *ir.Package, name string, xs ...int64) {
	t.Helper()
	for _, v := range p.Values {
		if v.Name == name {
			l := *v.V.(*value.List)
			l.Elems = nil
			for _, x := range xs {
				l.Elems = append(l.Elems, &value.Int{V: x, T: types.IntType})
			}
			v.V = &l
			return
		}
	}
	t.Fatalf("no value %s", name)
}

// link links objs into a program, giving its error and output.
func link(t *testing.T, row cc.Row, objs ...string) (string, error) {
	t.Helper()
	out, err := exec.Command(row.Compiler, append(objs, "-o", filepath.Join(t.TempDir(), "prog"))...).CombinedOutput()
	return string(out), err
}

// CODEGEN.md §8a.11 CT-10, CT-17: an edit of a value's data or of a type it names fails a stale consumer's link.
func TestValueStampLinks(t *testing.T) {
	row := hostedC99(t)[0]
	old, widened, enumAdded := freshBasic(t), freshBasic(t), freshBasic(t)
	setInts(t, widened, "primes", 2, 3, 5, 7, 1<<40)
	for _, ty := range enumAdded.Types {
		if e, ok := ty.(*ir.Enum); ok && e.Name == "Rarity" {
			e.Members = append(e.Members, &ir.EnumMember{Name: "mythic", Wire: "mythic", Index: len(e.Members)})
		}
	}
	oldFiles, wideFiles, enumFiles := genWith(t, old, ir.CHeaderInline), genWith(t, widened, ir.CHeaderInline), genWith(t, enumAdded, ir.CHeaderInline)
	if valueStamp(t, oldFiles, "Primes") == valueStamp(t, wideFiles, "Primes") {
		t.Error("widening primes' codes kept its stamp")
	}
	if valueStamp(t, oldFiles, "Primes") != valueStamp(t, enumFiles, "Primes") || valueStamp(t, oldFiles, "Costs") == valueStamp(t, enumFiles, "Costs") {
		t.Error("an added Rarity member should move costs' stamp and not primes'")
	}
	consumer := driver(t, "value_consumer.c", "basic.gen.h")
	oldDir := writeFiles(t, oldFiles, map[string]string{"consumer.c": consumer})
	oldObj, use := cc.Object(t, oldDir, row, "basic.gen.c"), cc.Object(t, oldDir, row, "consumer.c")
	if out, err := link(t, row, use, oldObj); err != nil {
		t.Fatalf("the consumer does not link with its own object: %v\n%s", err, out)
	}
	for _, c := range []struct {
		name  string
		files []ir.File
	}{{"Primes", wideFiles}, {"Costs", enumFiles}} {
		obj := cc.Object(t, writeFiles(t, c.files, nil), row, "basic.gen.c")
		out, err := link(t, row, use, obj)
		if err == nil || !strings.Contains(out, "basic_d_"+c.name+"_L"+valueStamp(t, oldFiles, c.name)) {
			t.Errorf("a stale header of %s linked, or failed for another reason: %v\n%s", c.name, err, out)
		}
	}
}

// CODEGEN.md §8a.3 CS-05, §8a.11 CT-10: data edits that keep every entry leave the stable and the inline header alike.
func TestHeaderSurvivesDataEdits(t *testing.T) {
	for _, header := range []ir.CHeader{ir.CHeaderStable, ir.CHeaderInline} {
		old, edited := freshBasic(t), freshBasic(t)
		for _, v := range edited.Values {
			if v.Name == "motto" {
				v.V = &value.Str{V: "forust", T: types.StringType} // same length and place in byte order: no other string moves
			}
		}
		if header == ir.CHeaderStable {
			setInts(t, edited, "primes", 2, 3, 5, 7, 1<<40)
		}
		a, b := fileOf(t, genWith(t, old, header), ".gen.h"), fileOf(t, genWith(t, edited, header), ".gen.h")
		if a != b {
			t.Errorf("%s: the header changed under an edit that keeps every entry", headerNames[header])
		}
	}
}

// CODEGEN.md §8a.3 CS-06, §8a.11 CT-15: another position's row handle does not compile, in C and C++.
func TestPositionTypes(t *testing.T) {
	p := bakedOf(t, "basic")
	files := genWith(t, p, ir.CHeaderInline)
	sources := map[string]string{}
	for _, wrong := range []bool{false, true} {
		row := "basic_Items_GetPrice(v, r)"
		if wrong {
			row = "r"
		}
		name := map[bool]string{false: "right", true: "wrong"}[wrong]
		sources[name+".c"] = driver(t, "position_use.c", "basic.gen.h", row)
		sources[name+".cpp"] = sources[name+".c"]
	}
	dir := writeFiles(t, files, sources)
	rows := slices.Concat(hostedC99(t), cc.CXXRows(t))
	for _, row := range rows {
		ext := ".c"
		if strings.Contains(row.Compiler, "++") {
			ext = ".cpp"
		}
		cc.Object(t, dir, row, "right"+ext)
		args := slices.Concat(row.Flags, []string{"-c", "-o", filepath.Join(t.TempDir(), "w.o"), "wrong" + ext})
		cmd := exec.Command(row.Compiler, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Errorf("%s compiled a handle of another position:\n%s", row.Name, out)
		}
	}
}

// bakedOf is the baked fixture package name.
func bakedOf(t *testing.T, name string) *ir.Package {
	t.Helper()
	for _, p := range bakedPackages(t) {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no baked fixture %s", name)
	return nil
}
