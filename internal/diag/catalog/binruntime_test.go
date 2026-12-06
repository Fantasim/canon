package catalog

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// tsOnlyForTest is the five TypeScript-only variants of ADR-0028 §9.2, until §1.6 names them.
var tsOnlyForTest = []string{"headShort", "wholeFile", "notAttached", "attachLength", "fetchLength"}

// binTemplates are E8154's templates by variant, from the spec itself.
func binTemplates(t *testing.T, c *Catalog) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, code := range c.Codes {
		if code.ID != "E8154" {
			continue
		}
		for _, m := range code.Messages {
			out[m.Variant] = m.Template
		}
	}
	if len(out) == 0 {
		t.Fatal("E8154 has no messages")
	}
	return out
}

// helperText is a runtime helper text holding the variants' templates in one refusal function.
func helperText(open, closing string, templates []string) string {
	var sb strings.Builder
	sb.WriteString(open)
	for _, tpl := range templates {
		sb.WriteString("\tcase: " + literalCall(tpl) + "\n")
	}
	sb.WriteString(closing)
	return sb.String()
}

func literalCall(tpl string) string { return `emit("` + tpl + `")` }

// expectedSet is the variants §1.6 gives a helper, written out independently of the checker.
func expectedSet(c *Catalog, tsOnly []string, ts bool) []string {
	var out []string
	for _, code := range c.Codes {
		if code.ID != "E8154" {
			continue
		}
		for _, m := range code.Messages {
			site := slices.ContainsFunc(m.Args, func(a Arg) bool { return a.Name == "site" })
			five := slices.Contains(tsOnly, m.Variant)
			if !site && m.Variant != "noValue" && (!five || ts) {
				out = append(out, m.Variant)
			}
		}
	}
	return out
}

type helperKind struct {
	file, open, closing string
	ts                  bool
}

var helperKinds = map[string]helperKind{
	"go":  {"go/runtime/rt.go.txt", "func binFail(file string) {\n", "}\n", false},
	"cpp": {"cpp/runtime/canon_runtime_bin.h.txt", "namespace canon::bin {\ntemplate <typename... A> bool Fail(Refusal& r, uint64_t offset, const char* tmpl, A&&... args) {\n", "}\n}\n", false},
	"ts":  {"ts/runtime/bin.ts.txt", "function canonBinFail(v: number): never {\n", "}\n", true},
}

func runtimeFS(file, text string) fstest.MapFS {
	return fstest.MapFS{file: &fstest.MapFile{Data: []byte(text)}}
}

func specWithFive(t *testing.T) *Catalog {
	t.Helper()
	c := parseSpec(t)
	c.BinTSOnly = slices.Clone(tsOnlyForTest)
	return c
}

// ERRORS.md §2.1: a helper holds exactly the variants of §1.6; a missing or extra one fails.
func TestCheckRuntimeBinaryHelperSets(t *testing.T) {
	c := specWithFive(t)
	tpls := binTemplates(t, c)
	for _, name := range slices.Sorted(maps.Keys(helperKinds)) {
		k := helperKinds[name]
		want := expectedSet(c, tsOnlyForTest, k.ts)
		texts := func(variants []string) []string {
			out := make([]string, 0, len(variants))
			for _, v := range variants {
				out = append(out, tpls[v])
			}
			return out
		}
		t.Run(name+" exact", func(t *testing.T) {
			if err := c.CheckRuntime(runtimeFS(k.file, helperText(k.open, k.closing, texts(want)))); err != nil {
				t.Error(err)
			}
		})
		t.Run(name+" missing", func(t *testing.T) {
			err := c.CheckRuntime(runtimeFS(k.file, helperText(k.open, k.closing, texts(want[1:]))))
			if !errors.Is(err, errRuntime) {
				t.Errorf("got %v, want %v", err, errRuntime)
			}
		})
		extra := "noValue"
		if k.ts {
			extra = "unknownValue"
		}
		t.Run(name+" extra", func(t *testing.T) {
			err := c.CheckRuntime(runtimeFS(k.file, helperText(k.open, k.closing, texts(append(slices.Clone(want), extra)))))
			if !errors.Is(err, errRuntime) {
				t.Errorf("got %v, want %v", err, errRuntime)
			}
		})
	}
	goFive := helperKinds["go"]
	err := c.CheckRuntime(runtimeFS(goFive.file, helperText(goFive.open, goFive.closing,
		append(slices.Clone(expectedSetTexts(c, tpls, false)), tpls["headShort"]))))
	if !errors.Is(err, errRuntime) {
		t.Errorf("a Go helper holding a TypeScript-only variant: got %v", err)
	}
}

