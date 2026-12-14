package items_test

import (
	"testing"

	"example.com/data/bincases"
	items "example.com/data/go/items"
)

// CODEGEN.md §5.15, §5.9, BINARY.md §6.3: each case's file is opened with LoadItems and its error is binwire's verdict, "ok" for none.
func TestRangeData(t *testing.T) {
	bincases.Run(t, "testdata/cases.json", map[string]func(string) error{
		"items": func(path string) error { _, err := items.LoadItems(path); return err },
	})
}
