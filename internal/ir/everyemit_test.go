package ir_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
)

// twoRoots is a project of two roots, srv and web, each mapped to a Go module: a package's emits of one code target each take their own (CODEGEN.md §2.1, DECISIONS 612).
const twoRoots = "project probe {\n  canon: \"0.2\"\n  roots {\n    srv: \"srv\"\n    web: \"web\"\n  }\n  go_module {\n    srv: \"example.com/srv\"\n    web: \"example.com/web\"\n  }\n}\n"

// ownerItems is a package whose record Thing holds a ref its own table resolves, emitted baked under srv and in data mode under web: its data loader writes no make hook for Thing (CODEGEN.md §2.8 Refs, §5.14).
const ownerItems = "package items\n\n/// A thing.\nrecord Thing {\n  /// Its label.\n  label: String\n  /// The next thing.\n  next: ref things?\n}\n\n" +
	"/// The things.\nlet things: table Thing = {\n  a { label: \"a\" }\n  b { label: \"b\", next: a }\n}\n\n" +
	"emit go { out: \"@srv/items\", mode: baked }\nemit go { out: \"@web/items\", mode: data }\nemit json { out: \"@web/json/items/\" }\nemit bin { out: \"@web/json/items/\" }\n"

// holderShop holds a Thing of items, emitted baked under srv and in data mode under web: each copy reads items' copy under its own root (CODEGEN.md §2.8).
const holderShop = "package shop\n\nimport items { Thing }\n\n/// The chosen thing.\nlet chosen: Thing = { label: \"c\" }\n\n" +
	"emit go { out: \"@srv/shop\", mode: baked }\nemit go { out: \"@web/shop\", mode: data }\nemit json { out: \"@web/json/shop/\" }\nemit bin { out: \"@web/json/shop/\" }\n"

// ownerFiles are items and shop with their values.
var ownerFiles = map[string]string{
	"items/items.canon": ownerItems, "items.things.json": `{"a": {"label": "a"}, "b": {"label": "b", "next": "a"}}`,
	"shop/shop.canon": holderShop, "shop.chosen.json": `{"label": "c"}`,
}

// cReloadPlace is package a with a keyed list of records declared by let, up to its emits.
func cReloadPlace(let string) string {
	return "package a\n\n/// A place.\nrecord Place {\n  /// Its key.\n  id: String\n}\n\n/// Every place.\n" + let + ": [Place] keyed by id = [{ id: \"home\" }]\n\n"
}

// cReloadConst is cReloadPlace with a constant named name in C.
func cReloadConst(name, let string) string {
	return cReloadPlace(let) + "/// A constant.\n@c(name: \"" + name + "\")\nconst ONE = 1\n\n"
}

// everyEmitRow is one rule judged per emit: a package whose first emit of a target does not trigger it and whose second does, and the codes the build reports.
type everyEmitRow struct {
	name    string
	files   map[string]string
	want    []diag.Code
	absent  string // a text the findings must not hold: a variant the rule no longer gives
	inspect func(t *testing.T, pkgs []*ir.Package)
}

