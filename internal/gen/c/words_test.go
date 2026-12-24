package cgen_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

// driverTexts start the names of DriverSource's templates, a test program's text (CODEGEN.md §8a.11 CT-02).
const driverTexts = "driver"

var (
	verbPattern  = regexp.MustCompile(`%(\[[0-9]+\])?[sd]u?|"[^"]*"|\b[0-9][0-9A-Za-z]*|#[a-z]+`)
	bareText     = regexp.MustCompile(`(?s)/\*.*?\*/|"(\\.|[^"\\])*"|\b[0-9][0-9A-Za-z.]*`) // a comment, a string or a number
	identPattern = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
)

// code is a template's C code: its comment and directive lines left out (a directive's names are the plan's, through format verbs).
func code(text string) string {
	var kept []string
	for _, l := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(l); !strings.HasPrefix(t, "//") && !strings.HasPrefix(t, "#") {
			kept = append(kept, l)
		}
	}
	return strings.Join(kept, "\n")
}

// DECISIONS 748 (6), CODEGEN.md §3.5 CN-08: every word the C templates write, their format verbs aside, is a C keyword or one of cruntime.Identifiers(), which holds every parameter and local word, so a define of none of them can rewrite generated C; the test driver's templates (driverTexts), which no emit writes, are not generated C.
func TestTemplateWords(t *testing.T) {
	known := map[string]bool{}
	for _, list := range [][]string{cruntime.Identifiers(), cruntime.C23Keywords(), cruntime.Cpp20Keywords()} {
		for _, w := range list {
			known[w] = true
		}
	}
	texts, err := filepath.Glob(filepath.Join("text", "*.txt"))
	if err != nil || len(texts) == 0 {
		t.Fatalf("no template: %v", err)
	}
	var unknown []string
	for _, path := range texts {
		if strings.HasPrefix(filepath.Base(path), driverTexts) {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range identPattern.FindAllString(verbPattern.ReplaceAllString(code(string(data)), ""), -1) {
			if !known[w] && !slices.Contains(unknown, w) {
				unknown = append(unknown, w)
			}
		}
	}
	if len(unknown) > 0 {
		t.Errorf("template words outside canon_c.h's identifiers: %v", unknown)
	}
}

// openParams are the parameters of a data emit's opens, which the plan reserves beside a c data emit (DECISIONS 779 (2)); numbered are the reader's locals and text members, and its places to go on from, a letter or a word and a number, which no scope holds.
var (
	openParams = []string{cruntime.CParamBytes, cruntime.CParamLen, cruntime.CParamScratch, cruntime.CParamScratchBytes, cruntime.CParamNeed, cruntime.CParamErr, cruntime.CParamSnapshot, cruntime.CParamFiles}
	numbered   = regexp.MustCompile(`^(at|back|id|key|set|[inrtvx])[0-9]+$`)
)

// DECISIONS 748 (6), 779 (2), CODEGEN.md §3.5 CN-08: every word of a data emit's header and source, its strings and comments aside, is a C keyword, a word of the C library list, the runtime headers or an open's parameters, a name the plan gives a declaration, a member of a container (781 (2): cruntime.ContainerMembers, every one of which a header writes) or, in the source, a numbered local; the source includes no defines header, whose names could be such a local's.
func TestDataWords(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	known := map[string]bool{}
	for _, list := range [][]string{cruntime.Identifiers(), cruntime.BinIdentifiers(), cruntime.CLibrary(), cruntime.C23Keywords(), cruntime.Cpp20Keywords(), openParams, cruntime.ContainerMembers()} {
		for _, w := range list {
			known[w] = true
		}
	}
	for _, p := range b.pkgs { // a view of one package may be a member of another's
		declaredWords(t, p, known)
	}
	var headers []string
	for _, name := range hostileNames {
		header, source := string(b.c[name+"/"+name+".gen.h"]), string(b.c[name+"/"+name+".gen.c"])
		if strings.Contains(header+source, ".defines.gen.h") {
			t.Errorf("%s includes a defines header", name)
		}
		planned := func(w string) bool {
			prefix, _, _ := strings.Cut(w, "_")
			return known[w] || slices.ContainsFunc(b.pkgs, func(p *ir.Package) bool { return p.Name == prefix })
		}
		unknown := slices.DeleteFunc(wordsOf(header), planned)
		unknown = append(unknown, slices.DeleteFunc(wordsOf(source), func(w string) bool { return planned(w) || numbered.MatchString(w) })...)
		if len(unknown) > 0 {
			t.Errorf("%s: words no list and no plan holds: %v", name, unknown)
		}
		headers = append(headers, header)
	}
	written := wordsOf(strings.Join(headers, "\n"))
	for _, m := range cruntime.ContainerMembers() {
		if !slices.Contains(written, m) {
			t.Errorf("cruntime.ContainerMembers holds %s, which no container has", m)
		}
	}
}

// wordsOf are the identifiers of C text, its comments, strings and numbers aside, sorted and distinct.
func wordsOf(text string) []string {
	return slices.Compact(slices.Sorted(slices.Values(identPattern.FindAllString(bareText.ReplaceAllString(code(text), " "), -1))))
}

// declaredWords adds to known the words of p's header in types mode, which holds every name its plan gives a type, a view's field or a member.
func declaredWords(t *testing.T, p *ir.Package, known map[string]bool) {
	t.Helper()
	e := *cEmit(p)
	e.Mode = ir.ModeTypes
	files, err := cgen.Generate(p, &e)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f.Path, p.Name+".gen.h") {
			for _, w := range identPattern.FindAllString(string(f.Content), -1) {
				known[w] = true
			}
		}
	}
}
