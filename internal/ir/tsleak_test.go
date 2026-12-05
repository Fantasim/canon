package ir_test

import (
	"slices"
	"testing"

	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
)

// tsLeakFiles are package a, holding a @text fn whose decoded result alone reaches package lib.kinds, with a ts types emit under srv, which decodes it, and a ts baked emit under web, which does not; a's value things is named lib_kinds in TypeScript, the alias lib.kinds is imported under.
var tsLeakFiles = map[string]string{
	"lib/kinds/kinds.canon": "package lib.kinds\n\n/// Kinds.\nenum Kind { one, two }\n\nemit ts { out: \"@srv/kinds.ts\" }\n",
	"a/a.canon": "package a\n\nimport lib.kinds { Kind }\n\n/// Counts by kind.\n@text(\"counts.json\")\nexport fn counts() -> {Kind: Int} { return { one: 1 } }\n\n" +
		"/// Things, named like the alias of lib.kinds.\n@ts(name: \"lib_kinds\")\nlet things: [Int] = [1]\n\n" +
		"emit ts { out: \"@srv/a.ts\", mode: types }\nemit ts { out: \"@web/a.ts\" }\nemit text { out: \"out/a\" }\n",
	"a.things.json": "[1]",
}

// CODEGEN.md §2.8, §3.5, DECISIONS 363, 612: a TypeScript file imports, and its name plan reserves, only the packages it names; the @text results a types-mode emit decodes reach packages for that emit alone. So a's baked file, beside a's types file, neither imports lib.kinds nor reserves its alias lib_kinds, and its value of that name is no E8005, while the types file, which writes no value, imports it.
func TestTSTextReachPerEmit(t *testing.T) {
	w := newWorld(t)
	w.useProject(t, []byte(twoRoots))
	for _, name := range []string{"lib/kinds/kinds.canon", "a/a.canon", "a.things.json"} {
		w.add(t, name, []byte(tsLeakFiles[name]))
	}
	pkgs := w.build(t)
	if out := w.findings(t); len(reFindingCode.FindAllString(out, -1)) > 0 {
		t.Fatalf("findings, want none:\n%s", out)
	}
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "a" })
	if i < 0 {
		t.Fatal("a was not built")
	}
	got := map[ir.Mode]bool{}
	for _, e := range pkgs[i].Emits {
		if e.Target != ir.TargetTS {
			continue
		}
		files, err := tsgen.Generate(ir.CopyOf(w.proj, pkgs[i], e), e)
		if err != nil {
			t.Fatalf("%s: %v", e.Out, err)
		}
		got[e.Mode] = slices.ContainsFunc(importLine.FindAllStringSubmatch(string(files[0].Content), -1), func(m []string) bool { return m[1] == "lib_kinds" })
	}
	if want := map[ir.Mode]bool{ir.ModeTypes: true, ir.ModeBaked: false}; len(got) != len(want) || got[ir.ModeTypes] != want[ir.ModeTypes] || got[ir.ModeBaked] != want[ir.ModeBaked] {
		t.Errorf("imports lib_kinds by mode %v, want %v", got, want)
	}
}