// everyEmitRows are the rules that read "the package's emit of target t" (the 11 emitFor sites, ADR-0028 §4.2), each with a two-emit case where only the second emit triggers it, then the rules that read an imported package's emit through the copy the judged copy resolves.
var everyEmitRows = []everyEmitRow{
	{name: "go names, checkGoNames", files: map[string]string{
		"a/a.canon":    "package a\n\n/// An item.\nrecord Item {\n  /// Level.\n  level: Int\n}\n\n/// A load order.\nrecord LoadItems {\n  /// How many.\n  count: Int\n}\n\n/// Items.\nlet items: table Item = {\n  a { level: 3 }\n}\n\nemit go { out: \"@srv/a\", mode: baked }\nemit go { out: \"@web/a\", mode: data }\nemit json { out: \"@web/json/a/\" }\nemit bin { out: \"@web/json/a/\" }\n",
		"a.items.json": `{"a": {"level": 3}}`}, want: []diag.Code{diag.E8005.Def().Code}},
	{name: "ts names, checkTSNames", files: map[string]string{
		"a/a.canon":          "package a\n\n/// Named like a TypeScript helper.\nlet canonFreeze: [Int] = [1]\n\nemit ts { out: \"@srv/a.ts\", mode: types }\nemit ts { out: \"@web/a.ts\", mode: baked }\n",
		"a.canonFreeze.json": `[1]`}, want: []diag.Code{diag.E8005.Def().Code}},
	{name: "cpp names, checkCppNames", files: map[string]string{
		"a/a.canon":    "package a\n\n/// Named like the container of items.\nrecord Items {\n  /// Its v.\n  v: Int\n}\n\n/// A row.\nrecord Row {\n  /// Its key.\n  k: Int\n}\n\n/// The items.\nlet items: [Row] keyed by k = [{ k: 1 }]\n\nemit cpp { out: \"@srv/a\", namespace: \"a1\", mode: types }\nemit cpp { out: \"@web/a\", namespace: \"a2\", mode: baked }\n",
		"a.items.json": `[{"k": 1}]`}, want: []diag.Code{diag.E8005.Def().Code}},
	{name: "a foreign define, foreignDefinesOf", files: map[string]string{
		"d/d.canon":    "package d\n\n/// Words the defines keep.\nenum Word @cpp(defines: \"\") {\n  /// Spelled like x's container.\n  Items\n}\n\nemit cpp { out: \"@srv/d\" }\n",
		"x/x.canon":    "package x\n\n/// A row.\nrecord Row {\n  /// Its key.\n  k: Int\n}\n\n/// The items.\nlet items: [Row] keyed by k = [{ k: 1 }]\n\nemit cpp { out: \"@srv/x\", namespace: \"x1\", mode: types }\nemit cpp { out: \"@web/x\", namespace: \"x2\", mode: baked }\n",
		"x.items.json": `[{"k": 1}]`}, want: []diag.Code{diag.E8005.Def().Code}},
	{name: "a shared namespace, cppNamesOf and reportShared", files: map[string]string{
		"a/a.canon": "package a\n\n/// Same.\nrecord Same {\n  /// Its v.\n  v: Int\n}\n\nemit cpp { out: \"@srv/a\", namespace: \"one\" }\nemit cpp { out: \"@web/a\", namespace: \"shared\", mode: data }\n",
		"b/b.canon": "package b\n\n/// Same.\nrecord Same {\n  /// Its v.\n  v: Int\n}\n\nemit cpp { out: \"@srv/b\", namespace: \"shared\" }\n",
	}, want: []diag.Code{diag.E8005.Def().Code}},
	{name: "define rules, checkCppDefines", files: map[string]string{
		"a/a.canon": "package a\n\n/// Legacy kinds.\nenum Bad @cpp(defines: \"*\") {\n  /// First.\n  first\n}\n\nemit cpp { out: \"@srv/a\", namespace: \"a1\", mode: embedded }\nemit cpp { out: \"@web/a\", namespace: \"a2\" }\n",
	}, want: []diag.Code{diag.E8011.Def().Code, diag.E8019.Def().Code}},
	{name: "a define record under a baked go emit, bakedFor and definesRefused", files: map[string]string{
		"a/a.canon": "package a\n\n/// A rule.\nrecord Rule {\n  /// A define.\n  it: Define\n}\n\nemit go { out: \"@srv/a\", mode: types }\nemit go { out: \"@web/a\" }\n",
	}, want: []diag.Code{diag.E8012.Def().Code}},
	{name: "data mode's package fn, checkDataFns", files: map[string]string{
		"a/a.canon": "package a\n\n/// The rate.\nexport fn rate() -> Int { return 3 }\n\nemit go { out: \"@srv/a\" }\nemit go { out: \"@web/a\", mode: data }\n",
	}, want: []diag.Code{diag.E8013.Def().Code}},
	{name: "types mode's stored fn, checkTypesMode", files: map[string]string{
		"a/a.canon": "package a\n\n/// The rate.\nexport fn rate() -> Int { return 3 }\n\nemit go { out: \"@srv/a\" }\nemit go { out: \"@web/a\", mode: types }\n",
	}, want: []diag.Code{diag.E8014.Def().Code}},
	{name: "a key read of a value the second emit leaves out, checkUnselectedTableReads", files: map[string]string{
		"a/a.canon":    "package a\n\n/// A row.\nrecord Row {\n  /// Its x.\n  x: Int\n}\n\n/// The rates.\nlet rates: table Row = {\n  one { x: 1 }\n}\n\n/// Others.\nlet other: [Int] = [1]\n\n/// Reads rates by key.\nexport fn first(k: String) -> Int { return rates[k].x }\n\nemit go { out: \"@srv/a\" }\nemit go { out: \"@web/a\", values: [other] }\n",
		"a.rates.json": `{"one": {"x": 1}}`, "a.other.json": `[1]`}, want: []diag.Code{diag.E8019.Def().Code}},
	{name: "a reload value under a baked go emit, checkReload", files: map[string]string{
		"a/a.canon":     "package a\n\n/// A place.\nrecord Place {\n  /// Its key.\n  id: String\n}\n\n/// Every place.\n@reload let places: [Place] keyed by id = [{ id: \"home\" }]\n\nemit go { out: \"@srv/a\", mode: data }\nemit go { out: \"@web/a\" }\nemit json { out: \"@srv/json/a/\" }\nemit bin { out: \"@srv/json/a/\" }\n",
		"a.places.json": `[{ "id": "home" }]`}, want: []diag.Code{diag.E8202.Def().Code}},
	{name: "the owner's hooks per resolved copy, ownerWrites", files: ownerFiles, want: []diag.Code{diag.E8019.Def().Code}},
	{name: "a data emit's NoHook beside a baked emit, noHooks", files: ownerFiles, want: []diag.Code{diag.E8019.Def().Code}, inspect: dataNoHook},
	{name: "definesOnly reads the resolved copy", files: map[string]string{
		"d/d.canon": "package d\n\n/// Kinds the legacy code includes.\nenum Kind @cpp(defines: \"DK_\") {\n  /// One.\n  one\n}\n\nemit cpp { out: \"@srv/d\", mode: defines }\nemit cpp { out: \"@web/d\" }\n",
		"r/r.canon": "package r\n\nimport d { Kind }\n\n/// A holder.\nrecord Holder {\n  /// Its kind.\n  kind: Kind\n}\n\nemit cpp { out: \"@web/r\" }\n",
	}},
	{name: "c types mode's stored fn, checkTypesMode (CODEGEN.md §8a.9)", files: map[string]string{
		"a/a.canon": "package a\n\n/// The rate.\nexport fn rate() -> Int { return 3 }\n\nemit c { out: \"@srv/a\" }\nemit c { out: \"@web/a\", mode: types, prefix: \"aweb\" }\n",
	}, want: []diag.Code{diag.E8014.Def().Code}},
	{name: "an unbuilt c embedded emit beside a baked one, checkUnbuilt (DECISIONS 721)", files: map[string]string{
		"a/a.canon": "package a\n\n/// A colour.\nenum Tone { red, blue }\n\nemit c { out: \"@srv/a\" }\nemit c { out: \"@web/a\", mode: embedded, prefix: \"aweb\" }\n",
	}, want: []diag.Code{diag.E8019.Def().Code}},
	{name: "a c data emit's package fn beside a baked one, checkDataFns (CODEGEN.md §8a.9)", files: map[string]string{
		"a/a.canon": "package a\n\n/// The rate.\nexport fn rate() -> Int { return 3 }\n\nemit c { out: \"@srv/a\" }\nemit c { out: \"@web/a\", mode: data, prefix: \"aweb\" }\n",
	}, want: []diag.Code{diag.E8013.Def().Code}},
	{name: "a c data emit's scalar value beside a baked one, dataContainer (CODEGEN.md §2.2)", files: map[string]string{
		"a/a.canon": "package a\n\n/// The cap.\nlet cap: Int = 3\n\nemit c { out: \"@srv/a\" }\nemit c { out: \"@web/a\", mode: data, prefix: \"aweb\" }\n",
	}, want: []diag.Code{diag.E8015.Def().Code}},
	{name: "a c data emit's value emit bin leaves out, checkDataLink (CODEGEN.md §5.9)", files: map[string]string{
		"a/a.canon": cReloadPlace("let places") + "emit c { out: \"@srv/a\" }\nemit c { out: \"@web/a\", mode: data, prefix: \"aweb\" }\n",
	}, want: []diag.Code{diag.E8153.Def().Code}},
	{name: "a reload value under a baked c emit after a data one, checkReload (CODEGEN.md §8a.12 CBR-14)", files: map[string]string{
		"a/a.canon": cReloadPlace("@reload let places") + "emit c { out: \"@srv/a\", mode: data }\nemit c { out: \"@web/a\", prefix: \"aweb\" }\nemit bin { out: \"@srv/bin/\" }\n",
	}, want: []diag.Code{diag.E8202.Def().Code}},
	{name: "a define table a c data emit selects, definesRefused (CODEGEN.md §2.2)", files: map[string]string{
		"a/a.canon": "package a\n\n/// A define table.\nlet defs: table Define = load.defines(\"@srv/legacy.h\", prefix: \"LVL_\")\n\nemit c { out: \"@srv/a\", mode: types }\nemit c { out: \"@web/a\", mode: data, prefix: \"aweb\" }\nemit bin { out: \"@web/bin/\" }\n",
	}, want: []diag.Code{diag.E8012.Def().Code, diag.E8151.Def().Code}},
	{name: "a c data emit's define key beside its package fn, whose way out, baked mode, refuses the key too, checkDefineKeys (CODEGEN.md §5.10)", files: map[string]string{
		"a/a.canon": "package a\n\n/// The monsters.\nlocal let monsters = load.defines(\"@srv/monsters.h\")\n\n/// A monster's weight.\nexport fn weight(m: ref monsters) -> Int { return 1 }\n\nemit c { out: \"@srv/a\", mode: types }\nemit c { out: \"@web/a\", mode: data, prefix: \"aweb\" }\n",
	}, want: []diag.Code{diag.E8013.Def().Code, diag.E8014.Def().Code, diag.E8019.Def().Code}},
	{name: "a c data emit's dependent map, checkCppDependents (CODEGEN.md §5.9)", files: map[string]string{
		"a/a.canon": "package a\n\n/// A goal.\nenum Goal { kill, collect }\n\n/// A name.\ntype Name(g: Goal) = match g {\n  kill => String\n  collect => String\n}\n\n/// An objective.\nrecord O {\n  /// The goal.\n  goal: Goal\n  /// Counts by a name of the goal.\n  m: {Name(goal): Int}\n}\n\nemit c { out: \"@srv/a\", mode: types }\nemit c { out: \"@web/a\", mode: data, prefix: \"aweb\" }\n",
	}, want: []diag.Code{diag.E8019.Def().Code}, absent: "cannot use data mode yet"},
	{name: "a c data emit's names after a baked one's, checkCNames (CODEGEN.md §3.5 CN-08)", files: map[string]string{
		"a/a.canon": cReloadConst("Places_Open", "let places") + "emit c { out: \"@srv/a\" }\nemit c { out: \"@web/a\", mode: data, prefix: \"aweb\" }\nemit bin { out: \"@srv/bin/\" }\n",
	}, want: []diag.Code{diag.E8005.Def().Code}, absent: "a_Places_Open"},
	{name: "a collision only a baked c emit has, a field getter's, is no data emit's (CODEGEN.md §8a.6 CS-23)", files: map[string]string{
		"a/a.canon": cReloadConst("Places_GetId", "let places") + "emit c { out: \"@web/a\", mode: data }\nemit bin { out: \"@srv/bin/\" }\n",
	}},
	{name: "the same collision with a baked c emit beside the data one (CODEGEN.md §3.5 CN-08)", files: map[string]string{
		"a/a.canon": cReloadConst("Places_GetId", "let places") + "emit c { out: \"@srv/a\", mode: data }\nemit c { out: \"@web/a\", prefix: \"aweb\" }\nemit bin { out: \"@srv/bin/\" }\n",
	}, want: []diag.Code{diag.E8005.Def().Code}},
	{name: "a c types emit's input field beside a go one, checkCInputs (DECISIONS 721)", files: map[string]string{
		"a/a.canon": "package a\n\n/// Options.\nrecord Opts {\n  /// A port.\n  port: input Int? from env \"PORT\"\n}\n\n/// The options.\nlet opts: Opts = {}\n\nemit go { out: \"@srv/a\" }\nemit c { out: \"@web/a\", mode: types }\n",
	}, want: []diag.Code{diag.E8019.Def().Code}},
	{name: "foreignDefinesOnly reads the copy the judged copy would use", files: map[string]string{
		"d/d.canon": "package d\n\n/// Kinds the legacy code includes.\nenum Kind @cpp(defines: \"K_\") {\n  /// One.\n  ONE\n}\n\nemit cpp { out: \"@srv/d\", mode: defines }\nemit cpp { out: \"@web/d\" }\n",
		"x/x.canon": "package x\n\n/// Others.\nenum Other {\n  /// Spelled like d's define.\n  K_ONE\n}\n\nemit cpp { out: \"@web/x\", namespace: \"x\" }\n",
	}, want: []diag.Code{diag.E8005.Def().Code}, absent: "writes only its defines"},
}

