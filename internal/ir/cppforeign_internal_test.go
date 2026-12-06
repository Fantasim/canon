package ir

import (
	"maps"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

const (
	foreignEmitData     = "emit cpp { out: \"@features/p\", mode: data }\n"
	foreignEmitDefines  = "emit cpp { out: \"@features/p\", mode: defines }\n"
	foreignEmitRefused  = "emit cpp { out: \"@features/p\", mode: zzmode }\n"
	foreignEmitDefault  = "emit cpp { out: \"@features/p\" }\n"
	foreignEmitEmbedded = "emit cpp { out: \"@features/p\", mode: embedded }\n"
	foreignEmitTypes    = "emit cpp { out: \"@features/p\", mode: types }\n"
	foreignEmitGo       = "emit go { out: \"@features/p\", package: \"p\" }\n"
	foreignKinds        = "package p\n\n/// Kinds.\nenum Kind @cpp(defines: \"K_\") {\n  /// One.\n  A\n  /// Two.\n  K_B\n  /// Gone.\n  retired C\n}\n\n"
	foreignLimit        = "/// A limit.\n@cpp(defines: \"\")\nconst MAX = 3\n\n"
	foreignTier         = "package p\n\n/// A tier.\nrecord Tier {\n  /// Its code.\n  code: Int @stable\n}\n\n"
	foreignTiers        = foreignTier + "/// The tiers.\n@cpp(defines: \"T_\")\nlet tiers: stable table Tier = {\n  gold { code: 1 }\n  retired T_tin { code: 2 }\n}\n\n/// Silver.\nentry tiers.silver { code: 3 }\n\n"
	foreignLoaded       = foreignTier + "/// The tiers.\n@cpp(defines: \"T_\")\nlet tiers: stable table Tier = load(\"tiers.json\")\n\n"
	foreignPlainTable   = foreignTier + "/// The tiers.\n@cpp(defines: \"T_\")\nlet tiers: table Tier = {\n  gold { code: 1 }\n}\n\n"
)

// foreignPkg is one package's single source file for TestProjectDefines.
type foreignPkg struct{ name, src string }

// foreignFiles parses each package's source as a project would, in the order given.
func foreignFiles(t *testing.T, pkgs []foreignPkg) map[string][]*syntax.File {
	t.Helper()
	fs := &source.FileSet{}
	bag := diag.NewBag(fs, "")
	out := map[string][]*syntax.File{}
	for _, p := range pkgs {
		src, err := fs.Add(p.name+"/"+p.name+".canon", "/"+p.name+".canon", []byte(p.src))
		if err != nil {
			t.Fatal(err)
		}
		out[p.name] = append(out[p.name], syntax.Parse(src, syntax.FileSource, bag))
	}
	return out
}

// foreignStage is a stage over the packages pkgs: their units when units is set (every scanned package), else the program's (the ir harness, Units nil).
func foreignStage(t *testing.T, pkgs []foreignPkg, units bool) *stage {
	t.Helper()
	files := foreignFiles(t, pkgs)
	var in Input
	in.Program, in.Project = &check.Program{}, project.New("acme", project.Version{Major: 0, Minor: 2})
	for _, p := range pkgs {
		if units {
			in.Units = append(in.Units, &project.Unit{Name: p.name, Files: files[p.name]})
		} else {
			in.Program.Packages = append(in.Program.Packages, &check.Package{Path: p.name, Files: files[p.name]})
		}
	}
	return &stage{in: in, info: &check.Info{}, units: map[string]*unit{"p": {}, "q": {}}}
}

// CODEGEN.md §7.9, DECISIONS 403, 429, 569 (D-CPPDEFINESONLY), 612: the project's defines come from declarations alone, by the prefix rule of the defines header; only a package one of whose cpp emits is baked, data, types or defines writes any, or one in a mode check refused; a local declaration writes none; a name keeps its first source in package-name order; Units nil reads the program's packages; a package whose cpp copy an unplaced copy would use is in defines mode is defines-only for it (foreignDefinesOnly): its only copy, or, with several and none resolved, when none writes code.
func TestProjectDefines(t *testing.T) {
	kind := defineSource{Pkg: "p", Origin: "p.Kind.A"}
	for _, c := range []struct {
		name  string
		pkgs  []foreignPkg
		units bool
		want  map[string]defineSource
		only  []string
	}{
		{"prefix rule, retired member included", []foreignPkg{{"p", foreignKinds + foreignEmitDefault}}, true, map[string]defineSource{
			"K_A": kind, "K_B": {"p", "p.Kind.K_B"}, "K_C": {"p", "p.Kind.C"},
		}, nil},
		{"constants", []foreignPkg{{"p", "package p\n\n" + foreignLimit + foreignEmitData}}, true, map[string]defineSource{"MAX": {"p", "p.MAX"}}, nil},
		{"a constant without defines", []foreignPkg{{"p", "package p\n\n/// A limit.\nconst MAX = 3\n\n" + foreignEmitData}}, true, map[string]defineSource{}, nil},
		{"local enum and local constant", []foreignPkg{{"p", "package p\n\n/// Kinds.\nlocal enum Kind @cpp(defines: \"K_\") {\n  /// One.\n  A\n}\n\n/// A limit.\n@cpp(defines: \"\")\nlocal const MAX = 3\n\n" + foreignEmitData}}, true, map[string]defineSource{}, nil},
		{"types mode", []foreignPkg{{"p", foreignKinds + foreignEmitTypes}}, true, map[string]defineSource{"K_A": kind, "K_B": {"p", "p.Kind.K_B"}, "K_C": {"p", "p.Kind.C"}}, nil},
		{"embedded writes none", []foreignPkg{{"p", foreignKinds + foreignEmitEmbedded}}, true, map[string]defineSource{}, nil},
		{"any cpp emit decides", []foreignPkg{{"p", foreignKinds + foreignEmitEmbedded + foreignEmitData}}, true, map[string]defineSource{
			"K_A": kind, "K_B": {"p", "p.Kind.K_B"}, "K_C": {"p", "p.Kind.C"},
		}, nil},
		{"no cpp emit", []foreignPkg{{"p", foreignKinds + foreignEmitGo}}, true, map[string]defineSource{}, nil},
		{"no emit", []foreignPkg{{"p", foreignKinds}}, true, map[string]defineSource{}, nil},
		{"first source in package-name order", []foreignPkg{
			{"q", "package q\n\n/// Kinds.\nenum Kind @cpp(defines: \"\") {\n  /// One.\n  X\n}\n\n" + foreignEmitData},
			{"p", "package p\n\n/// Kinds.\nenum Kind @cpp(defines: \"\") {\n  /// One.\n  X\n}\n\n" + foreignEmitData},
		}, true, map[string]defineSource{"X": {"p", "p.Kind.X"}}, nil},
		{"Units nil reads the program's packages", []foreignPkg{{"p", foreignKinds + foreignEmitDefault}}, false, map[string]defineSource{
			"K_A": kind, "K_B": {"p", "p.Kind.K_B"}, "K_C": {"p", "p.Kind.C"},
		}, nil},
		{"defines mode writes defines", []foreignPkg{{"p", foreignKinds + foreignEmitDefines}}, true, map[string]defineSource{
			"K_A": kind, "K_B": {"p", "p.Kind.K_B"}, "K_C": {"p", "p.Kind.C"},
		}, []string{"p"}},
		{"defines-only: a copy that writes code beside a defines one, in either order, is none", []foreignPkg{
			{"q", "package q\n\n/// Kinds.\nenum Kind @cpp(defines: \"\") {\n  /// One.\n  X\n}\n\n" + foreignEmitDefines + foreignEmitData},
			{"p", foreignKinds + foreignEmitData + foreignEmitDefines},
		}, true, map[string]defineSource{"K_A": kind, "K_B": {"p", "p.Kind.K_B"}, "K_C": {"p", "p.Kind.C"}, "X": {"q", "q.Kind.X"}}, nil},
		{"defines-only: two defines copies", []foreignPkg{{"p", foreignKinds + foreignEmitDefines + foreignEmitDefines}}, true, map[string]defineSource{
			"K_A": kind, "K_B": {"p", "p.Kind.K_B"}, "K_C": {"p", "p.Kind.C"},
		}, []string{"p"}},
		{"refused mode still writes", []foreignPkg{{"p", foreignKinds + foreignEmitRefused}}, true, map[string]defineSource{
			"K_A": kind, "K_B": {"p", "p.Kind.K_B"}, "K_C": {"p", "p.Kind.C"},
		}, nil},
		{"a stable table's entry keys as written, an entry declaration and a retired entry included (DECISIONS 681)", []foreignPkg{{"p", foreignTiers + foreignEmitData}}, true, map[string]defineSource{
			"T_gold": {"p", "p.tiers.gold"}, "T_tin": {"p", "p.tiers.T_tin"}, "T_silver": {"p", "p.tiers.silver"},
		}, nil},
		{"the same keys from the program's packages (DECISIONS 403, 681)", []foreignPkg{{"p", foreignTiers + foreignEmitData}}, false, map[string]defineSource{
			"T_gold": {"p", "p.tiers.gold"}, "T_tin": {"p", "p.tiers.T_tin"}, "T_silver": {"p", "p.tiers.silver"},
		}, nil},
		{"a loaded table writes none (definesLoaded, DECISIONS 681)", []foreignPkg{{"p", foreignLoaded + foreignEmitData}}, true, map[string]defineSource{}, nil},
		{"a table not stable writes none (definesTable)", []foreignPkg{{"p", foreignPlainTable + foreignEmitData}}, true, map[string]defineSource{}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := foreignStage(t, c.pkgs, c.units)
			got := s.projectDefines()
			if !maps.Equal(got, c.want) {
				t.Errorf("project defines %v, want %v", got, c.want)
			}
			if again := s.projectDefines(); !maps.Equal(again, got) {
				t.Errorf("second call %v, want the first's %v", again, got)
			}
			var only []string
			for _, pkg := range slices.Sorted(maps.Keys(s.projCopiesByPkg)) {
				if s.definesOnlyFor(pkg, &Emit{Target: TargetCpp}) {
					only = append(only, pkg)
				}
			}
			if !slices.Equal(only, c.only) {
				t.Errorf("defines-only packages %v, want %v", only, c.only)
			}
		})
	}
}

