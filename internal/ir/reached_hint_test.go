package ir_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
)

// reachedProgram is a program whose go emits collide through an import, the E8005 hints it must give, and the ways to change it.
type reachedProgram struct {
	name  string
	files map[string]string
	hints []func(*diag.Bag) // the findings of the program, each as the registry renders it
	ways  []reachedWay
}

// reachedWay is one package option change and whether following it clears the program's E8005.
type reachedWay struct {
	swap  []string // strings.NewReplacer pairs
	clear bool
}

const (
	reachedGo       = "go"
	reachedBadge    = "Badge"
	reachedBadgeA   = "a.Badge"
	reachedBPackage = "example.com/features/b"
	reachedACore    = "example.com/features/one/go"
	reachedBCore    = "example.com/features/two/go"
	reachedOwnEmit  = `package: "a"`
	reachedImpEmit  = `package: "Badge"`
	reachedCoreOpt  = `package: "core"`
)

// reachedPrograms: `badge` collides an imported package's Go name with a type of the importing package, which only the import's option renames (reachedImport); `cores` collides two imports' names, which either option renames (reached).
func reachedPrograms() []reachedProgram {
	badge := map[string]string{
		"b/b.canon": "package b\n\n/// A rank.\nenum Rank { low, high }\n\nemit go { out: \"@features/b\", " + reachedImpEmit + ", mode: baked }\n",
		"a/a.canon": "package a\n\nimport b { Rank }\n\n/// A badge.\nrecord Badge {\n  /// Its rank.\n  rank: Rank\n}\n\n/// The badge.\nlet badge: Badge = { rank: Rank.low }\n\nemit go { out: \"@features/a\", " + reachedOwnEmit + ", mode: baked }\n",
	}
	core := func(pkg, root string) string {
		return "/// A core.\npackage " + pkg + "\n\n/// A tag.\nrecord Tag {\n  /// Its labels.\n  labels: [String]\n}\n\nemit go { out: \"@features/" + root + "/go\", " + reachedCoreOpt + ", mode: baked }\n"
	}
	cores := map[string]string{
		"one/core/core.canon": core("one.core", "one"),
		"two/core/core.canon": core("two.core", "two"),
		"q/q.canon":           "/// Holds both tags.\npackage q\n\nimport one.core as first\nimport two.core as second\n\n/// A pair.\nrecord Pair {\n  /// One.\n  a: first.Tag\n  /// Two.\n  b: second.Tag\n}\n\n/// The pair.\nlet pair: Pair = { a: { labels: [] }, b: { labels: [] } }\n\nemit go { out: \"@features/q/go\", package: \"q\", mode: data }\nemit json { out: \"out/\" }\nemit bin { out: \"out/\" }\n",
	}
	return append(reachedImportPrograms(), []reachedProgram{
		{name: "badge", files: badge,
			hints: []func(*diag.Bag){func(b *diag.Bag) {
				diag.E8005.AtReachedImport(source.Span{}, reachedGo, reachedBadge, reachedBadgeA, reachedBPackage).Report(b)
			}},
			ways: []reachedWay{
				{swap: []string{reachedImpEmit, `package: "badgeb"`}, clear: true},
				{swap: []string{reachedOwnEmit, `package: "a2"`}},
			}},
		{name: "cores", files: cores,
			hints: []func(*diag.Bag){
				func(b *diag.Bag) {
					diag.E8005.AtReached(source.Span{}, reachedGo, "core", reachedACore, reachedBCore).Report(b)
				},
				func(b *diag.Bag) {
					diag.E8005.AtReached(source.Span{}, reachedGo, "corert", reachedACore+"/rt", reachedBCore+"/rt").Report(b)
				},
				func(b *diag.Bag) {
					diag.E8005.AtReached(source.Span{}, reachedGo, "decode_core_Tag", "one.core.Tag", "two.core.Tag").Report(b)
				},
			},
			ways: []reachedWay{
				{swap: []string{"@features/one/go\", " + reachedCoreOpt, "@features/one/go\", package: \"core1\""}, clear: true},
				{swap: []string{"@features/two/go\", " + reachedCoreOpt, "@features/two/go\", package: \"core2\""}, clear: true},
			}},
	}...)
}

