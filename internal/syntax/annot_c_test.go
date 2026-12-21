package syntax_test

import (
	"strings"
	"testing"
)

// annWordPlaceholder is replaced by the annotation word under test.
const annWordPlaceholder = "WORD"

// CODEGEN.md §3.5 CN-10, GRAMMAR.md §8.3: @c(name: "N") parses at every position @cpp(name: "N") does.
func TestAnnotationCNameParsesWhereCppDoes(t *testing.T) {
	cases := []struct{ name, src string }{
		{"TH record", "package a\n\nrecord R @WORD(name: \"N\") { x: Int }\n"},
		{"TH enum", "package a\n\nenum E @WORD(name: \"N\") { A, B }\n"},
		{"TH variant", "package a\n\nvariant V @WORD(name: \"N\") { a, b }\n"},
		{"FD field", "package a\n\nrecord R { x: Int @WORD(name: \"N\") }\n"},
		{"EM enum member", "package a\n\nenum E { A @WORD(name: \"N\"), B }\n"},
		{"VC variant case", "package a\n\nvariant V { a @WORD(name: \"N\"), b }\n"},
		{"MB method", "package a\n\nrecord R {\n  x: Int\n  @WORD(name: \"N\")\n  fn f(self) -> Int { return 1 }\n}\n"},
		{"TL let", "package a\n\n@WORD(name: \"N\")\nlet t = 1\n"},
		{"TL const", "package a\n\n@WORD(name: \"N\")\nconst t = 1\n"},
		{"TL type", "package a\n\n@WORD(name: \"N\")\ntype T = Int\n"},
		{"TL fn", "package a\n\n@WORD(name: \"N\")\nfn f() -> Int { return 1 }\n"},
	}
	for _, c := range cases {
		for _, word := range []string{"cpp", "c"} {
			t.Run(c.name+" "+word, func(t *testing.T) {
				src := strings.ReplaceAll(c.src, annWordPlaceholder, word)
				_, bag, _ := parseText(t, "a/a.canon", []byte(src))
				if n := len(bag.Findings()); n != 0 {
					t.Errorf("@%s(name:) gave %d findings: %v", word, n, bag.Findings())
				}
			})
		}
	}
}