// CODEGEN.md §7.9, DECISIONS 391, 403: the guard of a package is its own defines and those of the packages it reads, sorted and distinct: the set gen/cpp wraps and the set the foreign-define check excepts.
func TestCppGuardNames(t *testing.T) {
	own := &Enum{Pkg: "p", Name: "Kind", CppDefines: "P_", HasCppDefines: true, Members: []*EnumMember{{Name: "B"}, {Name: "A"}}}
	p := &Package{
		Name:  "p",
		Types: []Type{own, &Enum{Pkg: "p", Name: "Plain", Members: []*EnumMember{{Name: "Z"}}}},
		Consts: []*Const{
			{Name: "MAX", CppDefines: "", HasCppDefines: true},
		},
		Imports: []*PackageRef{
			{Name: "q", CppDefines: []string{"Q_A", "Q_B"}},
			{Name: "r", CppDefines: []string{"Q_B", "R_A"}},
			{Name: "s"},
		},
	}
	set := map[string]bool{}
	for _, n := range CppDefineNames(p) {
		set[n] = true
	}
	for _, ref := range p.Imports {
		for _, n := range ref.CppDefines {
			set[n] = true
		}
	}
	want := slices.Sorted(maps.Keys(set))
	if got := CppGuardNames(p); !slices.Equal(got, want) {
		t.Errorf("CppGuardNames = %v, want gen/cpp's set %v", got, want)
	}
	if got := CppGuardNames(&Package{Name: "p"}); len(got) != 0 {
		t.Errorf("a package with no defines and no imports guards %v", got)
	}
}

