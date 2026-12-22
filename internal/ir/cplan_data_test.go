package ir_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const (
	cDataClean = "testdata/cdata/*.txtar" // programs with c data emits and no finding
	cDataNames = "names.txt"              // the names each c data emit's plan of a case declares
)

// cDeclaredLines are the names pl declares, one "scope name" a line, sorted; the runtime headers' identifiers left out of the program's scope, where the plan holds them fixed.
func cDeclaredLines(pl *ir.CNamePlan) []string {
	runtime := ir.CRuntimeNames()
	var lines []string
	for scope, names := range ir.CScopeNames(pl) { //canon:unordered sorted below
		for name := range names { //canon:unordered sorted below
			if scope != pl.Prefix() || !runtime[name] {
				lines = append(lines, scope+" "+name)
			}
		}
	}
	slices.Sort(lines)
	return lines
}

// cDataEmits are the c data emits of pkgs, each with its package and its plan.
func cDataEmits(pkgs []*ir.Package) []cDeck {
	var out []cDeck
	for _, p := range pkgs {
		for _, e := range p.Emits {
			if e.Target == ir.TargetC && e.Mode == ir.ModeData {
				out = append(out, cDeck{p, ir.PlanCNames(p, e)})
			}
		}
	}
	return out
}

// buildCData builds every package of case c, whose .json files give its coded tables' values, and requires no finding.
func buildCData(t *testing.T, c golden.Case) []*ir.Package {
	t.Helper()
	w := newWorld(t)
	for _, f := range c.Archive.Files {
		if f.Name != cDataNames {
			w.add(t, f.Name, f.Data)
		}
	}
	pkgs := w.build(t)
	if out := w.findings(t); reFindingCode.MatchString(out) {
		t.Fatalf("findings, want none:\n%s", out)
	}
	return pkgs
}

// CODEGEN.md §2.2, §3.3 CN-03 to CN-06, §3.5 CN-08, §5.9, §5.11, §8a.6 CS-23, §8a.9, §8a.12 (DECISIONS 721, 769 to 772): a c data emit of what C data reads passes stage E, and its plan declares names.txt, which -update rewrites and whose diff is read; no field getter, and no name of a value it does not write.
func TestCDataPlan(t *testing.T) {
	golden.Run(t, cDataClean, func(t *testing.T, c golden.Case) []byte {
		var b strings.Builder
		for _, d := range cDataEmits(buildCData(t, c)) {
			if got := d.pl.Problems(); len(got) > 0 {
				t.Errorf("%s: problems %+v, want none", d.p.Name, got)
			}
			fmt.Fprintf(&b, "%s\n  %s\n", d.p.Name, strings.Join(cDeclaredLines(d.pl), "\n  "))
		}
		return []byte(b.String())
	}, golden.Expected(cDataNames))
}

// cDataPlan is package a's c data emit of the clean case.
func cDataPlan(t *testing.T) cDeck {
	t.Helper()
	cases, err := golden.Load(cDataClean, golden.Expected(cDataNames))
	if err != nil {
		t.Fatal(err)
	}
	emits := cDataEmits(buildCData(t, cases[0]))
	i := slices.IndexFunc(emits, func(d cDeck) bool { return d.p.Name == "a" })
	if i < 0 {
		t.Fatal("a has no c data emit")
	}
	return emits[i]
}

// CODEGEN.md §3.3 CN-03, CN-05, CN-06, §5.11, §8a.12 CBR-01, CBR-14 (DECISIONS 769, 772): the names gen/c writes a data emit's opens, scratch sizes and snapshot under, each declared by the plan; the @reload values are the snapshot's, in declaration order, and a baked emit's plan of the same package holds none.
func TestCDataWords(t *testing.T) {
	d := cDataPlan(t)
	pl, cards, settings := d.pl, d.value("cards"), d.value("settings")
	declared := ir.CScopeNames(pl)
	for _, row := range []cPlanRow{
		{"CBR-01: a value's open", pl.Accessor(pl.RootPosition(cards), cruntime.COpen), "a_Cards_Open"},
		{"CBR-01, CBR-08: its scratch size", pl.Accessor(pl.RootPosition(cards), cruntime.CScratchSize), "a_Cards_ScratchSize"},
		{"§5.11: the snapshot", pl.Snapshot(), "a_Snapshot"},
		{"§5.11: its files", pl.SnapshotBytes(), "a_SnapshotBytes"},
		{"§5.11: its open", pl.Helper(pl.Snapshot(), cruntime.COpen), "a_Snapshot_Open"},
		{"§5.11: its scratch size", pl.Helper(pl.Snapshot(), cruntime.CScratchSize), "a_Snapshot_ScratchSize"},
		{"§5.11: a value's getter", pl.SnapshotGetter(settings), "a_Snapshot_Settings"},
	} {
		if row.got != row.want || !declared[pl.Prefix()][row.got] {
			t.Errorf("%s: %q (declared %v), want %q", row.rule, row.got, declared[pl.Prefix()][row.got], row.want)
		}
	}
	for _, row := range []cPlanRow{
		{"§5.11: a file's member", pl.SnapshotMember(settings), "settings"},
		{"§5.11: its length's", pl.SnapshotLen(settings), "settings_len"},
	} {
		if row.got != row.want || !declared[pl.SnapshotBytes()][row.got] {
			t.Errorf("%s: %q (declared %v), want %q", row.rule, row.got, declared[pl.SnapshotBytes()][row.got], row.want)
		}
	}
	var held []string
	for _, v := range pl.SnapshotValues() {
		held = append(held, v.Name)
	}
	if want := []string{"settings", "spots"}; !slices.Equal(held, want) {
		t.Errorf("the snapshot holds %v, want %v", held, want)
	}
	if got := ir.PlanCNames(d.p, &ir.Emit{Target: ir.TargetC, Mode: ir.ModeBaked, CPrefix: "a"}).SnapshotValues(); len(got) > 0 {
		t.Errorf("a baked emit's snapshot holds %d values, want none", len(got))
	}
}

