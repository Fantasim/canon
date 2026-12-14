package app_test

import (
	"testing"

	"example.com/data/bincases"
	"example.com/data/go/app"
	"example.com/data/go/bak"
)

// CODEGEN.md §5.8, §2.8 Refs: rows.cbin loads with an unknown let-path key and refuses an unknown plain-ref key as binwire says; the rows of lib's class forward their getters, in app's table and bak's baked one.
func TestLetPathReader(t *testing.T) {
	bincases.Run(t, "testdata/cases.json", map[string]func(string) error{
		"rows": func(path string) error { _, err := app.LoadRows(path); return err },
	})
	cells, err := app.LoadCells("testdata/good/cells.cbin")
	if err != nil {
		t.Fatal(err)
	}
	row, _ := cells.Find("c1")
	if row.TID() != "x" || row.SID() != "a" || row.P().W() != 5 || row.KID() != "c" {
		t.Errorf("cells: %s %s %d %s", row.TID(), row.SID(), row.P().W(), row.KID())
	}
	baked, _ := bak.GetCells().Find("c1")
	if baked.TID() != "y" || baked.SID() != "b" || baked.P().W() != 6 || baked.KID() != "d" {
		t.Errorf("bak: %s %s %d %s", baked.TID(), baked.SID(), baked.P().W(), baked.KID())
	}
}
