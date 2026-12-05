package cppgen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// rangeItemsFile is a data file of demo.items with rows spliced in.
func rangeItemsFile(rows ...string) string {
	return `{"$schema": "demo.items.Item@1", "rows": [` + strings.Join(rows, ",") + `]}`
}

const goodTail = `"$score":1,"$rank":{"lo":1,"hi":2}`

// itemRow is a row of demo.items; tail is its stored `$` result and lookup.
func itemRow(name string, qty int, tail string) string {
	return fmt.Sprintf(`{"name":%q,"qty":%d,%s}`, name, qty, tail)
}

// rangeDataCases are the loader's refinements (CODEGEN.md §5.15): a row's fields, a stored `$` result and a lookup cell, then the rows' duplicates, then their count.
var rangeDataCases = []struct{ name, text, want string }{
	{"two", rangeItemsFile(itemRow("a", 1, goodTail), itemRow("b", 9, goodTail)), "ok 2"},
	{"none", rangeItemsFile(), "ok 0"},
	{"three", rangeItemsFile(itemRow("a", 1, goodTail), itemRow("b", 2, goodTail), itemRow("c", 3, goodTail)), "error NAME.json: rows: " + ir.FailCount + "..=2"},
	{"name", rangeItemsFile(itemRow("a", 1, goodTail), itemRow("bcde", 2, goodTail)), "error NAME.json: rows[1].name: " + ir.FailBytes + "1..=3"},
	{"qty", rangeItemsFile(itemRow("a", 10, goodTail)), "error NAME.json: rows[0].qty: " + ir.FailValue + "0..=9"},
	{"dup-first", rangeItemsFile(itemRow("a", 1, goodTail), itemRow("a", 2, goodTail), itemRow("c", 3, goodTail)), "error NAME.json: rows[1].name: duplicate id \"a\" (first at rows[0])"},
	{"row-first", rangeItemsFile(itemRow("a", 1, goodTail), itemRow("b", 2, goodTail), itemRow("cdef", 3, goodTail)), "error NAME.json: rows[2].name: " + ir.FailBytes + "1..=3"},
	{"score-hi", rangeItemsFile(itemRow("a", 1, `"$score":10,"$rank":{"lo":1,"hi":2}`)), "error NAME.json: rows[0].$score: " + ir.FailValue + "0..=9"},
	{"score-lo", rangeItemsFile(itemRow("a", 1, `"$score":-1,"$rank":{"lo":1,"hi":2}`)), "error NAME.json: rows[0].$score: " + ir.FailValue + "0..=9"},
	{"rank-lo", rangeItemsFile(itemRow("a", 1, `"$score":1,"$rank":{"lo":1,"hi":0}`)), "error NAME.json: rows[0].$rank.hi: " + ir.FailValue + "1..=6"},
	{"rank-hi", rangeItemsFile(itemRow("a", 1, `"$score":1,"$rank":{"lo":7,"hi":2}`)), "error NAME.json: rows[0].$rank.lo: " + ir.FailValue + "1..=6"},
}

// CODEGEN.md §5.15, §5.9: a data loader refuses a row field outside its refinement at its path, and the rows' count after their duplicates.
func TestCppRangeDataRun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, generate(t, rangeItems()), "range_data_main.cpp")
	var args []string
	for _, c := range rangeDataCases {
		if err := os.WriteFile(filepath.Join(dir, c.name+".json"), []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, c.name)
	}
	for _, out := range buildAndRun(t, dir, []string{"items.gen.cpp", "main.cpp"}, append([]string{dir}, args...)...) {
		got := driverSections(strings.ReplaceAll(out, dir+"/", ""))
		for _, c := range rangeDataCases {
			if want := strings.ReplaceAll(c.want, "NAME", c.name); got[c.name] != want+"\n" {
				t.Errorf("%s: got %q, want %q", c.name, got[c.name], want)
			}
		}
	}
}
