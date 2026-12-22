package catalog

import (
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// tsOnlyForTest is the five TypeScript-only variants of ADR-0028 §9.2, written out here.
var tsOnlyForTest = []string{"headShort", "wholeFile", "notAttached", "attachLength", "fetchLength"}

// cOnlyForTest is the one C-only variant of ADR-0031 §6.1, written out here.
var cOnlyForTest = []string{"scratch"}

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
			if !site && m.Variant != "noValue" && (!five || ts) && !slices.Contains(cOnlyForTest, m.Variant) {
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
	c.BinCOnly = slices.Clone(cOnlyForTest)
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

// ERRORS.md §1.6: the five TypeScript-only variants are read from their sentence, however it wraps.
func TestParseBinTSOnly(t *testing.T) {
	doc, plan := readSpec(t)
	wrapped := "five\nTypeScript-only\nvariants\n(`headShort`,\n`wholeFile`, `notAttached`,\n`attachLength`, `fetchLength`)"
	c, err := Parse([]byte(reBinTSOnly.ReplaceAllLiteralString(doc, wrapped)), plan)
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
		{"one unquoted", "(`headShort`, `wholeFile`, `notAttached`, `attachLength`, `fetchLength`, nope)"},
		{"a second sentence", "(`headShort`, `wholeFile`, `notAttached`, `attachLength`, `fetchLength`); five TypeScript-only variants (`kind`)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			bad := "five TypeScript-only variants " + c.list
			text := reBinTSOnly.ReplaceAllLiteralString(doc, bad)
			if text == doc {
				text = doc + "\nthe " + bad + " end.\n"
			}
			_, err := Parse([]byte(text), plan)
			if !errors.Is(err, errBinTSOnly) || !strings.Contains(err.Error(), "TypeScript-only variants") {
				t.Errorf("got %v, want %v", err, errBinTSOnly)
			}
		})
	}
}

// ERRORS.md §1.6: no Go, C++ or TypeScript helper holds the C-only variant.
func TestCheckRuntimeBinaryRefusesTheCOnlyVariant(t *testing.T) {
	c := specWithFive(t)
	tpls := binTemplates(t, c)
	for _, name := range slices.Sorted(maps.Keys(helperKinds)) {
		k := helperKinds[name]
		t.Run(name, func(t *testing.T) {
			texts := append(expectedSetTexts(c, tpls, k.ts), tpls["scratch"])
			err := c.CheckRuntime(runtimeFS(k.file, helperText(k.open, k.closing, texts)))
			if !errors.Is(err, errRuntime) || !strings.Contains(err.Error(), "does not give it: scratch") {
				t.Errorf("got %v, want an extra scratch", err)
			}
		})
	}
}

// ERRORS.md §1.6, ADR-0031 §6.1: a C helper holds the site-less variants and scratch, none of the TypeScript-only ones.
func TestWantedSetC(t *testing.T) {
	c := specWithFive(t)
	b, ok := c.binTextsOf()
	if !ok {
		t.Fatal("no E8154")
	}
	got := slices.Sorted(slices.Values(b.wantedSet(false, true)))
	want := append(expectedSet(c, tsOnlyForTest, false), cOnlyForTest...)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// ERRORS.md §1.6: the C-only variant is read from its sentence, however it wraps.
func TestParseBinCOnly(t *testing.T) {
	c := parseSpec(t)
	if !slices.Equal(c.BinCOnly, cOnlyForTest) {
		t.Errorf("the spec: got %v, want %v", c.BinCOnly, cOnlyForTest)
	}
	wrapped := "The C helper also holds one\nC-only\nvariant\n(`scratch`), which only a C reader meets."
	if got := parseBinCOnly([]byte(wrapped)); !slices.Equal(got, cOnlyForTest) {
		t.Errorf("wrapped: got %v, want %v", got, cOnlyForTest)
	}
}

// ERRORS.md §2.1: a list absent beside the other, or not matched, is refused as that list.
func TestParseRefusesAMissingList(t *testing.T) {
	doc, plan := readSpec(t)
	for _, c := range []struct {
		name, sentence string
		re             *regexp.Regexp
		want           error
		list           string
	}{
		{"C absent", "no such sentence", reBinCOnly, errBinCOnly, "C-only variants"},
		{"C other count", "two C-only variants (`scratch`, `kind`)", reBinCOnly, errBinCOnly, "C-only variants"},
		{"C capital", "One C-only variant (`scratch`)", reBinCOnly, errBinCOnly, "C-only variants"},
		{"C no parenthesis", "one C-only variant, `scratch`", reBinCOnly, errBinCOnly, "C-only variants"},
		{"TypeScript absent", "no such sentence", reBinTSOnly, errBinTSOnly, "TypeScript-only variants"},
	} {
		t.Run(c.name, func(t *testing.T) {
			text := c.re.ReplaceAllLiteralString(doc, c.sentence)
			if text == doc {
				t.Fatal("the sentence was not replaced")
			}
			_, err := Parse([]byte(text), plan)
			if !errors.Is(err, c.want) || !strings.Contains(err.Error(), c.list) {
				t.Errorf("got %v, want %v naming %s", err, c.want, c.list)
			}
		})
	}
}

// ERRORS.md §2.1: a document with neither sentence stays accepted.
func TestParseAcceptsNeitherList(t *testing.T) {
	doc, plan := readSpec(t)
	text := reBinCOnly.ReplaceAllLiteralString(reBinTSOnly.ReplaceAllLiteralString(doc, "none"), "none")
	c, err := Parse([]byte(text), plan)
	if err != nil || c.BinTSOnly != nil || c.BinCOnly != nil {
		t.Errorf("got %v", err)
	}
}

// ERRORS.md §1.6: the C-only list holds exactly one name, an E8154 variant.
func TestParseRefusesABadCOnlyList(t *testing.T) {
	doc, plan := readSpec(t)
	for _, c := range []struct{ name, list string }{
		{"two", "(`scratch`, `kind`)"},
		{"unknown", "(`nope`)"},
		{"empty", "()"},
		{"unquoted", "(scratch)"},
		{"one unquoted", "(`scratch`, nope)"},
		{"a second sentence", "(`scratch`); one C-only variant (`kind`)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			text := reBinCOnly.ReplaceAllLiteralString(doc, "one C-only variant "+c.list)
			if text == doc {
				t.Fatal("the sentence was not replaced")
			}
			if _, err := Parse([]byte(text), plan); !errors.Is(err, errBinCOnly) || !strings.Contains(err.Error(), "C-only variants") {
				t.Errorf("got %v, want %v", err, errBinCOnly)
			}
		})
	}
}