// cScratchRow is a value of record Row, whose body is body, beside decls, and whether its reader takes a scratch.
type cScratchRow struct {
	name, body, decls string
	want              bool
}

// cManyMembers is an enum of n members.
func cManyMembers(name string, n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "/// Many.\nenum %s {\n", name)
	for i := range n {
		fmt.Fprintf(&b, "  /// M.\n  m%d\n", i)
	}
	return b.String() + "}\n"
}

// cBoundMembers is the most members of an enum whose repeated keys a bitset on the stack finds (CODEGEN.md §8a.12 CBR-08).
const cBoundMembers = 512

var cScratchRows = []cScratchRow{
	{name: "scalars, the value's own String key column", body: "n: Int"},
	{name: "a list of lists", body: "g: [[Int]]"},
	{name: "a list of records", body: "l: [Leaf]"},
	{name: "a map by an enum", body: "m: {Two: Int}"},
	{name: "a map by an enum of 512 members", body: "m: {Many: Int}", decls: cManyMembers("Many", cBoundMembers)},
	{name: "a map by an enum of 513 members", body: "m: {More: Int}", decls: cManyMembers("More", cBoundMembers+1), want: true},
	{name: "a map by String", body: "m: {String: Int}", want: true},
	{name: "a map by an integer", body: "m: {Int: Int}", want: true},
	{name: "a map by a literal union", body: "m: {Two | \"all\": Int}", want: true},
	{name: "a map by a ref into a table", body: "m: {ref leaves: Int}", want: true},
	{name: "a map by a ref into a coded table", body: "m: {ref coded: Int}", want: true},
	{name: "a map by a ref into a list keyed by an enum", body: "m: {ref twos: Int}"},
	{name: "a table field", body: "t: table Leaf", want: true},
	{name: "a list keyed by an enum", body: "k: [ByTwo] keyed by two"},
	{name: "a list keyed by an integer", body: "k: [Leaf] keyed by n", want: true},
	{name: "an optional map by String", body: "m: {String: Int}?", want: true},
	{name: "a list of maps by String", body: "l: [{String: Int}]", want: true},
	{name: "a map by String in a map by an enum", body: "m: {Two: {String: Int}}", want: true},
	{name: "a map by String two records down", body: "o: Outer", decls: "/// Outer.\nrecord Outer {\n  /// Inner.\n  inner: Inner\n}\n\n/// Inner.\nrecord Inner {\n  /// M.\n  m: {String: Int}\n}\n", want: true},
	{name: "a map by String in a case", body: "v: Shape", decls: "/// Shape.\nvariant Shape {\n  /// Box.\n  box {\n    /// M.\n    m: {String: Int}\n  }\n}\n", want: true},
	{name: "a recursive record", body: "r: Tree?", decls: "/// Tree.\nrecord Tree {\n  /// Kids.\n  kids: [Tree]\n}\n", want: true},
	{name: "another package's map by String", body: "f: far.Far", want: true},
	{name: "a stored result's map by String", body: "n: Int\n  /// M.\n  export fn m(self) -> {String: Int} { return {} }", want: true},
}

// CODEGEN.md §8a.12 CBR-08, CBR-15 (DECISIONS 771): a value takes a scratch when its rows reach a recursive class or a collection whose repeated keys are sorted, at any depth and in any package's class; a set of at most 512 enum members is a bitset on the stack, and the value's own key column takes none.
func TestTakesScratch(t *testing.T) {
	const shared = "package a\n\nimport far\n\n/// A leaf.\nrecord Leaf {\n  /// N.\n  n: Int\n}\n\n/// Two.\nenum Two { one, two }\n\n/// By two.\nrecord ByTwo {\n  /// Two.\n  two: Two\n}\n\n/// A coded row.\nrecord Coded {\n  /// Its code.\n  code: UInt8 @stable\n}\n\n" +
		"/// The leaves.\nlet leaves: table Leaf = {\n  x { n: 1 }\n}\n\n/// The twos.\nlet twos: [ByTwo] keyed by two = [{ two: one }]\n\n/// The coded rows.\nlet coded: stable table Coded = {\n  y { code: 1 }\n}\n\n" +
		"emit c { out: \"@features/a/c\", mode: data }\nemit bin { out: \"out/a/\" }\n\n"
	const far = "package far\n\n/// Far.\nrecord Far {\n  /// M.\n  m: {String: Int}\n}\n\nemit c { out: \"@features/far/c\" }\n"
	for _, row := range cScratchRows {
		t.Run(row.name, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, "far/far.canon", []byte(far))
			w.add(t, "a.coded.json", []byte(`{"y": {"code": 1}}`))
			w.add(t, "a/a.canon", []byte(shared+row.decls+"\n/// A row.\nrecord Row {\n  /// Its field.\n  "+row.body+"\n}\n\n/// The rows.\nlet rows: table Row = {}\n"))
			pkgs := w.build(t)
			if out := w.findings(t); reFindingCode.MatchString(out) {
				t.Fatalf("findings, want none:\n%s", out)
			}
			d := cDataEmits(pkgs)[0]
			if got := d.pl.TakesScratch(d.value("rows")); got != row.want {
				t.Errorf("takes a scratch %v, want %v", got, row.want)
			}
		})
	}
}
