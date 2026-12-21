package check_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// cTarget and cHeader are the C target's word and its header option (CODEGEN.md §2.1, §8a.1 CS-02).
const (
	cTarget = check.TargetC
	cHeader = check.OptCHeader
)

// cLet is a public let every emit c below can select.
const cLet = "/// Port.\nlet port: Int = 8080\n\n"

// cModes are the modes of the C target, as E8009 mode lists them (CODEGEN.md §2.1).
var cModes = []string{check.ModeBaked, check.ModeEmbedded, check.ModeData, check.ModeTypes}

// cCase is one package's source and the findings check gives it.
type cCase struct {
	name, pkg, src string
	want           []findingAt
}

// checkPackageSource checks src as the one file of the package pkg, under the examples' project, and returns every finding.
func checkPackageSource(t *testing.T, pkg, src string) []diag.Finding {
	t.Helper()
	set := &source.FileSet{}
	dir := strings.ReplaceAll(pkg, ".", "/")
	f, err := set.Add(dir+"/x.canon", "/"+dir+"/x.canon", []byte("package "+pkg+"\n\n"+src))
	if err != nil {
		t.Fatal(err)
	}
	bags := check.Bags{pkg: diag.NewBag(set, pkg)}
	file := syntax.Parse(f, syntax.FileSource, bags[pkg])
	check.Check(context.Background(), exampleProject(), []*syntax.File{file}, bags, literalFolder{})
	return bags[pkg].Findings()
}

// runCCases checks each case and compares its findings' messages with want's.
func runCCases(t *testing.T, cases []cCase) {
	t.Helper()
	for _, c := range cases {
		pkg := c.pkg
		if pkg == "" {
			pkg = "a"
		}
		got := findingMessages(checkPackageSource(t, pkg, c.src))
		if want := distinctMessages(t, c.want); !slices.Equal(got, want) {
			t.Errorf("%s: findings\n%q\nwant\n%q", c.name, got, want)
		}
	}
}

// distinctMessages are the messages of want, each reported at a span of its own so that a finding expected twice is counted twice, sorted.
func distinctMessages(t *testing.T, want []findingAt) []string {
	t.Helper()
	set := &source.FileSet{}
	src, err := set.Add("m.canon", "/m.canon", []byte("package m\n"+strings.Repeat("\n", len(want))))
	if err != nil {
		t.Fatal(err)
	}
	bag := diag.NewBag(set, "m")
	for i, w := range want {
		w(source.Span{File: src.ID, Start: source.Pos(i), End: source.Pos(i + 1)}).Report(bag)
	}
	return findingMessages(bag.Findings())
}

// cKind is E8009 kind for the option of an emit c.
func cKind(option string, k diag.Kind) findingAt {
	return atKind(option, cTarget, k)
}

// CODEGEN.md §2.1 (the c row, Typing of the options), §8a.1 CS-02, DECISIONS 721, 734: emit c takes out, mode, values, prefix and header; data and embedded are accepted here (stage E refuses them as unbuilt); package, namespace and open are E8003 option.
func TestCEmitOptions(t *testing.T) {
	var cases []cCase
	for _, src := range []string{
		"emit c { out: \"@client/a\" }\n",
		"emit c { out: [\"@client/a\", \"@web/a\"] }\n",
		"emit c { out: \"@client/a\", mode: baked }\n",
		"emit c { out: \"@client/a\", mode: types }\n",
		"emit c { out: \"@client/a\", mode: data }\n",
		"emit c { out: \"@client/a\", mode: embedded }\n",
		"emit c { out: \"@client/a\", values: [port] }\n",
		"emit c { out: \"@client/a\", prefix: \"game_core\" }\n",
		"emit c { out: \"@client/a\", header: inline }\n",
		"emit c { out: \"@client/a\", header: stable }\n",
		"emit c { out: \"@client/a\", mode: types, values: [port], prefix: \"Gx\", header: stable }\n",
	} {
		cases = append(cases, cCase{name: "accepted " + src, src: cLet + src})
	}
	cases = append(cases, []cCase{
		{name: "package, namespace and open", src: cLet + "emit c { out: \"@client/a\", package: \"a\", namespace: \"a\", open: [port] }\n",
			want: []findingAt{atTwo(diag.E8003.AtOption, check.OptPackage, cTarget), atTwo(diag.E8003.AtOption, check.OptNamespace, cTarget), atTwo(diag.E8003.AtOption, check.OptOpen, cTarget)}},
		{name: "mode defines", src: cLet + "emit c { out: \"@client/a\", mode: defines }\n",
			want: []findingAt{func(s source.Span) *diag.Builder { return diag.E8009.AtMode(s, check.ModeDefines, cTarget, cModes) }}},
		{name: "no out", src: cLet + "emit c { prefix: \"p\" }\n", want: []findingAt{atTwo(diag.E8009.AtMissing, check.OptOut, cTarget)}},
		{name: "values naming no let", src: cLet + "emit c { out: \"@client/a\", values: [nope] }\n", want: []findingAt{atTwo(diag.E8009.AtValues, "nope", cTarget)}},
		{name: "prefix a number", src: cLet + "emit c { out: \"@client/a\", prefix: 3 }\n", want: []findingAt{cKind(check.OptPrefix, diag.KindConstantString)}},
		{name: "prefix a bare word", src: cLet + "emit c { out: \"@client/a\", prefix: game }\n", want: []findingAt{cKind(check.OptPrefix, diag.KindConstantString)}},
		{name: "prefix interpolated", src: cLet + "emit c { out: \"@client/a\", prefix: \"a{port}\" }\n", want: []findingAt{func(s source.Span) *diag.Builder { return diag.E1132.At(s) }}},
		{name: "prefix twice", src: cLet + "emit c { out: \"@client/a\", prefix: \"p\", prefix: \"q\" }\n", want: []findingAt{atTwo(diag.E8009.AtOptionTwice, check.OptPrefix, cTarget)}},
		{name: "header a string", src: cLet + "emit c { out: \"@client/a\", header: \"inline\" }\n", want: []findingAt{cKind(cHeader, diag.KindHeaderName)}},
		{name: "header a list", src: cLet + "emit c { out: \"@client/a\", header: [inline] }\n", want: []findingAt{cKind(cHeader, diag.KindHeaderName)}},
		{name: "header another word", src: cLet + "emit c { out: \"@client/a\", header: fixed }\n", want: []findingAt{atOne(diag.E8009.AtCHeader, "fixed")}},
		{name: "header Inline", src: cLet + "emit c { out: \"@client/a\", header: Inline }\n", want: []findingAt{atOne(diag.E8009.AtCHeader, "Inline")}},
		{name: "header twice", src: cLet + "emit c { out: \"@client/a\", header: inline, header: stable }\n", want: []findingAt{atTwo(diag.E8009.AtOptionTwice, cHeader, cTarget)}},
		{name: "header on cpp", src: cLet + "emit cpp { out: \"@client/a\", header: inline }\n", want: []findingAt{atTwo(diag.E8003.AtOption, cHeader, check.TargetCpp)}},
	}...)
	runCCases(t, cases)
}

