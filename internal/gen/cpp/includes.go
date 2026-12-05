package cppgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
)

// stdHeadersText is CODEGEN.md §2.7's table: a standard name's pattern and its header, per line, in header order.
var (
	//go:embed text/std_headers.txt
	stdHeadersText string
)

// stdUse is a standard name's words (the finite language of its pattern) and the header declaring it.
type stdUse struct {
	words  []string
	header string
}

// stdUses are the table's entries, expanded once; TestStdHeadersExpand asserts parseStdUses finds no row that is not literals, groups and optional characters.
var stdUses, _ = parseStdUses(stdHeadersText)

func parseStdUses(text string) ([]stdUse, error) {
	var out []stdUse
	var first error
	for l := range strings.SplitSeq(strings.TrimSuffix(text, newline), newline) {
		pattern, header, _ := strings.Cut(l, space)
		words, err := expandPattern(pattern)
		if err != nil && first == nil {
			first = err
		}
		out = append(out, stdUse{words: words, header: header})
	}
	return out, first
}

// expandPattern is the finite set of words a table pattern matches: `\b`, then literals, `(?:a|b)` groups and `x?` optional characters, then `\b`.
func expandPattern(p string) ([]string, error) {
	body, ok := strings.CutPrefix(p, wordBoundary)
	if body, ok2 := strings.CutSuffix(body, wordBoundary); ok && ok2 {
		words, err := expandBody(body, p)
		if err == nil && slices.ContainsFunc(words, notWord) {
			return nil, fmt.Errorf(stdPatternFormat, errStdPattern, p)
		}
		return words, err
	}
	return nil, fmt.Errorf(stdPatternFormat, errStdPattern, p)
}

// expandBody is expandPattern's words for the pattern p between its boundaries.
func expandBody(body, p string) ([]string, error) {
	words := []string{""}
	for body != "" {
		alts, n := nextAlts(body)
		if slices.ContainsFunc(alts, notLiteral) {
			return nil, fmt.Errorf(stdPatternFormat, errStdPattern, p)
		}
		words, body = product(words, alts), body[n:]
	}
	return words, nil
}

// nextAlts are the alternatives of the construct that starts body, and its length: a `(?:a|b)` group, an optional character, or one literal character.
func nextAlts(body string) ([]string, int) {
	if group, ok := strings.CutPrefix(body, groupOpen); ok {
		if inner, rest, ok := strings.Cut(group, groupClose); ok {
			return strings.Split(inner, altSep), len(body) - len(rest)
		}
	}
	if strings.HasPrefix(body[1:], optionalMark) {
		return []string{"", body[:1]}, 1 + len(optionalMark)
	}
	return []string{body[:1]}, 1
}

// notWord reports whether w is empty or starts or ends with a non-word byte: only a word that begins and ends with word characters makes usesWord RE2's `\b`.
func notWord(w string) bool {
	return w == "" || !wordByte(w[0]) || !wordByte(w[len(w)-1])
}

// notLiteral reports whether s holds a regexp metacharacter.
func notLiteral(s string) bool {
	return strings.ContainsAny(s, regexpMeta)
}

// product is every word of prefixes followed by one of tails.
func product(prefixes, tails []string) []string {
	out := make([]string, 0, len(prefixes)*len(tails))
	for _, p := range prefixes {
		for _, t := range tails {
			out = append(out, p+t)
		}
	}
	return out
}

// includes writes the standard headers the text uses, sorted, then each group (CODEGEN.md §2.7).
func includes(out *writer, text string, groups [][]string) {
	std := stdIncludes(text)
	if len(std) > 0 {
		for _, h := range std {
			out.printf(includeFormat, h)
		}
		out.blank()
	}
	for _, grp := range groups {
		for _, h := range grp {
			out.line(h)
		}
		out.blank()
	}
}

// stdIncludes are the standard headers of every standard name the code (comments of both forms aside) uses, in byte order (CODEGEN.md §2.7, DECISIONS 423).
func stdIncludes(text string) []string {
	code := cppruntime.Code(text)
	var out []string
	for _, u := range stdUses {
		if slices.ContainsFunc(u.words, func(w string) bool { return usesWord(code, w) }) {
			out = append(out, u.header)
		}
	}
	return out
}

// usesWord reports whether code holds w with no ASCII word character before or after it, RE2's `\b` (ADR-0028 §13.2).
func usesWord(code, w string) bool {
	for from := 0; from < len(code); {
		i := strings.Index(code[from:], w)
		if i < 0 {
			return false
		}
		start := from + i
		end := start + len(w)
		if (start == 0 || !wordByte(code[start-1])) && (end == len(code) || !wordByte(code[end])) {
			return true
		}
		from = start + 1
	}
	return false
}
