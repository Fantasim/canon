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

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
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

	//go:embed canon_c_bin.h.txt
	binHeaderText string
	//go:embed canon_c_bin.c.txt
	binSourceText string
)

// BinStamp is the stamp of canon_c.h.txt, canon_c_bin.h.txt and canon_c_bin.c.txt joined, their marks in place (CODEGEN.md §8a.12 CBR-12, DECISIONS 773); BinHeader and BinSource are canon_c_bin.h and canon_c_bin.c as written, the second compiled once by a program; BinIdentifiers are BinHeader's identifier tokens, the names a `data` emit adds to Identifiers in the program-wide C scope (§3.5 CN-08).
var (
	BinStamp       = stampOf(headerText + binHeaderText + binSourceText)
	binMarks       = strings.NewReplacer(stampMark, Stamp, binStampMark, BinStamp)
	BinHeader      = binMarks.Replace(binHeaderText)
	BinSource      = binMarks.Replace(binSourceText)
	BinIdentifiers = sync.OnceValue(func() []string { return identifiersOf(BinHeader) })
)

// stampOf is the stamp of the runtime text: the first stampLen hex digits of its SHA-256 (CODEGEN.md §8a.8 CS-33, DECISIONS 436, 727).
func stampOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:stampLen]
}

// Identifiers are the identifier tokens of Header outside comments, literals, directive names and #include lines, with every parameter, local and fixed view member word generated C writes (codeWords), sorted and distinct: the names of canon_c.h in the program-wide C scope and those a macro of an including file would rewrite (CODEGEN.md §3.5 CN-08, DECISIONS 733, 748 (6); directive and header names left out, DECISIONS 739).
var Identifiers = sync.OnceValue(func() []string {
	ids := append(identifiersOf(Header), codeWords()...)
	slices.Sort(ids)
	return slices.Compact(ids)
})

// codeWords are every parameter, local and fixed view member word generated C writes, in their constants' order (DECISIONS 747 (8), 748 (6)).
func codeWords() []string {
	return []string{
		CParamEval, CParamView, CParamRow, CParamCells, CParamWire, CParamOut, CParamCode, CParamPos, CParamIndex, cParamViewOf,
		cLocalLo, cLocalHi, CLocalProbe, CLocalAt, cLocalCmp, cLocalSeen, CMemberAs, CMemberKind, CMemberBranch, CMemberHas,
		CParamList, CParamMap, CParamKey, CParamValue, CParamID, CParamRec, CParamCursor, CLocalRow, CLocalEl, CMemberRow, CMemberReserved,
	}
}

// ContainerMembers are the members a data emit's containers hold, in their constants' order: with BinIdentifiers, names a run with a C data emit adds to the program-wide C scope (CODEGEN.md §3.5 CN-08, DECISIONS 781 (2)).
func ContainerMembers() []string {
	return []string{CMemberBytes, CMemberHead, CMemberRows, CMemberDir, CMemberKeys, CMemberKeyEnds, CMemberKeyBytes, CMemberOrder, CMemberRetired}
}

// identifiersOf are the identifier tokens cppruntime.Scan finds in C text, comments removed by cppruntime.Code, each line's directive name and #include line left out (DECISIONS 739), sorted and distinct.
func identifiersOf(text string) []string {
	found := map[string]bool{}
	for line := range strings.SplitSeq(cppruntime.Code(text), newline) {
		cppruntime.Scan(withoutDirective(line), func(word string) { found[word] = true })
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
	name := rest[:len(rest)-len(strings.TrimLeftFunc(rest, unicode.IsLetter))]
	if name == includeName {
		return ""
	}
	return rest[len(name):]
}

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
