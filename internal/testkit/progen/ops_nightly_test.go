package progen_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// siteCase is one fixture of an operator the nightly found offering a site where its finding is
// not the right answer, beside one it must still offer.
type siteCase struct {
	rule, src string
	sites     func(target) []progen.Site
	want      []string // each site's focus text, in order
}

// checkSiteCases fails t for each case whose sites' focus texts differ from its want; replaced
// tells the source a site's focus edit replaces instead of the text it writes.
func checkSiteCases(t *testing.T, cases []siteCase, replaced bool) {
	t.Helper()
	for _, tc := range cases {
		tg := fixtureTarget(tc.src)
		var got []string
		for _, s := range tc.sites(tg) {
			e := s.Edits[s.Focus]
			if replaced {
				got = append(got, string(tg.src[e.Start:e.End]))
				continue
			}
			got = append(got, e.Text)
		}
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("%s: focus texts %q, want %q", tc.rule, got, tc.want)
		}
	}
}

// refToRetired writes a retired key only into a ref to the table holding it: each site's focus is
// the key it replaces.
func TestRefToRetiredNamesItsOwnTable(t *testing.T) {
	const src = "package m\nrecord Badge { n: Int }\nlet badges: table Badge = {\n  gold { n: 1 }\n}\n" +
		"record Item {\n  badge: ref badges\n  next: ref items\n  prev: ref Item?\n  was: [past ref items] = []\n}\n" +
		"let items: table Item = {\n  sword { badge: gold, next: shield, prev: shield }\n  shield { badge: gold, next: sword, was: [sword] }\n" +
		"  retired lost { badge: gold, next: sword }\n}\n"
	checkSiteCases(t, []siteCase{{
		"TYPES.md §10.3, §10.2, §8.4: a retired key of items in a ref to items, by the let or by its only record, never in a ref to badges nor a past ref slot",
		src, refToRetired, []string{"shield", "shield", "sword"},
	}}, true)
}

// An operator whose finding needs its new let emitted has no site beside an emit whose `values` list leaves it out (CODEGEN.md §2.1).
func TestNewValueNeedsAWritingEmit(t *testing.T) {
	const head = "package m\nrecord I { n: Int }\nlet items: I = { n: 1 }\n"
	checkSiteCases(t, []siteCase{
		{"CODEGEN.md §2.1, §2.2: a data go emit listing its values leaves zzCap out: no site",
			head + "emit go { out: \"o/\", package: \"m\", mode: data, values: [items] }\n", dataIntValue, nil},
		{"CODEGEN.md §2.2: a data go emit writing every value writes zzCap: a site",
			head + "emit go { out: \"o/\", package: \"m\", mode: data }\n", dataIntValue, []string{"zzCap"}},
		{"CODEGEN.md §2.1, §4.1: a ts emit listing its values leaves zzBig out: no site",
			head + "emit ts { out: \"o/m.ts\", values: [items] }\n", tsBigValue, nil},
		{"CODEGEN.md §4.1: a ts emit writing every value writes zzBig: a site",
			head + "emit ts { out: \"o/m.ts\" }\n", tsBigValue, []string{"zzBig"}},
		{"CODEGEN.md §2.1, §5.10: a fn is emitted whatever values says, so a data-mode fn keeps its site",
			head + "emit go { out: \"o/\", package: \"m\", mode: data, values: [items] }\n",
			withMode(kindGo, modeData, "/// Weight.\nexport fn ", "zzWeight", "(heavy: Bool) -> Int { return 1 }"), []string{"zzWeight"}},
	}, false)
}

// extraArgument adds no argument to a built-in STDLIB.md lets take any number of them.
func TestExtraArgumentSkipsVariadics(t *testing.T) {
	many, known := variadic()
	for _, name := range []string{"min", "max", "bitAnd", "bitOr", "bitXor"} {
		if !known || !many[name] {
			t.Errorf("STDLIB.md §2.2, §2.5: %s not read as variadic from %s (%v)", name, specStdlib, many)
		}
	}
	if many["abs"] || many["reachable"] {
		t.Errorf("STDLIB.md §2.2, §2.6: abs or reachable read as variadic (%v)", many)
	}
	checkSiteCases(t, []siteCase{{
		"TYPES.md §12.2, STDLIB.md §2.2, §2.5: an extra argument only for abs",
		"package m\nfn f(x: Int, y: Int) -> Int { return bitOr(bitAnd(x, y), bitXor(x, y, 1), min(x, y), abs(x)) }\n",
		extraArgument, []string{"abs(x, 1"},
	}}, false)
}

