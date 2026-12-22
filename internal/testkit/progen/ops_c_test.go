package progen_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/progen"
)

const (
	cTarget      = "c"
	cBadPrefix   = `"9x"`
	cBadHeader   = "zzfixed"
	cLibPrefix   = `"SIZE"`
	cLongLen     = 4096 // one byte past C99's 4,095 bytes of a string literal
	cCopyUser    = "zzq"
	cCopyFocus   = "emit c"
	cProjectName = "package "
)

// cCase is one refusal of the C target: its operator and the words its variant's message holds, which tell it from the code's other variants.
type cCase struct {
	op   operator
	says string
}

// cCases are the codes and variants emit c adds (CODEGEN.md §8a.9, ADR-0030 §7.2).
func cCases() []cCase {
	refused := func(kind, says string, sites func(target) []progen.Site) cCase {
		o := op(diag.E8019.Def().Code, "CODEGEN.md §8a.9 ("+kind+")", sites)
		o.cascade = []string{string(diag.W1640.Def().Code)} // the value the site adds has no menu where the package has menus
		return cCase{o, says}
	}
	e8005 := op(diag.E8005.Def().Code, "CODEGEN.md §3.5 CN-08 (two C names, one scope)", cOnly(cCollision))
	e8005.cascade = []string{string(diag.W1003.Def().Code)} // ZzA_B is no UpperCamel name, and only an _ joins to the clash
	copyMix := op(diag.E8004.Def().Code, "CODEGEN.md §2.8 (copyMix)", cTwoCopies)
	return []cCase{
		{op(diag.E8002.Def().Code, "CODEGEN.md §8a.1 (one prefix, two emits c)", cSecondEmit), "two emits c with prefix"},
		{copyMix, "two C types for one Canon type"},
		{e8005, "c: "},
		{op(diag.E8009.Def().Code, "CODEGEN.md §3.3 CN-01 (prefix)", cOption("prefix", cBadPrefix)), "invalid prefix"},
		{op(diag.E8009.Def().Code, "CODEGEN.md §8a.3 CS-05 (header)", cOption("header", cBadHeader)), "invalid header"},
		{op(diag.E8011.Def().Code, "CODEGEN.md §3.5 CN-08 (a C keyword)", cDecl("/// Qualifiers.\nenum ZzQual @cpp(defines: \"\") {\n  /// A member.\n  ", "restrict", "\n}")), "C or C++ keyword or a reserved name"},
		{op(diag.E8011.Def().Code, "CODEGEN.md §3.5 CN-08 (a C library name)", cLibraryName), "name of the C library"},
		refused("CTranslatedFn", "a translated function", cDecl("/// Twice.\nexport fn ", "zzTwice", "(n: Int) -> Int { return n * 2 }")),
		refused("CInputField", "an input field", cNoTS(cDecl("/// Settings.\nrecord ZzIn {\n  /// A key.\n  ", "key", ": input String? from env \"ZZ_KEY\"\n}\n\n/// The settings.\nlet zzIn: ZzIn = {}"))),
		refused("CLongString", "4,095 bytes", cDecl("/// Long.\nconst ", "ZZ_LONG", fmt.Sprintf(" = %q", strings.Repeat("z", cLongLen)))),
		refused("CStructuredConstant", "structured elements", cDecl("/// Nest.\nconst ", "ZZ_NEST", " = [[1]]")),
		refused("CRefNoId", "no C id type", cDecl("/// A thing.\nrecord ZzThing {\n  /// Its number.\n  n: Int\n}\n\n/// The things.\nlet zzThings: [ZzThing] keyed by n = [{ n: 1 }]\n\n/// The first.\nexport fn ", "zzFirst", "() -> ref zzThings { return zzThings[1] }")),
	}
}

// cOperators are cCases' operators, part of the catalogue.
func cOperators() []operator {
	var out []operator
	for _, c := range cCases() {
		out = append(out, c.op)
	}
	return out
}

// CODEGEN.md §8a.9: each C operator has a site in the examples, and every one of its mutants reports its code there and nothing else, in the words of its own variant.
func TestCOperators(t *testing.T) {
	c := examples(t)
	for i, k := range cCases() {
		t.Run(fmt.Sprintf("%s_%d", k.op.code, i), func(t *testing.T) {
			if everySite(t, c, k.op, nil) == 0 {
				t.Fatalf("%s: no site in the examples", k.op.name())
			}
			cVariant(t, c, k)
		})
	}
}

// cVariant fails a case whose first mutant says nothing in its variant's words.
func cVariant(t *testing.T, c *corpus, k cCase) {
	t.Helper()
	p := k.op.placements(c)[0]
	m, err := p.site.Mutate(c.project)
	if err != nil {
		t.Fatal(err)
	}
	out := progen.Run(context.Background(), m.Project, progen.RunOptions{Packages: p.run.pkgs, Roots: exampleRoots()})
	said := func(f progen.Finding) bool { return f.Code == k.op.code && strings.Contains(f.Message, k.says) }
	if !slices.ContainsFunc(out.Findings, said) {
		t.Errorf("%s: no finding says %q: %v", k.op.name(), k.says, out.Findings)
	}
}