// CODEGEN.md §3.3 CN-01, DECISIONS 722: a written prefix matches ^[A-Za-z][A-Za-z0-9]*(_[A-Za-z0-9]+)*$, is not canon nor begins with canon_, and does not begin with E and a digit or an upper-case letter, nor is, to, str, mem or wcs and a lower-case letter (C17 §7.31).
func TestCPrefixForm(t *testing.T) {
	var cases []cCase
	for _, c := range []struct {
		prefix string
		ok     bool
	}{
		{"a", true}, {"A", true}, {"game_core", true}, {"a1_b2_3", true}, {"Canon", true}, {"canonx", true}, {"canon1", true},
		{"E", true}, {"Ea", true}, {"e1", true}, {"is", true}, {"isX", true}, {"is_a", true}, {"is1", true}, {"To", true},
		{"tO", true}, {"mem", true}, {"str_x", true}, {"wcsX", true}, {"Strings", true},
		{"", false}, {"1a", false}, {"_a", false}, {"a_", false}, {"a__b", false}, {"a-b", false}, {"a b", false}, {"Ä", false}, {"a.b", false},
		{"canon", false}, {"canon_", false}, {"canon_x", false}, {"E1", false}, {"EA", false}, {"E_x", true}, {"Ex", true},
		{"isa", false}, {"tox", false}, {"strings", false}, {"memo", false}, {"wcsx", false}, {"to_", false},
	} {
		var want []findingAt
		if !c.ok {
			want = []findingAt{atOne(diag.E8009.AtCPrefix, c.prefix)}
		}
		cases = append(cases, cCase{name: "prefix " + c.prefix, src: cLet + "emit c { out: \"@client/a\", prefix: \"" + c.prefix + "\" }\n", want: want})
	}
	runCCases(t, cases)
}

// CODEGEN.md §3.3 CN-01, DECISIONS 734: without prefix, the package path with . → _ is judged as a written prefix, at the target word; a written prefix replaces it.
func TestCDefaultPrefix(t *testing.T) {
	emit := "emit c { out: \"@client/a\" }\n"
	runCCases(t, []cCase{
		{name: "game.core", pkg: "game.core", src: emit},
		{name: "game.str: a reserved shape inside the prefix is free", pkg: "game.str", src: emit},
		{name: "strings", pkg: "strings", src: emit, want: []findingAt{atOne(diag.E8009.AtCPrefix, "strings")}},
		{name: "memo", pkg: "memo", src: emit, want: []findingAt{atOne(diag.E8009.AtCPrefix, "memo")}},
		{name: "isle.x", pkg: "isle.x", src: emit, want: []findingAt{atOne(diag.E8009.AtCPrefix, "isle_x")}},
		{name: "canon_x", pkg: "canon_x", src: emit, want: []findingAt{atOne(diag.E8009.AtCPrefix, "canon_x")}},
		{name: "a.b__c", pkg: "a.b__c", src: emit, want: []findingAt{atOne(diag.E8009.AtCPrefix, "a_b__c")}},
		{name: "strings with a prefix", pkg: "strings", src: "emit c { out: \"@client/a\", prefix: \"s\" }\n"},
		{name: "strings with a prefix of another kind", pkg: "strings", src: "emit c { out: \"@client/a\", prefix: s }\n", want: []findingAt{cKind(check.OptPrefix, diag.KindConstantString)}},
		{name: "strings in two emits", pkg: "strings", src: emit + "emit c { out: \"@web/a\", mode: types, prefix: \"s\" }\n", want: []findingAt{atOne(diag.E8009.AtCPrefix, "strings")}},
		{name: "a cpp emit of strings", pkg: "strings", src: "emit cpp { out: \"@client/a\" }\n"},
	})
}