// unknownName misspells no match subject whose case arm reads a member, every other subject and an `if`'s still (TYPES.md §6.6, DECISIONS 516).
func TestUnknownNameSkipsRereadSubjects(t *testing.T) {
	const shape = "package m\nvariant S {\n  box {\n    side: Int\n  }\n  ring {\n    radius: Int\n  }\n}\n"
	checkSiteCases(t, []siteCase{
		{"TYPES.md §6.6: no misspelt subject of a match whose arms read case fields",
			shape + "fn f(v: S, n: Int) -> Int {\n  match v {\n    ring => {\n      return v.radius + n\n    }\n    box => {\n      return v.side\n    }\n  }\n}\n",
			unknownName, []string{"zzv", "zzn", "zzv", "zzv", "zzn", "zzv"}}, // a nested block's names come again from it
		{"TYPES.md §6.6, DECISIONS 516: an optional subject with a none arm is misspelt, the other arms holding an unsure fact",
			"package m\nenum Tone { soft, loud }\nfn g(t: Tone?, n: Int) -> Int {\n  return match t {\n    none => n\n    _ => useT(t) + n\n  }\n}\n",
			unknownName, []string{"zzt", "zzn", "zzt", "zzn"}},
		{"TYPES.md §6.6: an optional subject with no none arm is misspelt, its arms reading it as optional",
			"package m\nenum Tone { soft, loud }\nfn j(t: Tone?, n: Int) -> Int {\n  return match t {\n    soft => n\n    _ => useT(t ?? loud)\n  }\n}\n",
			unknownName, []string{"zzt", "zzn", "zzt"}},
		{"TYPES.md §6.6: a subject no arm reads is still misspelt",
			"package m\nfn h(t: Int?, n: Int) -> Int {\n  return match t {\n    none => n\n    _ => n + n\n  }\n}\n",
			unknownName, []string{"zzt", "zzn", "zzn", "zzn"}},
		{"TYPES.md §6.6 (conditions in error): the reads after an if on the subject are still misspelt",
			"package m\nfn k(x: Int?, n: Int) -> Int {\n  if x == none {\n    return n\n  }\n  return x + n\n}\n",
			unknownName, []string{"zzn", "zzx", "zzn", "zzn"}},
	}, false)
}

// literalFields writes no Int into a dependent value, which verification judges (TYPES.md §6.2, §11.5, §11.6).
func TestLiteralFieldsSkipDependentValues(t *testing.T) {
	const head = "package m\nenum G { a, b }\nrecord K { g: G }\nlet ks: table K = {\n  x { g: a }\n}\n" +
		"type T(k: K) = match k.g {\n  a => String(1..)\n  b => Int\n}\n"
	checkSiteCases(t, []siteCase{
		{"TYPES.md §6.2, §11.5, §11.6: no string of a dependent map's literal, optional or not",
			head + "let d: {k in ks: T(k)?} = { x: \"w\" }\nlet e: {k in ks: T(k)} = { x: \"u\" }\nrecord R { s: String }\nlet r: R = { s: \"y\" }\n",
			literalFields(isString, "1"), []string{`"y"`}},
		{"TYPES.md §11.4, §11.5: no string inside a dependent field's value",
			head + "record R {\n  m: {k in ks: T(k)}\n  s: String\n}\nlet r: R = { m: { x: \"v\" }, s: \"y\" }\n",
			literalFields(isString, "1"), []string{`"y"`}},
	}, true)
}

// callConstant calls no constant an emit's options name: they are no expressions (CODEGEN.md §2.1, SHELL.md SH-04).
func TestCallConstantSkipsEmitOptions(t *testing.T) {
	checkSiteCases(t, []siteCase{{
		"CODEGEN.md §2.1, SHELL.md SH-04: a constant in a values list is no call site, one in a let's value is",
		"package m\nconst C = 1\nconst D = 2\nlet v: Int = D\nemit env { out: \"o/app.env\", values: [C, v] }\nemit bash { out: \"o/app.sh\", values: [C, D] }\n",
		callConstant, []string{"D"},
	}}, true)
}

// emitOut writes its path, which names no file, into no out that must name one (CODEGEN.md §2.1, SHELL.md SH-02).
func TestEmitOutSkipsFileNamedTargets(t *testing.T) {
	checkSiteCases(t, []siteCase{{
		"WIRE.md §2, §2.1, SHELL.md SH-02: only the go emit's out is replaced",
		"package m\nlet v: Int = 1\nemit go { out: \"o/\", package: \"m\" }\nemit ts { out: \"o/m.ts\" }\n" +
			"emit bash { out: \"o/m.sh\" }\nemit env { out: \"o/m.env\" }\n",
		emitOut(`"@nowhere/zz/"`), []string{`"o/"`},
	}}, true)
}

// bitsPackage fills a @json(bits) field with two members of its @codes enum.
const bitsPackage = `/// Bits.
package features.zzm

/// A permission.
enum Perm @codes(UInt32) { read = 1, write = 2, admin = 4 }

/// A holder.
record Holder {
  /// Its permissions.
  perms: [Perm] where it.isUnique() = [] @json(bits)
}

/// One.
let holder: Holder = { perms: [read, write] }

emit json { out: "out/data/" }
`

// E3102 is soft, so a bits list of two members sharing a code is still verified (EVALUATION.md §7.1, WIRE.md §5.3).
func TestCodeTwiceAcceptsBitsCascade(t *testing.T) {
	p, tg := shapesProject(t, bitsPackage)
	ops := typesOperators()
	i := slices.IndexFunc(ops, func(o operator) bool { return o.code == diag.E3102.Def().Code })
	r := run{pkgs: []string{tg.pkg}}
	if base := progen.Run(t.Context(), p, progen.RunOptions{Packages: r.pkgs, Roots: exampleRoots()}); len(base.Findings) > 0 {
		t.Fatalf("fixture is not clean: %s", describe(base.Findings))
	}
	sites := ops[i].sites(tg)
	if len(sites) != 2 {
		t.Fatalf("%d sites, want write and admin given read's code", len(sites))
	}
	for _, s := range sites {
		s.Path = tg.path
		m, err := s.Mutate(p)
		if err != nil {
			t.Fatal(err)
		}
		if v := judge(ops[i], r, m.At, m.Project, nil); v.Kind != "" {
			t.Errorf("%s: %s", v.Kind, v.Text)
		}
	}
}
