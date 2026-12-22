package cruntime

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
)

// Where the specification is read from, and the pieces of it these tests read.
const (
	codegenSpec  = "../../../../spec/CODEGEN.md"
	specGlob     = "../../../../spec/*.md"
	cNamesAnchor = "The C library global names, sorted by byte:"
	cOnlyAnchor  = "with the C-only keywords ("
	listEnd      = ")"
	blockBreak   = "\n\n"
	rankFamily   = "canon_c_rank8/16/32"
	rankPrefix   = "canon_c_rank"
	backtick     = "`"
	nameSep      = ", "
	cnPrefix     = "canon_"
	macroPrefix  = "CANON_"
	staticWord   = "static"
	inlineWord   = "inline"
)

var (
	// reRuntimeName is a name of the runtime's texts the specification writes: a type, a function, a macro; a file name keeps its extension.
	reRuntimeName = regexp.MustCompile(`\b(?:canon_c_[A-Za-z0-9_]+(?:\.[ch]\b)?|canon_bin_[A-Za-z0-9_]+|canon_str[A-Za-z0-9_]*|canon_(?:list|map|rec|cursor|eval)\b|CANON_(?:C|BIN)_[A-Za-z0-9_]+)`)
	// notRuntimeNames are names of that shape that are no identifier: a generated header's guard, a placeholder cut at its `<`, the binary runtime's file names.
	notRuntimeNames = regexp.MustCompile(`^(?:CANON_C_GEN_.*|.*_|canon_c_bin\.[ch])$`)
	// reBinName is a name the binary runtime declares (CBR-09, CBR-12, CBR-13), the others canon_c.h's.
	reBinName = regexp.MustCompile(`^(?:canon_c_bin|canon_bin_|CANON_C_BIN_|CANON_BIN_)`)
	// reInclude is an #include line and the header it names.
	reInclude = regexp.MustCompile(`(?m)^#include <([^>]+)>$`)
	// reDeclared are the names canon_c.h declares: a macro, a struct and its typedef, a function.
	reDeclared = regexp.MustCompile(`(?m)^#define ([A-Za-z0-9_]+)|^typedef struct ([A-Za-z0-9_]+)|^} ([A-Za-z0-9_]+);|^static inline [a-z0-9_ *]+?\b([a-z0-9_]+)\(`)
	// allowedIncludes are the headers CS-30 lets canon_c.h include: <cstdlib> and <stdlib.h> only in the hosted branch.
	allowedIncludes = []string{"cstdlib", "float.h", "limits.h", "stdbool.h", "stddef.h", "stdint.h", "stdlib.h"}
)

// CODEGEN.md §8a.8 CS-32, §8a.12 CBR-09, CBR-12, CBR-13 (DECISIONS 415, 727, 773): every name of canon_c.h the specification writes is an identifier of the embedded text, and the rank family is the three functions; every name of the binary runtime it writes is an identifier of canon_c_bin.h or canon_c_bin.c.
func TestSpecNamesTheHeader(t *testing.T) {
	t.Parallel()
	docs, err := filepath.Glob(specGlob)
	if err != nil || len(docs) == 0 {
		t.Fatalf("no specification found at %s: %v", specGlob, err)
	}
	ids := Identifiers()
	binIDs := slices.Concat(BinIdentifiers(), identifiersOf(BinSource))
	for _, doc := range docs {
		data, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range reRuntimeName.FindAllString(string(data), -1) {
			where, texts := ids, headerFile
			if reBinName.MatchString(name) {
				where, texts = binIDs, binHeaderFile+nameSep+binSourceFile
			}
			if !notRuntimeNames.MatchString(name) && !slices.Contains(where, name) {
				t.Errorf("%s names %s, which is not an identifier of %s", filepath.Base(doc), name, texts)
			}
		}
	}
	for _, width := range strings.Split(strings.TrimPrefix(rankFamily, rankPrefix), "/") {
		if !slices.Contains(ids, rankPrefix+width) {
			t.Errorf("%s: canon_c_rank%s is not in canon_c.h", rankFamily, width)
		}
	}
}

