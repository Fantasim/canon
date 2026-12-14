package gogen_test

import (
	"fmt"
	"strings"
)

// rangeItemsSource is package items: a keyed list of at most two Items, each name 1..=3 bytes, qty and the stored `$score` 0..=9 and the lookup `$rank` 1..=6 (CODEGEN.md §5.15); wide drops every refinement, which changes no $schema (FINGERPRINT.md §5), so a file built from the wide source is the file the narrow reader reads.
func rangeItemsSource(wide bool, rows ...string) string {
	name, qty, rank, count := "(1..=3)", "(0..=9)", "(1..=6)", "(..=2)"
	if wide {
		name, qty, rank, count = "", "", "", ""
	}
	return fmt.Sprintf(`/// A keyed list of refined items.
package items

/// A tone.
enum Tone { lo, hi }

/// An item.
record Item {
  /// Its key.
  name: String%[1]s
  /// A quantity.
  qty: Int%[2]s
  /// The stored score's source.
  sc: Int
  /// The low rank's source.
  lo: Int
  /// The high rank's source.
  hi: Int
  /// A stored result.
  export fn score(self) -> Int%[2]s { return sc }
  /// A lookup.
  export fn rank(self, t: Tone) -> Int%[3]s {
    return match t {
      lo => lo
      hi => hi
    }
  }
}

/// The items.
let items: [Item]%[4]s keyed by name = [%[5]s]

emit json { out: "@out/json/items/" }
emit bin { out: "@out/bin/items/" }
emit go { out: "@out/go/items", package: "items", mode: data }
`, name, qty, rank, count, strings.Join(rows, ", "))
}

// itemRow is a row of items with the sources of its stored results.
func itemRow(name string, qty, score, lo, hi int) string {
	return fmt.Sprintf(`{ name: %q, qty: %d, sc: %d, lo: %d, hi: %d }`, name, qty, score, lo, hi)
}

// rangeDataCases are the reader's refinements (CODEGEN.md §5.15): a row's fields, a stored `$` result and a lookup cell, then the rows' count, each the rows of a wide file and the variant of binwire's refusal ("" for none).
var rangeDataCases = []struct {
	name, variant string
	rows          []string
}{
	{"two", "", []string{itemRow("a", 1, 1, 1, 2), itemRow("b", 9, 1, 1, 2)}},
	{"none", "", nil},
	{"three", "elementCount", []string{itemRow("a", 1, 1, 1, 2), itemRow("b", 2, 1, 1, 2), itemRow("c", 3, 1, 1, 2)}},
	{"name", "byteLength", []string{itemRow("a", 1, 1, 1, 2), itemRow("bcde", 2, 1, 1, 2)}},
	{"qty", "value", []string{itemRow("a", 10, 1, 1, 2)}},
	{"score-hi", "value", []string{itemRow("a", 1, 10, 1, 2)}},
	{"score-lo", "value", []string{itemRow("a", 1, -1, 1, 2)}},
	{"rank-lo", "value", []string{itemRow("a", 1, 1, 1, 0)}},
	{"rank-hi", "value", []string{itemRow("a", 1, 1, 7, 2)}},
}