// CODEGEN.md §2.1, §2.8, §3.5, DECISIONS 612: every rule about a package's emit of a target judges each of its emits, and a rule reading an imported package's emit reads the copy resolved for the judged copy: in each row only the second emit triggers the rule.
func TestEveryEmitJudged(t *testing.T) {
	for _, row := range everyEmitRows {
		t.Run(row.name, func(t *testing.T) {
			w := newWorld(t)
			w.useProject(t, []byte(twoRoots))
			for _, name := range slices.Sorted(maps.Keys(row.files)) {
				w.add(t, name, []byte(row.files[name]))
			}
			w.calls = w.fixtureCalls
			pkgs := w.build(t)
			out := w.findings(t)
			var got []diag.Code
			for _, m := range reFindingCode.FindAllStringSubmatch(out, -1) {
				if c := diag.Code(m[1]); !slices.Contains(got, c) {
					got = append(got, c)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, row.want) {
				t.Errorf("codes %v, want %v:\n%s", got, row.want, out)
			}
			if row.absent != "" && strings.Contains(out, row.absent) {
				t.Errorf("findings hold %q:\n%s", row.absent, out)
			}
			if row.inspect != nil {
				row.inspect(t, pkgs)
			}
		})
	}
}

// dataNoHook requires items' data go emit, beside its baked one, to name Thing in NoHook, from its own plan (CODEGEN.md §5.14, DECISIONS 363), and the baked one to name none.
func dataNoHook(t *testing.T, pkgs []*ir.Package) {
	t.Helper()
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "items" })
	if i < 0 {
		t.Fatal("items was not built")
	}
	var data, baked int
	for _, e := range pkgs[i].Emits {
		switch {
		case e.Target != ir.TargetGo:
		case e.Mode == ir.ModeData:
			data++
			if !slices.Equal(e.NoHook, []string{"Thing"}) {
				t.Errorf("the data go emit's NoHook %v, want [Thing]", e.NoHook)
			}
		case len(e.NoHook) > 0:
			t.Errorf("a baked go emit's NoHook %v, want none", e.NoHook)
		default:
			baked++
		}
	}
	if data != 1 || baked != 1 {
		t.Errorf("items has %d data and %d baked go emits, want one of each", data, baked)
	}
}