// cPrefixShared is E8002 prefix for package a and prefix p.
func cPrefixShared(p string) findingAt {
	return func(s source.Span) *diag.Builder { return diag.E8002.AtPrefix(s, "a", p) }
}

// CODEGEN.md §2.1 (Several emits of one code target), §8a.1 CS-03, DECISIONS 612, 721, 736: emits c are compared with their prefix (written or default) and header defaulted; two with one prefix are E8002 prefix at the later target word, a prefix CN-01 refuses not compared; the rules run in order, and an emit one refuses is compared no further.
func TestCEmitGroups(t *testing.T) {
	options := func(s source.Span) *diag.Builder { return diag.E8002.AtOptions(s, "a", cTarget) }
	runCCases(t, []cCase{
		{name: "one default prefix", src: "emit c { out: \"@client/a\" }\nemit c { out: \"@web/a\", mode: types }\n", want: []findingAt{cPrefixShared("a")}},
		{name: "one written prefix", src: "emit c { out: \"@client/a\", prefix: \"p\" }\nemit c { out: \"@web/a\", mode: types, prefix: \"p\" }\n", want: []findingAt{cPrefixShared("p")}},
		{name: "a written prefix equal to the default", src: "emit c { out: \"@client/a\", mode: types }\nemit c { out: \"@web/a\", prefix: \"a\" }\n", want: []findingAt{cPrefixShared("a")}},
		{name: "two prefixes", src: "emit c { out: \"@client/a\", prefix: \"p\" }\nemit c { out: \"@web/a\", prefix: \"q\" }\n"},
		{name: "a written prefix beside the default", src: "emit c { out: \"@client/a\" }\nemit c { out: \"@web/a\", prefix: \"q\" }\n"},
		{name: "the same options", src: "emit c { out: \"@client/a\", prefix: \"p\" }\nemit c { out: \"@web/a\", prefix: \"p\" }\n", want: []findingAt{options}},
		{name: "header written inline is the default", src: "emit c { out: \"@client/a\", header: inline }\nemit c { out: \"@web/a\" }\n", want: []findingAt{options}},
		{name: "headers differ, one prefix", src: "emit c { out: \"@client/a\", header: inline }\nemit c { out: \"@web/a\", header: stable }\n", want: []findingAt{cPrefixShared("a")}},
		{name: "three emits, the second refused by options", src: "emit c { out: \"@client/a\" }\nemit c { out: \"@web/a\" }\nemit c { out: \"@source/a\", mode: types, prefix: \"q\" }\n", want: []findingAt{options}},
		{name: "a shared root", src: "emit c { out: \"@client/a\" }\nemit c { out: \"@client/b\", mode: types }\n",
			want: []findingAt{func(s source.Span) *diag.Builder {
				return diag.E8002.AtRoot(s, "@client/a", "@client/b", "client", cTarget)
			}}},
		{name: "a c and a cpp emit", src: "emit c { out: \"@client/a\" }\nemit cpp { out: \"@web/a\" }\n"},
		{name: "a header of another kind is not compared", src: "emit c { out: \"@client/a\", header: \"x\" }\nemit c { out: \"@web/a\", mode: types, prefix: \"q\" }\n", want: []findingAt{cKind(cHeader, diag.KindHeaderName)}},
		{name: "an unknown header is not compared", src: "emit c { out: \"@client/a\", header: x, prefix: \"q\" }\nemit c { out: \"@web/a\", prefix: \"q\" }\n", want: []findingAt{atOne(diag.E8009.AtCHeader, "x"), cPrefixShared("q")}},
		{name: "a written prefix CN-01 refuses is not compared (DECISIONS 736)", src: "emit c { out: \"@client/a\", prefix: \"1x\" }\nemit c { out: \"@web/a\", mode: types, prefix: \"1x\" }\n",
			want: []findingAt{atOne(diag.E8009.AtCPrefix, "1x"), atOne(diag.E8009.AtCPrefix, "1x")}},
		{name: "a default prefix CN-01 refuses is not compared (DECISIONS 736)", pkg: "strings", src: "emit c { out: \"@client/a\" }\nemit c { out: \"@web/a\", mode: types }\n",
			want: []findingAt{atOne(diag.E8009.AtCPrefix, "strings"), atOne(diag.E8009.AtCPrefix, "strings")}},
	})
}
