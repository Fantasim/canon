package gogen_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// rangeRun is one line of a cases file: the smoke test decodes Text and compares what it prints with Want.
type rangeRun struct {
	Name string `json:"name"`
	Text string `json:"text"`
	Want string `json:"want"`
}

// casesFile is the JSON the smoke tests read their runs from.
func casesFile(t *testing.T, runs []rangeRun) map[string][]byte {
	t.Helper()
	raw, err := json.Marshal(runs)
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{"cases.json": raw}
}

// typesRuns are rangeCases applied to rangeBase, then the @text cases (named with a leading @).
func typesRuns(t *testing.T) []rangeRun {
	t.Helper()
	var runs []rangeRun
	for _, c := range rangeCases() {
		text := rangeBase
		if c.from != "" {
			text = strings.Replace(rangeBase, c.from, c.to, 1)
			if text == rangeBase && c.from != c.to {
				t.Fatalf("%s: %q not in the base", c.name, c.from)
			}
		}
		runs = append(runs, rangeRun{c.name, text, c.want})
	}
	for _, c := range textCases {
		runs = append(runs, rangeRun{"@" + c.name, c.text, c.want})
	}
	return runs
}

// CODEGEN.md §5.15, DECISIONS 399: a types-mode Decode<T> and Decode<Fn>File refuse a value outside its range or length refinement at every position, after the type rules, with one failure, in the bytes every target writes.
func TestGoRangeChecksRun(t *testing.T) {
	t.Parallel()
	files := generateData(t, rangePackage())
	runData(t, files, rangeDir, "testdata/smoke/range_types_test.go", casesFile(t, typesRuns(t)))
}

// CODEGEN.md §5.15, §5.9, BINARY.md §6.3: a data reader refuses a row field outside its refinement, a stored `$` result and a lookup cell too, and the rows' count, as binwire does (the reader is generated from the refined source, each file from the wide one: no refinement changes a $schema).
func TestGoRangeDataRun(t *testing.T) {
	t.Parallel()
	d := buildDataSources(t, map[string]string{"items/items.canon": rangeItemsSource(false, itemRow("a", 1, 1, 1, 2), itemRow("b", 9, 1, 1, 2))})
	items := d.value(t, "items", "items")
	var cases []dataCase
	for _, c := range rangeDataCases {
		wide := buildDataSources(t, map[string]string{"items/items.canon": rangeItemsSource(true, c.rows...)}).value(t, "items", "items")
		if wide.v.Schema != items.v.Schema {
			t.Fatalf("%s: a refinement changed $schema: %s and %s", c.name, wide.v.Schema, items.v.Schema)
		}
		cases = append(cases, dataCase{c.name, "items", wide.file, c.variant})
	}
	d.runBuilt(t, "go/items", "testdata/smoke/range_data_test.go", d.badCases(t, "items", nil, cases))
}