// CODEGEN.md §3.5, §7.9, DECISIONS 403, 442: a scope origin that starts with a package's name (an inherited getter of q's record) is named as written, one without is qualified by the plan's package, and a name declared in a scope and shared in the namespace is one finding: one per (name, origin, way), so a table id named like its table's container is two, and one (name, origin) met in two ways (declared in one scope, derived in another) is two; each name of a baked table's id enum is a table id, a scope's notes say how a finding names the rest (ERRORS.md E8005 foreignId, foreignDerived, foreignFixed), and a shared name no scope declares keeps the note it was shared with, so a namespace segment, which has none, is fixed (DECISIONS 551).
func TestDeclaredNames(t *testing.T) {
	pl := &CppNamePlan{namer: newNamer("p", cppValidIdent)}
	item, row, table := &Const{Name: "C"}, &Record{Name: "Rec"}, &Value{Name: "recs"}
	derived, byRecord := foreignNote{derived: true}, foreignNote{origin: "p.Rec", renamed: true}
	scope := pl.scope("p")
	scope.names = map[string]string{"C": "C", "GetF": "q.Rec.f", "Tone": "p.Tone", "Row": "q.Rec", "Recs": "p.recs", "RecId": "p.recs", "Both": "p.both"}
	scope.items = map[string]any{"C": item, "Row": row, "Recs": table, "RecId": table}
	scope.notes = map[string]foreignNote{"Recs": derived, "RecId": byRecord}
	twice := pl.scope("twice")
	twice.names, twice.notes = map[string]string{"Both": "p.both", "Fix": "p"}, map[string]foreignNote{"Both": derived}
	ids := pl.scope("RecId")
	ids.ids, ids.names, ids.items = true, map[string]string{"Recs": "p.recs.Recs"}, map[string]any{"Recs": table}
	pl.shared = []cppShared{{name: "C", origin: "p.C", item: item}, {name: "Recs", origin: "p.recs", item: table}, {name: "RecId", origin: "p.recs", item: table}, {name: "p", origin: "p", meets: meetsNamespace}, {name: "Z", origin: "p.Z", meets: meetsLocal, note: derived}, {name: "Fix", origin: "p", meets: meetsLocal}}
	got := foreignStage(t, nil, true).declaredNames(pl)
	want := []declaredName{
		{name: "Both", origin: "p.both"}, {name: "C", origin: "p.C", item: item}, {name: "GetF", origin: "q.Rec.f"}, {name: "RecId", origin: "p.recs", item: table, note: byRecord},
		{name: "Recs", origin: "p.recs", item: table, note: derived}, {name: "Row", origin: "q.Rec", item: row}, {name: "Tone", origin: "p.Tone"},
		{name: "Both", origin: "p.both", note: derived}, {name: "Fix", origin: "p"}, {name: "Recs", origin: "p.recs.Recs", item: table, id: true},
		{name: "p", origin: "p"}, {name: "Z", origin: "p.Z", note: derived},
	}
	if !slices.Equal(got, want) {
		t.Errorf("declared names %v, want %v", got, want)
	}
}

