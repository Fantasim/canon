package boxes_test

import (
	"testing"

	"example.com/data/bincases"
	base "example.com/data/go/base"
	boxes "example.com/data/go/boxes"
)

// A record field whose type is a keyed list (CODEGEN.md §4.2's nested path, not a top-level
// table or keyed-list value) reads and keys its rows.
func TestBoxGood(t *testing.T) {
	b, err := boxes.LoadBox("testdata/good/box.cbin")
	if err != nil {
		t.Fatal(err)
	}
	if b.Items().Len() != 2 {
		t.Fatalf("items: %d", b.Items().Len())
	}
	if it, ok := b.Items().Find(1); !ok || it.A() != 1 {
		t.Error("find 1")
	}
}

// A nested keyed list whose key field is an enum reads, and a nested keyed list whose key field is
// a @codes enum, a ref into a keyed list and a ref into an imported baked table with enum ids
// (keyed by that enum's String(), never Wire()) too.
func TestKeyTypes(t *testing.T) {
	c, err := boxes.LoadCrate("testdata/good/crate.cbin")
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := c.Slots().Find(boxes.SizeSmall); !ok || s.Size() != boxes.SizeSmall {
		t.Error("find small")
	}
	v, err := boxes.LoadVault("testdata/good/vault.cbin")
	if err != nil {
		t.Fatal(err)
	}
	if b, ok := v.Bins().Find(boxes.GradeBronze); !ok || b.Grade() != boxes.GradeBronze {
		t.Error("find bronze")
	}
	tb, err := boxes.LoadTicketBox("testdata/good/ticketbox.cbin")
	if err != nil {
		t.Fatal(err)
	}
	if ti, ok := tb.Tickets().Find("a"); !ok || ti.LabelID() != "a" {
		t.Error("find a")
	}
	tr, err := boxes.LoadTrophy("testdata/good/trophy.cbin")
	if err != nil {
		t.Fatal(err)
	}
	if a, ok := tr.Awards().Find(base.RankIDLow); !ok || a.RankID() != base.RankIDLow {
		t.Error("find low")
	}
}

// BINARY.md §6.3, TYPES.md §9.1's E3102 at read time: a nested keyed list refuses a repeated key,
// whatever its key type: binwire's verdicts.
func TestDuplicates(t *testing.T) {
	bincases.Run(t, "testdata/cases.json", map[string]func(string) error{
		"box":       func(path string) error { _, err := boxes.LoadBox(path); return err },
		"crate":     func(path string) error { _, err := boxes.LoadCrate(path); return err },
		"vault":     func(path string) error { _, err := boxes.LoadVault(path); return err },
		"ticketBox": func(path string) error { _, err := boxes.LoadTicketBox(path); return err },
		"trophy":    func(path string) error { _, err := boxes.LoadTrophy(path); return err },
	})
}
