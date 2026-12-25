package cruntime

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	cckit "github.com/fantasim/canonlang/internal/testkit/cc"
)

// The rows the reads are proved on: one of each byte order (ADR-0031 §5.4).
var proofRows = []string{"freestanding clang powerpc", "freestanding clang x86-64"}

// A function of the binary runtime, the parameters that make it take file bytes, and a proof of the unit.
var (
	reRuntimeFunc = regexp.MustCompile(`(?m)^(?:[A-Za-z_]\w*[ \t*]+)+\*?canon_bin_(\w+)\(([^;{]*?)\)\s*[;{]`)
	reByteParam   = regexp.MustCompile(`uint8_t\s*\*|canon_bin_(?:keys|cursor|chunk)\s*\*|const void \*with`)
	reProof       = regexp.MustCompile(`(?m)^PROOF\((\w+)\)`)
)

// unproved are the functions that take file bytes and have no proof, with why.
var unproved = map[string]string{
	"read_head":    "the head's checks and its checksum: too large to work out; it reads by le16, le32 and le64",
	"read_chunk":   "a chunk's checksum over its rows: too large to work out; it reads by le32",
	"fixed":        "part of read_head",
	"sealed":       "part of read_head",
	"schema":       "part of read_head",
	"every_member": "part of read_head: the members of a coded table looked for",
	"crc32c":       "its tables: every Open test compares its result with a file's checksum",
	"zeros":        "gives no value of the file: compares single bytes with 0",
	"utf8":         "gives no value of the file: a bool over single bytes and two le32 against a mask of high bits",
	"schema_form":  "gives no value of the file: compares single bytes",
	"found":        "find_str's and find_int's body, proved through them",
	"bound":        "their search, proved through them",
	"compare_key":  "the comparison of that search, proved through them",
	"before":       "orders two places by a comparison: reads no byte",
	"sink":         "sorts places by a comparison: reads no byte",
	"order":        "part of read_head: the order of a key column checked",
	"repeat":       "looks for a repeated key by a comparison: reads no byte",
	"judge":        "calls repeat: reads no byte",
	"end_row":      "reads no byte: compares two places",
	"leaf":         "reads no byte: the cursor's level",
	"enter":        "reads no byte: the cursor's level",
	"leave":        "reads no byte: the cursor's level",
}

// byteTakers are the functions of canon_c_bin.h and canon_c_bin.c that take file bytes, sorted.
func byteTakers() []string {
	names := map[string]bool{}
	for _, m := range reRuntimeFunc.FindAllStringSubmatch(cppruntime.Code(BinHeader+BinSource), -1) {
		if reByteParam.MatchString(m[2]) || strings.HasPrefix(m[1], "set_f") {
			names[m[1]] = true
		}
	}
	return slices.Sorted(maps.Keys(names))
}

// wrongReads are the canon_wrong_ names the object of the proof leaves undefined, built at -O2 on row against header.
func wrongReads(t *testing.T, row cckit.Row, header string) []string {
	t.Helper()
	unit, err := os.ReadFile(filepath.Join(sourceDir, proofSource))
	if err != nil {
		t.Fatal(err)
	}
	dir := binScratch(t, map[string]string{proofSource: string(unit), binHeaderFile: header})
	var out []string
	for _, s := range cckit.UndefinedSymbols(t, cckit.Object(t, dir, row, proofSource, optO2, llvmOption, inlineAll, unrollLoops)) {
		if name, ok := strings.CutPrefix(s, wrongPrefix); ok {
			out = append(out, name)
		}
	}
	return out
}

// proofRow is the reader row name.
func proofRow(t *testing.T, name string) cckit.Row {
	t.Helper()
	rows := cckit.ReaderRows(t)
	i := slices.IndexFunc(rows, func(r cckit.Row) bool { return r.Name == name })
	if i < 0 {
		t.Fatalf("no row %s", name)
	}
	return rows[i]
}

// CODEGEN.md §8a.12 CBR-10 (ADR-0031 §5.4)
func TestCBinReadProof(t *testing.T) {
	t.Parallel()
	unit, err := os.ReadFile(filepath.Join(sourceDir, proofSource))
	if err != nil {
		t.Fatal(err)
	}
	var proved []string
	for _, m := range reProof.FindAllStringSubmatch(string(unit), -1) {
		proved = append(proved, m[1])
	}
	listed := slices.Sorted(slices.Values(append(slices.Collect(maps.Keys(unproved)), proved...)))
	if takers := byteTakers(); !slices.Equal(listed, takers) {
		t.Errorf("proved and unproved are\n%v\nthe functions that take file bytes\n%v", listed, takers)
	}
	for _, name := range proofRows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if wrong := wrongReads(t, proofRow(t, name), BinHeader); len(wrong) != 0 {
				t.Errorf("%s: not shown right: %v", name, wrong)
			}
		})
	}
}