// CODEGEN.md §8a.8 CS-30: canon_c.h includes only <stddef.h>, <stdint.h>, <stdbool.h>, <limits.h>, <float.h>, and <stdlib.h> (<cstdlib> from C++) for abort in a hosted build: never <string.h>, <math.h> or <stdio.h>.
func TestIncludes(t *testing.T) {
	t.Parallel()
	var got []string
	for _, m := range reInclude.FindAllStringSubmatch(Header, -1) {
		got = append(got, m[1])
	}
	slices.Sort(got)
	if !slices.Equal(got, allowedIncludes) {
		t.Errorf("canon_c.h includes %v, want %v", got, allowedIncludes)
	}
}

// CODEGEN.md §3.5 CN-08, §8a.8 CS-32, ADR-0030 §7.4 (DECISIONS 722, 728): every name canon_c.h declares begins with canon_ or CANON_, so none meets a generated name (each begins with a prefix CN-01 keeps from canon), and the header holds no static object, only static inline functions.
func TestDeclaredNames(t *testing.T) {
	t.Parallel()
	text := cppruntime.Code(Header)
	declared := 0
	for _, m := range reDeclared.FindAllStringSubmatch(text, -1) {
		name := strings.Join(m[1:], "")
		declared++
		if !strings.HasPrefix(name, cnPrefix) && !strings.HasPrefix(name, macroPrefix) {
			t.Errorf("canon_c.h declares %s, outside canon_ and CANON_", name)
		}
	}
	if declared == 0 {
		t.Fatal("no declaration found in canon_c.h")
	}
	for _, line := range strings.Split(text, newline) {
		f := strings.Fields(line)
		if i := slices.Index(f, staticWord); i >= 0 && (i+1 == len(f) || f[i+1] != inlineWord) {
			t.Errorf("canon_c.h holds %q: a static that is no static inline function", line)
		}
	}
}

// CODEGEN.md §2.1 (DECISIONS 519, 576, 722): text/c_library.txt is the document's list of the C library's global names, name for name.
func TestCLibraryIsTheDocuments(t *testing.T) {
	t.Parallel()
	doc := strings.Fields(specAfter(t, cNamesAnchor, blockBreak))
	if !slices.Equal(CLibrary(), doc) {
		t.Errorf("text/c_library.txt holds %d names, CODEGEN.md §2.1 %d: they differ", len(CLibrary()), len(doc))
	}
}

// CODEGEN.md §3.5 CN-08 (DECISIONS 733): the C-only keywords CN-08 names are keywords of C23 and none is a keyword of C++20.
func TestCOnlyKeywords(t *testing.T) {
	t.Parallel()
	only := strings.Split(strings.ReplaceAll(specAfter(t, cOnlyAnchor, listEnd), backtick, ""), nameSep)
	if len(only) < 2 {
		t.Fatalf("CN-08's C-only keyword list reads %v", only)
	}
	for _, kw := range only {
		if !slices.Contains(C23Keywords(), kw) || slices.Contains(Cpp20Keywords(), kw) {
			t.Errorf("%s: a C23 keyword %v, a C++20 keyword %v; want C23 alone", kw, slices.Contains(C23Keywords(), kw), slices.Contains(Cpp20Keywords(), kw))
		}
	}
}

// CODEGEN.md §3.4 CN-06, §3.5 CN-08: each word list is sorted by byte, without repeats.
func TestWordListsSorted(t *testing.T) {
	t.Parallel()
	for name, list := range map[string][]string{"c23": C23Keywords(), "cpp20": Cpp20Keywords(), "c library": CLibrary(), "identifiers": Identifiers()} { //canon:unordered each list is judged alone
		if !slices.IsSorted(list) || len(slices.Compact(slices.Clone(list))) != len(list) || len(list) == 0 {
			t.Errorf("%s: %d words, not sorted by byte or repeated", name, len(list))
		}
	}
}

// specAfter is the text of CODEGEN.md between the first anchor and the next end, failing t when either is missing.
func specAfter(t *testing.T, anchor, end string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(codegenSpec))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(string(data), anchor)
	text, _, closed := strings.Cut(rest, end)
	if !found || !closed {
		t.Fatalf("CODEGEN.md has no %q ... %q", anchor, end)
	}
	return text
}
