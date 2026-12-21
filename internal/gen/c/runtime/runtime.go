package cruntime

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"maps"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

var (
	//go:embed canon_c.h.txt
	headerText string
	//go:embed text/c23_keywords.txt
	c23Text string
	//go:embed text/cpp20_keywords.txt
	cpp20Text string
	//go:embed text/c_library.txt
	cLibraryText string
	// Stamp names this compiler's C runtime: the first 12 hex digits of the SHA-256 of canon_c.h.txt (CODEGEN.md §8a.8 CS-33).
	Stamp = stampOf(headerText)
	// Header is canon_c.h as written: each @CANON_C_STAMP@ replaced by Stamp.
	Header = strings.ReplaceAll(headerText, stampMark, Stamp)
)

// stampOf is the stamp of the runtime text: the first stampLen hex digits of its SHA-256 (CODEGEN.md §8a.8 CS-33, DECISIONS 436, 727).
func stampOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:stampLen]
}

// Identifiers are the identifier tokens of Header outside comments, literals, directive names and #include lines, sorted and distinct: the names of canon_c.h in the program-wide C scope and those a macro of an including file would rewrite (CODEGEN.md §3.5 CN-08, DECISIONS 733).
var Identifiers = sync.OnceValue(func() []string { return identifiersOf(Header) })

// identifiersOf are the identifier tokens of C text outside comments, literals, directive names and #include lines, sorted and distinct.
func identifiersOf(text string) []string {
	found := map[string]bool{}
	for line := range strings.SplitSeq(code(text), newline) {
		for _, word := range strings.FieldsFunc(withoutDirective(line), notWordByte) {
			if !isDigit(word[0]) {
				found[word] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// withoutDirective is line without its directive name (#ifndef, #error), or empty for an #include, whose header name is no identifier.
func withoutDirective(line string) string {
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), hashMark)
	if !ok {
		return line
	}
	rest = strings.TrimSpace(rest)
	name := rest[:len(rest)-len(strings.TrimLeftFunc(rest, isWordRune))]
	if name == includeName {
		return ""
	}
	return rest[len(name):]
}

// code is C text with each comment and each string or character literal replaced by one blank, line breaks kept.
func code(text string) string {
	var b strings.Builder
	for rest := text; rest != ""; {
		n := skipped(rest)
		if n == 0 {
			b.WriteByte(rest[0])
			rest = rest[1:]
			continue
		}
		b.WriteString(blankFor(rest[:n]))
		rest = rest[n:]
	}
	return b.String()
}

// skipped is the length of the comment or literal that starts text, 0 when it starts none.
func skipped(text string) int {
	switch {
	case strings.HasPrefix(text, lineComment):
		return upTo(text, newline)
	case strings.HasPrefix(text, blockOpen):
		rest := text[len(blockOpen):]
		if n := upTo(rest, blockClose); n < len(rest) {
			return len(blockOpen) + n + len(blockClose)
		}
		return len(text)
	case text[0] == quoteMark || text[0] == charMark:
		return literalLen(text)
	}
	return 0
}

// blankFor is what replaces a skipped piece: one blank, and every line break it held.
func blankFor(piece string) string {
	return blank + strings.Repeat(newline, strings.Count(piece, newline))
}

// upTo is the length of text before the first end, or all of it when it holds none.
func upTo(text, end string) int {
	if n := strings.Index(text, end); n >= 0 {
		return n
	}
	return len(text)
}

// literalLen is the length of the literal that starts text, escapes honoured, or all of it when unclosed.
func literalLen(text string) int {
	for i := 1; i < len(text); i++ {
		switch text[i] {
		case escapeMark:
			i++
		case text[0]:
			return i + 1
		}
	}
	return len(text)
}

// notWordByte reports a rune that is no ASCII letter, digit or underscore.
func notWordByte(r rune) bool { return !isWordRune(r) }

// isWordRune reports an ASCII letter, digit or underscore: a rune of a C identifier or number.
func isWordRune(r rune) bool {
	return r < utf8.RuneSelf && (r == underscore || unicode.IsLetter(r) || unicode.IsDigit(r))
}

// isDigit reports an ASCII digit, which no identifier starts with.
func isDigit(b byte) bool { return b < utf8.RuneSelf && unicode.IsDigit(rune(b)) }

// C23Keywords are C23's keywords (ISO/IEC 9899:2024 §6.4.1), sorted by byte (CODEGEN.md §3.4 CN-06, §3.5 CN-08).
var C23Keywords = sync.OnceValue(func() []string { return words(c23Text) })

// Cpp20Keywords are C++20's keywords and alternative tokens (ISO/IEC 14882:2020 [lex.key]), sorted by byte (CN-06, CN-08).
var Cpp20Keywords = sync.OnceValue(func() []string { return words(cpp20Text) })

// CLibrary is CODEGEN.md §2.1's list of the C library's global names, sorted by byte (CN-06, CN-08).
var CLibrary = sync.OnceValue(func() []string { return words(cLibraryText) })

// words are a word list's words, comment lines left out, in order.
func words(text string) []string {
	var out []string
	for line := range strings.SplitSeq(text, newline) {
		if !strings.HasPrefix(line, hashMark) {
			out = append(out, strings.Fields(line)...)
		}
	}
	return out
}