func expectedSetTexts(c *Catalog, tpls map[string]string, ts bool) []string {
	var out []string
	for _, v := range expectedSet(c, tsOnlyForTest, ts) {
		out = append(out, tpls[v])
	}
	return out
}

// ERRORS.md §2.1: a refusal call or k<Variant> constant holding a non-E8154 literal fails.
func TestCheckRuntimeBinaryLiterals(t *testing.T) {
	c := specWithFive(t)
	tpls := binTemplates(t, c)
	tests := map[string]string{
		"go call":       `binFail("not a template")`,
		"cpp call":      `canon::bin::Fail("{file}: boom");`,
		"ts call":       "canonBinFail(`{file}: byte {offset}: boom`);",
		"multi-line":    "binFail(1,\n  \"x\")",
		"cpp constant":  `namespace text { constexpr const char* kKeyRepeat = "{file}: byte {offset}: another text"; }`,
		"one of two":    `binFail("` + tpls["keyRepeat"] + `", "other")`,
		"near template": `binFail("` + tpls["keyRepeat"] + `.")`,
	}
	for _, name := range slices.Sorted(maps.Keys(tests)) {
		t.Run(name, func(t *testing.T) {
			err := c.CheckRuntime(runtimeFS("cpp/runtime/x.h.txt", tests[name]))
			if !errors.Is(err, errRuntime) {
				t.Errorf("got %v, want %v", err, errRuntime)
			}
		})
	}
	ok := map[string]string{
		"go call":      `binFail("` + tpls["keyRepeat"] + `")`,
		"cpp constant": `constexpr const char* kKeyRepeat = "` + tpls["keyRepeat"] + `";`,
		"no literal":   "binFail(kind, offset)",
		"other const":  `constexpr int kMaxDepth = 512; constexpr const char* kOther = "plain";`,
	}
	for _, name := range slices.Sorted(maps.Keys(ok)) {
		t.Run("accepts "+name, func(t *testing.T) {
			if err := c.CheckRuntime(runtimeFS("cpp/runtime/x.h.txt", ok[name])); err != nil {
				t.Error(err)
			}
		})
	}
}

// ERRORS.md §2.1: a runtime text that defines no refusal function is not checked.
func TestCheckRuntimeBinaryDefinitionless(t *testing.T) {
	c := specWithFive(t)
	for _, text := range []string{"", "func other() {}\n", `Fail("E4101", "integer overflow in +")`} {
		if err := c.CheckRuntime(runtimeFS("go/runtime/rt.go.txt", text)); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
}

// ADR-0028 §9.2 Decision 3: without §1.6's paragraph naming the five, the set check is not made.
func TestCheckRuntimeBinaryWithoutTheFiveList(t *testing.T) {
	c := parseSpec(t)
	c.BinTSOnly = nil
	k := helperKinds["go"]
	if err := c.CheckRuntime(runtimeFS(k.file, helperText(k.open, k.closing, nil))); err != nil {
		t.Error(err)
	}
}

// ERRORS.md §1.6: the five TypeScript-only variants are read from their paragraph, however it wraps.
func TestParseBinTSOnly(t *testing.T) {
	doc, plan := readSpec(t)
	paragraph := "\nBinary data readers. The TypeScript helper units hold the five TypeScript-only variants (`headShort`,\n" +
		"`wholeFile`, `notAttached`,\n`attachLength`, `fetchLength`), which only a TypeScript reader meets.\n"
	c, err := Parse([]byte(doc+paragraph), plan)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.BinTSOnly, tsOnlyForTest) {
		t.Errorf("got %v, want %v", c.BinTSOnly, tsOnlyForTest)
	}
	if got := parseBinTSOnly([]byte("no paragraph")); got != nil {
		t.Errorf("got %v, want none", got)
	}
}