// CODEGEN.md §2.8, DECISIONS 612: shop's srv copy imports items' baked copy and its web copy items' data copy; ir.CopyOf narrows each to that emit.
func TestCopyModeImports(t *testing.T) {
	w := newWorld(t)
	w.useProject(t, []byte(twoRoots))
	for _, name := range slices.Sorted(maps.Keys(ownerFiles)) {
		w.add(t, name, []byte(ownerFiles[name]))
	}
	pkgs := w.build(t)
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "shop" })
	if i < 0 {
		t.Fatal("shop was not built")
	}
	shop, modes := pkgs[i], map[ir.Mode]bool{}
	for _, e := range shop.Emits {
		if e.Target != ir.TargetGo {
			continue
		}
		modes[e.Mode] = true
		view := ir.CopyOf(w.proj, shop, e)
		j := slices.IndexFunc(view.Imports, func(r *ir.PackageRef) bool { return r.Name == "items" })
		if j < 0 {
			t.Fatalf("shop's %s copy imports no items", e.Out)
		}
		var used []*ir.Emit
		for _, o := range view.Imports[j].Emits {
			if o.Target == ir.TargetGo {
				used = append(used, o)
			}
		}
		if len(used) != 1 || used[0].Mode != e.Mode {
			t.Errorf("shop's %s copy (mode %v) uses items' go copies %v, want the one of its own mode", e.Out, e.Mode, used)
		}
	}
	if !modes[ir.ModeBaked] || !modes[ir.ModeData] {
		t.Errorf("shop's go emits have modes %v, want a baked and a data one", modes)
	}
}

// CODEGEN.md §2.1, DECISIONS 612: an emit check's E8002 refuses is left out of stage E (check.Info.RefusedEmits): a go embedded emit sharing srv with a's baked one gives E8002 `root` and no E8019 `unbuilt`. A pin: it passes before the change, which read only a target's first emit; it fails once every emit is read unless the refused one is skipped.
func TestRefusedEmitSkipped(t *testing.T) {
	w := newWorld(t)
	w.useProject(t, []byte(twoRoots))
	w.add(t, "a/a.canon", []byte("package a\n\n/// A colour.\nenum Tone { red, blue }\n\nemit go { out: \"@srv/a\" }\nemit go { out: \"@srv/x/a\", mode: embedded }\n"))
	w.build(t)
	out := w.findings(t)
	got := reFindingCode.FindAllStringSubmatch(out, -1)
	if len(got) != 1 || got[0][1] != string(diag.E8002.Def().Code) {
		t.Errorf("findings %v, want %s alone:\n%s", got, diag.E8002.Def().Code, out)
	}
}
