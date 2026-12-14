package cppgen_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
)

// rangeItemsFile is demo.items' value in the value notation (binread_values_test.go), rows spliced in.
func rangeItemsFile(rows ...string) string { return "[" + strings.Join(rows, ",") + "]" }

const goodTail = `"$score":1,"$rank":{"lo":1,"hi":2}`

// itemRow is a row of demo.items; tail is its stored `$` result and lookup.
func itemRow(name string, qty int, tail string) string {
	return fmt.Sprintf(`{"name":%q,"qty":%d,%s}`, name, qty, tail)
}

// rangeDataCases are the reader's refinements (CODEGEN.md §5.15, BINARY.md §6.3): a row's fields, a stored `$` result and a lookup cell, each right after it, then the rows' count; "" wants binwire.Verdict's refusal.
var rangeDataCases = []struct{ name, text, want string }{
	{"two", rangeItemsFile(itemRow("a", 1, goodTail), itemRow("b", 9, goodTail)), "ok 2"},
	{"none", rangeItemsFile(), "ok 0"},
	{"three", rangeItemsFile(itemRow("a", 1, goodTail), itemRow("b", 2, goodTail), itemRow("c", 3, goodTail)), ""},
	{"name", rangeItemsFile(itemRow("a", 1, goodTail), itemRow("bcde", 2, goodTail)), ""},
	{"qty", rangeItemsFile(itemRow("a", 10, goodTail)), ""},
	{"row-first", rangeItemsFile(itemRow("a", 1, goodTail), itemRow("b", 2, goodTail), itemRow("cdef", 3, goodTail)), ""},
	{"score-hi", rangeItemsFile(itemRow("a", 1, `"$score":10,"$rank":{"lo":1,"hi":2}`)), ""},
	{"score-lo", rangeItemsFile(itemRow("a", 1, `"$score":-1,"$rank":{"lo":1,"hi":2}`)), ""},
	{"rank-lo", rangeItemsFile(itemRow("a", 1, `"$score":1,"$rank":{"lo":1,"hi":0}`)), ""},
	{"rank-hi", rangeItemsFile(itemRow("a", 1, `"$score":1,"$rank":{"lo":7,"hi":2}`)), ""},
}

// CODEGEN.md §5.15, §5.9; BINARY.md §6.3: a binary reader refuses a row field, a stored result or a cell outside its refinement right after it, and the rows' count by the head, with binwire.Verdict's text, on binwire's files.
func TestCppRangeDataRun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := rangeItems()
	writeTree(t, dir, generate(t, p), "range_data_main.cpp")
	v := p.Values[0]
	args, wants := []string{dir}, map[string]string{}
	for _, c := range rangeDataCases {
		file := bvFile(t, p, v, c.text)
		writeBytes(t, filepath.Join(dir, c.name+binExt), file)
		args = append(args, c.name)
		wants[c.name] = c.want
		if c.want == "" {
			wants[c.name] = "error " + bvVerdict(t, p, v, file, binwire.Reader{Label: c.name + binExt})
		}
	}
	for _, out := range buildAndRun(t, dir, []string{"items.gen.cpp", "main.cpp"}, args...) {
		got := driverSections(strings.ReplaceAll(out, dir+"/", ""))
		for _, c := range rangeDataCases {
			if got[c.name] != wants[c.name]+"\n" {
				t.Errorf("%s: got %q, want %q", c.name, got[c.name], wants[c.name])
			}
		}
	}
}
