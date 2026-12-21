package cruntime

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The files a keyword proof compiles, and what a compiler prints for an error on a line.
const (
	keywordsC    = "keywords.c"
	keywordsCxx  = "keywords.cpp"
	controlsC    = "controls.c"
	controlsCxx  = "controls.cpp"
	declareFmt   = "int %s = 0;\n"
	std23        = "-std=c23"
	std20        = "-std=c++20"
	gccAllErrors = "-fmax-errors=0"
	clangAll     = "-ferror-limit=0"
)

// controlWords are no keywords of their language, so they declare a variable: C's asm (an extension word, not ISO C23's), C++20's identifiers with special meaning ([lex.name] Table 4) and its module words.
var controlWords = map[string][]string{
	controlsC:   {"asm", "fortran"},
	controlsCxx: {"final", "override", "import", "module"},
}

// keywordProof is one compiler and language a word list is proved against.
type keywordProof struct {
	compiler, std, file string
	words               func() []string
}

// ISO/IEC 9899:2024 §6.4.1 and ISO/IEC 14882:2020 [lex.key] (CODEGEN.md §3.4 CN-06, §3.5 CN-08; DECISIONS 722): gcc and clang at -std=c23 refuse every word of C23Keywords as a variable's name, and g++ and clang++ at -std=c++20 every word of Cpp20Keywords; the control words of each language, which are no keywords, are accepted.
func TestKeywordsAreTheCompilers(t *testing.T) {
	t.Parallel()
	for _, p := range []keywordProof{
		{gccName, std23, keywordsC, C23Keywords},
		{clangName, std23, keywordsC, C23Keywords},
		{gxxName, std20, keywordsCxx, Cpp20Keywords},
		{clangxxName, std20, keywordsCxx, Cpp20Keywords},
	} {
		t.Run(p.compiler, func(t *testing.T) {
			t.Parallel()
			proveKeywords(t, p)
		})
	}
}

// proveKeywords compiles one declaration per word, each on its own line, and requires an error on every line; then the controls compile.
func proveKeywords(t *testing.T, p keywordProof) {
	t.Helper()
	path := tool(t, p.compiler)
	dir := t.TempDir()
	words := p.words()
	writeFile(t, filepath.Join(dir, p.file), declarations(words))
	limit := gccAllErrors
	if strings.HasPrefix(filepath.Base(p.compiler), clangName) {
		limit = clangAll
	}
	out, err := cc(dir, path, p.std, limit, syntaxOnly, p.file)
	if err == nil {
		t.Fatalf("%s compiled every keyword as a name", p.file)
	}
	refused := regexp.MustCompile(regexp.QuoteMeta(p.file) + `:(\d+):\d+: error`)
	lines := map[int]bool{}
	for _, m := range refused.FindAllStringSubmatch(out, -1) {
		n, _ := strconv.Atoi(m[1])
		lines[n] = true
	}
	for i, w := range words {
		if !lines[i+1] {
			t.Errorf("%s %s accepts %s as a name: no keyword", p.compiler, p.std, w)
		}
	}
	control := controlsC
	if p.file == keywordsCxx {
		control = controlsCxx
	}
	writeFile(t, filepath.Join(dir, control), declarations(controlWords[control]))
	mustCC(t, dir, path, p.std, syntaxOnly, control)
	if overlap := slices.DeleteFunc(slices.Clone(controlWords[control]), func(w string) bool { return !slices.Contains(words, w) }); len(overlap) > 0 {
		t.Errorf("control words %v are in the keyword list", overlap)
	}
}

// declarations is one int variable per word, a line each.
func declarations(words []string) string {
	var b strings.Builder
	for _, w := range words {
		fmt.Fprintf(&b, declareFmt, w)
	}
	return b.String()
}