// ERRORS.md §2.1: where canon::bin::Fail is defined, a bare Fail( is a refusal call; other names are not.
func TestCheckRuntimeBinaryBareFail(t *testing.T) {
	c := specWithFive(t)
	tpls := binTemplates(t, c)
	k := helperKinds["cpp"]
	body := helperText(k.open, k.closing, expectedSetTexts(c, tpls, false))
	if err := c.CheckRuntime(runtimeFS(k.file, body+`bool f() { return Fail(r, off, "boom"); }`)); !errors.Is(err, errRuntime) {
		t.Errorf("a bare Fail with a non-template literal: got %v", err)
	}
	for _, call := range []string{
		`return Fail(r, off, text::kKeyRepeat);`,
		`return Fail(r, off, "` + tpls["keyRepeat"] + `");`,
		`return x.Fail(r, "boom");`,
		`return p->Fail(r, "boom");`,
		`return other::Fail(r, "boom");`,
		`return TryFail(r, "boom");`,
		`return Fail(r, off, /* "no" */ text::kKeyRepeat); // it's fine`,
	} {
		if err := c.CheckRuntime(runtimeFS(k.file, body+"bool f() { "+call+" }\n")); err != nil {
			t.Errorf("%s: %v", call, err)
		}
	}
	if err := c.CheckRuntime(runtimeFS("cpp/runtime/y.h.txt", `bool f() { return Fail(r, off, "boom"); }`)); err != nil {
		t.Errorf("a text without the definition: %v", err)
	}
}

// ERRORS.md §1.6: only canon::bin::Fail escapes the (code, text) pair check, not another qualified Fail.
func TestCheckRuntimeQualifiedFailStillChecked(t *testing.T) {
	c := parseSpec(t)
	if err := c.CheckRuntime(runtimeFS("cpp/runtime/z.h.txt", `canon::Fail("E9999", "x");`)); !errors.Is(err, errRuntime) {
		t.Errorf("an unlisted pair behind canon::: got %v", err)
	}
	if err := c.CheckRuntime(runtimeFS("cpp/runtime/z.h.txt", `canon::Fail("E4101", "integer overflow in +");`)); err != nil {
		t.Errorf("a listed pair behind canon::: %v", err)
	}
}

// ERRORS.md §1.6: the list of the five holds exactly five names, each an E8154 variant.
func TestParseRefusesABadTSOnlyList(t *testing.T) {
	doc, plan := readSpec(t)
	for _, c := range []struct{ name, list string }{
		{"four", "(`headShort`, `wholeFile`, `notAttached`, `attachLength`)"},
		{"six", "(`headShort`, `wholeFile`, `notAttached`, `attachLength`, `fetchLength`, `kind`)"},
		{"unknown", "(`headShort`, `wholeFile`, `notAttached`, `attachLength`, `nope`)"},
		{"empty", "()"},
	} {
		t.Run(c.name, func(t *testing.T) {
			bad := "five TypeScript-only variants " + c.list
			text := reBinTSOnly.ReplaceAllLiteralString(doc, bad)
			if text == doc {
				text = doc + "\nthe " + bad + " end.\n"
			}
			_, err := Parse([]byte(text), plan)
			if !errors.Is(err, errBinTSOnly) {
				t.Errorf("got %v, want %v", err, errBinTSOnly)
			}
		})
	}
}
