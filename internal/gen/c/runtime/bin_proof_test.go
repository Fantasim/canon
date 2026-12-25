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

// The rows the reads are proved on, one of each byte order (ADR-0031 §5.4).
const (
	bigRow    = "freestanding clang powerpc"
	littleRow = "freestanding clang x86-64"
)

// hostOrderReads are the shared reads of the header, each with a body that reads the host's order, which the proof must name.
var hostOrderReads = []struct{ name, body, wide string }{
	{"le16", "return (uint32_t)p[0] | (uint32_t)p[1] << 8; }", "return *(const uint16_t *)p; }"},
	{"le32", "return (uint32_t)p[0] | (uint32_t)p[1] << 8 | (uint32_t)p[2] << 16 | (uint32_t)p[3] << 24;", "return *(const uint32_t *)p;"},
	{"le64", "return (uint64_t)canon_bin_le32(p) | (uint64_t)canon_bin_le32(p + 4) << 32;", "return *(const uint64_t *)p;"},
}

// A function of the binary runtime, the parameters that make it take file bytes, and a proof of the unit.
var (
	reRuntimeFunc = regexp.MustCompile(`(?m)^(?:[A-Za-z_]\w*[ \t*]+)+\*?canon_bin_(\w+)\(([^;{]*?)\)\s*[;{]`)
	reByteParam   = regexp.MustCompile(`uint8_t\s*\*|canon_bin_(?:keys|cursor|chunk|head)\s*\*|const void \*with`)
	reProof       = regexp.MustCompile(`(?m)^PROOF\((\w+)\)`)
)

// provedThrough are the functions that take file bytes and are proved inside another's proof, named.
var provedThrough = map[string]string{
	"fixed":       "read_head",
	"sealed":      "read_head",
	"schema":      "read_head",
	"chunk_ends":  "read_head",
	"fits":        "read_head",
	"keyed":       "string_keys",
	"order":       "string_keys",
	"found":       "find_str",
	"bound":       "find_str",
	"compare_key": "find_str",
}

// unproved are the functions that take file bytes, or the structures over them, and have no proof, with why.
var unproved = map[string]string{
	"every_member": "the members of a coded table, which no file of the unit is: it reads keys by key_int and order_at, proved",
	"zeros":        "gives no value of the file: compares single bytes with 0",
	"utf8":         "gives no value of the file: a bool over single bytes and two le32 against a mask of high bits",
	"schema_form":  "gives no value of the file: compares single bytes",
	"before":       "reads no byte: calls the comparison it is given, compare_strs or compare_varints, proved",
	"sink":         "reads no byte: orders places by before",
	"repeat":       "reads no byte: calls the comparison it is given",
	"judge":        "reads no byte: calls repeat",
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
	listed := append(slices.Collect(maps.Keys(unproved)), proved...)
	for _, name := range slices.Sorted(maps.Keys(provedThrough)) {
		if !slices.Contains(proved, provedThrough[name]) {
			t.Errorf("%s is proved through %s, which has no proof", name, provedThrough[name])
		}
		listed = append(listed, name)
	}
	slices.Sort(listed)
	if takers := byteTakers(); !slices.Equal(listed, takers) {
		t.Errorf("proved and unproved are\n%v\nthe functions that take file bytes\n%v", listed, takers)
	}
	planted := hostOrder(t)
	for _, name := range []string{bigRow, littleRow} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			row := proofRow(t, name)
			if wrong := wrongReads(t, row, BinHeader); len(wrong) != 0 {
				t.Errorf("%s: not shown right: %v", name, wrong)
			}
			// The proof can fail: the big-endian row names each host-order read, the little-endian one nothing.
			wrong := wrongReads(t, row, planted)
			for _, r := range hostOrderReads {
				if slices.Contains(wrong, r.name) != (name == bigRow) {
					t.Errorf("%s: with %s in the host's order the proof names %v", name, r.name, wrong)
				}
			}
			if name == littleRow && len(wrong) != 0 {
				t.Errorf("%s: host-order reads are named: %v", name, wrong)
			}
		})
	}
}

// hostOrder is the header with each of hostOrderReads in the host's order.
func hostOrder(t *testing.T) string {
	t.Helper()
	out := BinHeader
	for _, r := range hostOrderReads {
		if !strings.Contains(out, r.body) {
			t.Fatalf("no body of %s to plant in", r.name)
		}
		out = strings.Replace(out, r.body, r.wide, 1)
	}
	return out
}