// reachedImportPrograms are the collisions of an import's Go name with a name the importing package's own generated code gives, whatever its package option (CODEGEN.md §2.11, §3.5, §5.10).
func reachedImportPrograms() []reachedProgram {
	imp := func(name, pkg, aBody string, origin string) reachedProgram {
		files := map[string]string{
			"b/b.canon": "package b\n\n/// A rank.\nenum Rank { low, high }\n\nemit go { out: \"@features/b\", package: \"" + pkg + "\", mode: baked }\n",
			"a/a.canon": "package a\n\nimport b { Rank }\n\n/// The rank.\nlet rank: Rank = Rank.low\n" + aBody + "\nemit go { out: \"@features/a\", " + reachedOwnEmit + ", mode: baked }\n",
		}
		return reachedProgram{name: name, files: files,
			hints: []func(*diag.Bag){func(b *diag.Bag) {
				diag.E8005.AtReachedImport(source.Span{}, reachedGo, pkg, origin, reachedBPackage).Report(b)
			}},
			ways: []reachedWay{
				{swap: []string{`package: "` + pkg + `"`, `package: "other"`}, clear: true},
				{swap: []string{reachedOwnEmit, `package: "a2"`}},
			}}
	}
	return []reachedProgram{
		imp("parts", "buildA_0", "", "a"),
		imp("lookup", "lookupKeys_Tone", "\n/// A tone, its codes not in declaration order.\nenum Tone @codes(UInt8) { soft = 30, mid = 10, loud = 20 }\n\n/// The weight of a tone.\nexport fn weigh(e: Tone) -> Int { return 1 }\n", "a.weigh"),
		imp("math", "math", "\n/// y, or 0.5 when x is negative.\nexport fn f(x: Float, y: Float(-0.0..=1.0)) -> Float { return if x < 0.0 { 0.5 } else { y } }\n", "math"),
	}
}

// reachedFindings are the E8005 findings of files after swap, as `code message`, sorted.
func reachedFindings(t *testing.T, files map[string]string, swap []string) []string {
	t.Helper()
	w := newWorld(t)
	r := strings.NewReplacer(swap...)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		text := files[name]
		if len(swap) > 0 {
			text = r.Replace(text)
		}
		w.add(t, name, []byte(text))
	}
	w.build(t)
	var out []string
	for _, pkg := range slices.Sorted(maps.Keys(w.bags)) {
		for _, f := range w.bags[pkg].Findings() {
			out = append(out, string(f.Code)+" "+f.Message)
		}
	}
	slices.Sort(out)
	return out
}

// TestReachedHintsClear is CODEGEN.md §3.5 and DECISIONS 442, 305 (a finding's way out must work when followed): a collision through an import names the import's emit option when only it renames the colliding name (`reachedImport`) and either emit's option when either does (`reached`); following the way out clears the E8005 of that pair, and the other emit's option, where it cannot change the name, does not.
func TestReachedHintsClear(t *testing.T) {
	for _, prog := range reachedPrograms() {
		t.Run(prog.name, func(t *testing.T) {
			var want []string
			for _, h := range prog.hints {
				bag := diag.NewBag(&source.FileSet{}, "")
				h(bag)
				for _, f := range bag.Findings() {
					want = append(want, string(f.Code)+" "+f.Message)
				}
			}
			slices.Sort(want)
			if got := reachedFindings(t, prog.files, nil); !slices.Equal(got, want) {
				t.Fatalf("findings\n%q\nwant\n%q", got, want)
			}
			for i, way := range prog.ways {
				t.Run(fmt.Sprint(i), func(t *testing.T) {
					got := reachedFindings(t, prog.files, way.swap)
					if way.clear && len(got) > 0 {
						t.Errorf("after the way out, findings\n%q", got)
					}
					if !way.clear && !slices.Equal(got, want) {
						t.Errorf("the other emit's option changed the findings\n%q\nwant\n%q", got, want)
					}
				})
			}
		})
	}
}