// cOnly keeps f's sites in a source file of a package with an emit c and no data mode, whose own rules a new declaration would meet.
func cOnly(f func(target) []progen.Site) func(target) []progen.Site {
	return func(tg target) []progen.Site {
		if !isSource(tg) || len(emitsOf(tg, cTarget)) == 0 || dataMode(tg) {
			return nil
		}
		return f(tg)
	}
}

// cDecl appends before+focus+after to every such file.
func cDecl(before, focus, after string) func(target) []progen.Site {
	return cOnly(func(tg target) []progen.Site { return []progen.Site{appendDecl(tg, before, focus, after)} })
}

// cNoTS keeps f's sites where the package has no ts emit, which refuses an input field on its own (E8104).
func cNoTS(f func(target) []progen.Site) func(target) []progen.Site {
	return func(tg target) []progen.Site {
		if slices.ContainsFunc(peers(tg), func(p target) bool { return len(emitsOf(p, kindTS)) > 0 }) {
			return nil
		}
		return f(tg)
	}
}

// cSecondEmit adds an emit c differing only in its header option and place: one prefix for both.
func cSecondEmit(tg target) []progen.Site {
	ds := emitsOf(tg, cTarget)
	if len(ds) != 1 || option(ds[0], "header") != nil || option(ds[0], "prefix") != nil {
		return nil
	}
	return []progen.Site{appendDecl(tg, "emit ", cTarget, ` { out: "@sovcommon/zzc/", header: stable }`)}
}

// cOption adds option name with value to each emit c that has none; the finding is at the value.
func cOption(name, value string) func(target) []progen.Site {
	return func(tg target) []progen.Site {
		var out []progen.Site
		for _, d := range emitsOf(tg, cTarget) {
			if option(d, name) != nil {
				continue
			}
			_, e := span(tg, d.Options.Items[len(d.Options.Items)-1])
			out = append(out, seq(1, insert(e, ", "+name+": "), insert(e, value)))
		}
		return out
	}
}

// cLibraryName gives the emit c the prefix SIZE and the package a const MAX: SIZE_MAX, a C library name.
func cLibraryName(tg target) []progen.Site {
	var out []progen.Site
	for _, s := range cDecl("/// The most.\nconst ", "MAX", " = 3")(tg) {
		for _, p := range cOption("prefix", cLibPrefix)(tg) {
			out = append(out, seq(len(p.Edits)+s.Focus, append(slices.Clone(p.Edits), s.Edits...)...))
		}
	}
	return out
}

// cCollision declares two enums whose members join to one C name; where a Go emit is, it collides there too.
func cCollision(tg target) []progen.Site {
	return []progen.Site{appendDecl(tg, "/// One.\nenum ZzA {\n  /// A member.\n  B_C\n}\n\n/// Two.\nenum ZzA_B {\n  /// A member.\n  ", "C", "\n}")}
}

// cTwoCopies adds three packages: r with two emits c under two roots, p with one copy that uses r's copy under its root, and q, whose copy under the other root reaches both (CODEGEN.md §2.8, DECISIONS 756 (2)).
func cTwoCopies(tg target) []progen.Site {
	if !isProject(tg) {
		return nil
	}
	q := cProjectName + cCopyUser + "\n\nimport zzp { ZzBadge }\nimport zzr { ZzTone }\n\n/// A holder.\nrecord ZzHolder {\n  /// Its badge.\n  badge: ZzBadge\n  /// Its colour.\n  tone: ZzTone\n}\n\n" + cCopyFocus + ` { out: "@services/zzc/q" }` + "\n"
	at := strings.LastIndex(q, "\"@services/")
	file := cCopyUser + "/" + cCopyUser + canonExt
	s, e := span(tg, tg.file.Project.Name)
	return []progen.Site{{
		Edits: []progen.Edit{mark(tg, s, e)},
		Add: map[string][]byte{
			"zzr/zzr.canon": []byte(cProjectName + "zzr\n\n/// A colour.\nenum ZzTone { red, blue }\n\n" + `emit c { out: "@services/zzc/r", prefix: "rb" }
emit c { out: "@sovcommon/zzc/r", prefix: "rc" }` + "\n"),
			"zzp/zzp.canon": []byte(cProjectName + "zzp\n\nimport zzr { ZzTone }\n\n/// A badge.\nrecord ZzBadge {\n  /// Its colour.\n  tone: ZzTone\n}\n\n" + `emit c { out: "@sovcommon/zzc/p" }` + "\n"),
			file:            []byte(q),
		},
		Packages:  []string{cCopyUser},
		Elsewhere: &progen.Place{Path: file, Region: progen.Region{Start: at, End: at + 1}},
	}}
}
