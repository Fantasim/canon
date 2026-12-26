package cc

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
)

// byteName is a name declared as a pointer to bytes, and how many stars stand between it and a byte.
type byteName struct {
	name  string
	stars int
}

// ByteReads are the reads through a pointer to bytes in the generated C text, header the runtime's; a text scan, which `(q)[0]` or `i[q]` passes (ADR-0031 §5.4).
func ByteReads(header, text string) []string {
	code := cppruntime.Code(text)
	members := distinct(append(byteNames(cppruntime.Code(header)), byteNames(code)...))
	out := castReads(code)
	for _, chunk := range topLevel(reCxxGuard.ReplaceAllString(code, "")) {
		for _, b := range distinct(append(byteNames(chunk), charCopies(chunk, members)...)) {
			out = append(out, nameReads(chunk, localName, b)...)
		}
		for _, b := range members {
			out = append(out, nameReads(chunk, memberName, b)...)
		}
	}
	return out
}

// topLevel are the definitions and declarations of code, one by one, so that a name is taken where it is declared.
func topLevel(code string) []string {
	var out []string
	depth, from := 0, 0
	for _, loc := range reBraceOrEnd.FindAllStringIndex(code, -1) {
		switch code[loc[0]:loc[1]] {
		case openBrace:
			depth++
		case closeBrace:
			depth--
		case statementSep:
		default:
			continue // a literal
		}
		if depth == 0 && code[loc[0]:loc[1]] != openBrace {
			out, from = append(out, code[from:loc[1]]), loc[1]
		}
	}
	return append(out, code[from:])
}

// distinct are names, each once, by name then stars.
func distinct(names []byteName) []byteName {
	slices.SortFunc(names, func(a, b byteName) int { return cmp.Or(cmp.Compare(a.name, b.name), cmp.Compare(a.stars, b.stars)) })
	return slices.Compact(names)
}

// byteNames are the names code declares as pointers to bytes, those after the first of one declaration included.
func byteNames(code string) []byteName {
	var out []byteName
	for _, decl := range reByteDecl.FindAllStringSubmatch(code, -1) {
		for part := range strings.SplitSeq(decl[1], listSep) {
			if m := reDeclarator.FindStringSubmatch(part); m != nil {
				out = append(out, byteName{name: m[declName], stars: len(strings.ReplaceAll(m[declStars], " ", ""))})
			}
		}
	}
	return out
}

// charCopies are the char pointers code gives a byte pointer, its own or a member's, through a cast.
func charCopies(code string, members []byteName) []byteName {
	var out []byteName
	for _, m := range reCharCopy.FindAllStringSubmatch(code, -1) {
		from := func(b byteName) bool { return b.name == m[copyFrom] }
		if slices.ContainsFunc(byteNames(code), from) || slices.ContainsFunc(members, from) {
			out = append(out, byteName{name: m[copyName], stars: 1})
		}
	}
	return out
}

// castReads are the dereferences and indexes of a cast to bytes, a generated stamp's read aside.
func castReads(code string) []string {
	var out []string
	for _, loc := range reCastRead.FindAllStringIndex(code, -1) {
		if !reStampRead.MatchString(code[loc[0]:]) {
			out = append(out, castName+strings.TrimSpace(code[loc[0]:loc[1]]))
		}
	}
	return out
}

// nameReads are the reads in code through b, spelled as pattern puts it.
func nameReads(code, pattern string, b byteName) []string {
	if !strings.Contains(code, b.name) {
		return nil
	}
	name := fmt.Sprintf(pattern, regexp.QuoteMeta(b.name))
	var forms []string
	if b.stars > 1 {
		forms = []string{derefTwice + name, parenDeref + name + indexedClose, name + twoIndexes}
	} else {
		forms = []string{deref + name, name + indexed, voidKept + name + statementEnd, sumOpen + name + sumIndexed, offsetBy + name}
	}
	var out []string
	for _, f := range forms {
		for _, loc := range regexp.MustCompile(f).FindAllStringIndex(code, -1) {
			if !reWritten.MatchString(code[loc[1]:]) && !reBoolByte.MatchString(code[loc[0]:]) {
				out = append(out, b.name+readName+strings.TrimSpace(code[loc[0]:loc[1]]))
			}
		}
	}
	return out
}