// foreignMessage is the code and message of d's foreign-define finding, as the registry renders it for the define q.X.
func foreignMessage(d declaredName) string {
	bag := diag.NewBag(&source.FileSet{}, "")
	foreignFinding(d)(source.Span{}, d.name, d.hint(), "q.X").Report(bag)
	var out string
	for _, f := range bag.Findings() {
		out += string(f.Code) + " " + f.Message
	}
	return out
}

// CODEGEN.md §7.9, DECISIONS 551 (D-PLANDEFAULT; amends 442): a plan name declared with plain declare, which no mark classifies, is `foreignFixed`, whose way out always works; only a name the plan marks renamed is `foreignDefine`, and a derived name keeps its variant.
func TestUnmarkedNameIsFixed(t *testing.T) {
	pl := &CppNamePlan{namer: newNamer("p", cppValidIdent)}
	sc := pl.scope("p")
	pl.declare(sc, "Plain", "p.Plain", nil)
	pl.renamed(sc, "Marked", func() { pl.declare(sc, "Marked", "p.Marked", nil) })
	pl.declareOwn(sc, "Own", "p.Own", nil)
	variants := map[string]func(source.Span, string, string, string) *diag.Builder{
		"Plain": diag.E8005.AtForeignFixed, "Marked": diag.E8005.AtForeignDefine, "Own": diag.E8005.AtForeignDerived,
	}
	got := foreignStage(t, nil, true).declaredNames(pl)
	if len(got) != len(variants) {
		t.Fatalf("declared names %v, want %d", got, len(variants))
	}
	for _, d := range got {
		bag := diag.NewBag(&source.FileSet{}, "")
		variants[d.name](source.Span{}, d.name, d.origin, "q.X").Report(bag)
		var want string
		for _, f := range bag.Findings() {
			want += string(f.Code) + " " + f.Message
		}
		if msg := foreignMessage(d); msg != want {
			t.Errorf("%s: finding %q, want %q", d.name, msg, want)
		}
	}
}
