package gentabledata_test

import (
	"testing"

	"example.com/data/bincases"
	p "example.com/data/gentabledata/out/go"
)

// BINARY.md §4.7: a nested table's rows keep file order, a row's retired bit is its retired flag.
func TestTableFieldGood(t *testing.T) {
	s, err := p.LoadShelf("testdata/good/shelf.cbin")
	if err != nil {
		t.Fatal(err)
	}
	slots := s.Slots()
	if slots.Len() != 2 || slots.At(0).ID() != "a" || slots.At(1).ID() != "b" {
		t.Fatalf("slots: %d rows", slots.Len())
	}
	if slots.At(0).Retired() || !slots.At(1).Retired() || slots.At(1).N() != 2 {
		t.Error("retired flags")
	}
	if b, ok := slots.Find("b"); !ok || b.N() != 2 {
		t.Error("find b")
	}
	spare, ok := s.Spare()
	if c, found := spare.Find("c"); !ok || !found || c.N() != 3 {
		t.Errorf("spare: %v, %v", ok, found)
	}
}

// An absent optional table is none; a present one with no rows is an empty table.
func TestTableFieldNone(t *testing.T) {
	s, err := p.LoadShelf("testdata/good/nospare.cbin")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Spare(); ok {
		t.Error("nospare: spare is present")
	}
	e, err := p.LoadShelf("testdata/good/emptyspare.cbin")
	if err != nil {
		t.Fatal(err)
	}
	if spare, ok := e.Spare(); !ok || spare.Len() != 0 {
		t.Errorf("emptyspare: %v, %d rows", ok, spare.Len())
	}
}

// BINARY.md §4.7, §6.3: a key that is no word, a repeated key, a retired bit past the entries and a ref naming no slot fail the load as binwire's verdicts say.
func TestTableFieldBad(t *testing.T) {
	bincases.Run(t, "testdata/cases.json", map[string]func(string) error{
		"shelf": func(path string) error { _, err := p.LoadShelf(path); return err },
	})
}

// DECISIONS 288: a ref into a table field reads as the field's id type.
func TestTableFieldRef(t *testing.T) {
	s, err := p.LoadShelf("testdata/good/shelf.cbin")
	if err != nil {
		t.Fatal(err)
	}
	if fav, ok := s.Slots().Find(s.FavID()); !ok || fav.N() != 2 {
		t.Errorf("fav = %v, %v", fav, ok)
	}
	next, ok := s.NextID()
	if got, found := s.Slots().Find(next); !ok || !found || got.N() != 1 {
		t.Errorf("next = %v, %v", got, found)
	}
}
