package cgen_test

import (
	"crypto/sha256"
	"encoding/hex"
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

// CODEGEN.md §8a.3 CS-05, §8a.11 CT-10, DECISIONS 764: under header: stable, optional record, variant and list values, recursive ones too, flipped from present to none leave the header byte-identical, their acquisition being defined in .gen.c.
func TestStableOptionalAcquisition(t *testing.T) {
	present := packageNamed(t, analyzed(t, "testdata/optrec", map[string]string{"out": t.TempDir()}, true), "optrec")
	none := packageNamed(t, analyzed(t, "testdata/optrec", map[string]string{"out": t.TempDir()}, true), "optrec")
	flipped := 0
	for _, v := range none.Values {
		if slices.Contains([]string{"x", "xs", "s", "node", "tree"}, v.Name) {
			v.V = &value.None{T: v.V.Type()}
			flipped++
		}
	}
	if flipped != 5 {
		t.Fatalf("%d values flipped, want 5", flipped)
	}
	a, b := genWith(t, present, ir.CHeaderStable), genWith(t, none, ir.CHeaderStable)
	if fileOf(t, a, ".gen.h") != fileOf(t, b, ".gen.h") {
		t.Error("the stable header changed when optional values became none")
	}
	if fileOf(t, a, ".gen.c") == fileOf(t, b, ".gen.c") {
		t.Error("the .gen.c did not change when optional values became none")
	}
	if n := strings.Count(fileOf(t, a, ".gen.h"), "NULL when the value is none"); n != len(present.Values)+len(present.Fns) {
		t.Errorf("%d docs say their acquisition may be NULL, want %d", n, len(present.Values)+len(present.Fns))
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

var (
	anyStamp    = regexp.MustCompile(`_L[0-9a-f]{16}`)
	typedefName = regexp.MustCompile(`\}\s*(\w+);|typedef [^;{}]*\s(\w+);`)
)

// CODEGEN.md §8a.3 CS-04 rule 2: a value's stamp hashes the type blocks it names in declaration order (DECISIONS 750).
func TestValueStampDeclarationOrder(t *testing.T) {
	p := bakedOf(t, "basic")
	pl := ir.PlanCNames(p, cEmit(p))
	header := fileOf(t, genWith(t, p, ir.CHeaderInline), ".gen.h")
	var value string
	var named []string
	for _, chunk := range strings.Split(header, "\n\n") {
		if strings.Contains(chunk, "typedef struct basic_Items {") {
			value = chunk
		}
	}
	rank := declRanks(p, pl)
	for _, chunk := range strings.Split(header, "\n\n") {
		if ownerRank(chunk, rank) >= 0 && slices.ContainsFunc(typedefNames(chunk), func(n string) bool {
			return regexp.MustCompile(`\b` + n + `\b`).MatchString(value)
		}) {
			named = append(named, chunk)
		}
	}
	emitted := slices.Clone(named)
	slices.SortStableFunc(named, func(a, b string) int { return ownerRank(a, rank) - ownerRank(b, rank) })
	stamp := regexp.MustCompile(`basic_d_Items_L([0-9a-f]{16})`).FindStringSubmatch(value)[1]
	if got := blockStamp(value, named); got != stamp {
		t.Errorf("items' stamp %s, its blocks in declaration order hash %s", stamp, got)
	}
	if slices.Equal(emitted, named) || blockStamp(value, emitted) == stamp {
		t.Error("the fixture does not tell declaration order from emission order")
	}
}

func typedefNames(chunk string) []string {
	var out []string
	for _, m := range typedefName.FindAllStringSubmatch(chunk, -1) {
		out = append(out, m[1]+m[2])
	}
	return out
}

// declRanks are each type block's owner by its declaration's source position, types and tables together, a kind or
// branch enum before its type's view (DECISIONS 751 (3), 752 (2)).
func declRanks(p *ir.Package, pl *ir.CNamePlan) map[string]int {
	rank := map[string]int{}
	for _, ty := range p.Types {
		switch x := ty.(type) {
		case *ir.Enum:
			rank[pl.EnumName(x)] = 2 * x.Order
		case *ir.Variant:
			rank[pl.KindName(x)], rank[pl.ViewName(x)] = 2*x.Order, 2*x.Order+1
		case *ir.Dependent:
			rank[pl.BranchName(x)], rank[pl.ViewName(x)] = 2*x.Order, 2*x.Order+1
		case *ir.Record:
			rank[pl.ViewName(x)] = 2*x.Order + 1
		}
	}
	for _, v := range p.Values {
		if v.Type.Kind == types.Table {
			rank[pl.IDName(v.Type.Elem.Named.(*ir.Record))] = 2 * v.Order
		}
	}
	return rank
}

// ownerRank is the rank of the last type name a block declares (a variant view block declares its case views first).
func ownerRank(chunk string, rank map[string]int) int {
	best := -1
	for _, n := range typedefNames(chunk) {
		if r, ok := rank[n]; ok {
			best = r
		}
	}
	return best
}

// blockStamp is CS-04's hash of a value block and type blocks: every stamp sixteen zeros, comment lines removed.
func blockStamp(value string, blocks []string) string {
	text := value + "\n"
	for _, b := range blocks {
		text += b + "\n"
	}
	var kept []string
	in := false
	for _, l := range strings.Split(anyStamp.ReplaceAllString(text, "_L0000000000000000"), "\n") {
		s := strings.TrimSpace(l)
		opens := strings.HasPrefix(s, "/*")
		if !in && !opens && !strings.HasPrefix(s, "//") {
			kept = append(kept, l)
		}
		in = (in || opens) && !strings.HasSuffix(s, "*/")
	}
	sum := sha256.Sum256([]byte(strings.Join(kept, "\n")))
	return hex.EncodeToString(sum[:])[:16]
}
