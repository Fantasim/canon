package coded_test

import (
	"testing"

	"example.com/data/bincases"
	coded "example.com/data/go/coded"
)

// CODEGEN.md §5.9, BINARY.md §5.5, §6.1 step 12, §6.2 step 4, §8 rule 9 (ADR-0028 §7 test 10): each case's file is opened with its loader and its error is binwire's verdict, "ok" for none: keyRange before keyCode, noRow naming the first member in code order without a row, codeField.
func TestCodedRefusals(t *testing.T) {
	bincases.Run(t, "testdata/cases.json", map[string]func(string) error{
		"badges":  func(path string) error { _, err := coded.LoadBadges(path); return err },
		"streams": func(path string) error { _, err := coded.LoadStreams(path); return err },
		"medals":  func(path string) error { _, err := coded.LoadMedals(path); return err },
	})
}

// CODEGEN.md §5.3, §5.9 (ADR-0028 §5.6, §5.11, §7 test 10): rows stay in file order, and Get of every member, the retired one included, is the row holding its id, the row Find and FindBy<code> return too: in the vector as built, whose rows are in entry order, and in a file whose rows are in reverse entry order, which a container indexing its rows by id position would answer wrongly. A code no member holds finds no row.
func TestCodedGet(t *testing.T) {
	for _, c := range []struct {
		path  string
		first coded.BadgeID
	}{
		{"testdata/badges.cbin", coded.BadgeIDFounder},
		{"testdata/reversed.cbin", coded.BadgeIDChampion},
	} {
		badges, err := coded.LoadBadges(c.path)
		if err != nil {
			t.Fatalf("%s: %v", c.path, err)
		}
		if got := badges.At(0).ID(); got != c.first {
			t.Errorf("%s: row 0 is %s, want %s: rows stay in file order", c.path, got, c.first)
		}
		n := 0
		for id := range coded.BadgeIDMembers() {
			n++
			row := badges.Get(id)
			if row.ID() != id || row.Code() != id.Code() || row.Retired() != id.Retired() {
				t.Errorf("%s: Get(%s) is the row of %s (code %d, retired %v)", c.path, id, row.ID(), row.Code(), row.Retired())
			}
			if found, ok := badges.Find(id.String()); !ok || found != row {
				t.Errorf("%s: Find(%q) is not Get(%s)", c.path, id.String(), id)
			}
			if found, ok := badges.FindByCode(id.Code()); !ok || found != row {
				t.Errorf("%s: FindByCode(%d) is not Get(%s)", c.path, id.Code(), id)
			}
		}
		if n != badges.Len() || n != coded.BadgeIDCount {
			t.Errorf("%s: %d members, %d rows, BadgeIDCount %d", c.path, n, badges.Len(), coded.BadgeIDCount)
		}
		if row, ok := badges.FindByCode(4); ok {
			t.Errorf("%s: FindByCode(4) is %s: no member holds 4", c.path, row.ID())
		}
	}
	streams, err := coded.LoadStreams("testdata/streams.cbin")
	if err != nil {
		t.Fatal(err)
	}
	for id := range coded.StreamIDMembers() {
		row := streams.Get(id)
		if found, ok := streams.FindByIndex(id.Code()); row.ID() != id || !ok || found != row {
			t.Errorf("streams: Get(%s) is the row of %s, FindByIndex(%d) %v", id, row.ID(), id.Code(), ok)
		}
	}
}

// CODEGEN.md §5.9, §5.11 (ADR-0028 §5.6, D12): a coded table loaded through the snapshot builds its rowOf too: Get of every member is the row holding its id, the row Find and FindByCode return, in the file as built and in one whose rows are in reverse entry order. Medals, whose codes are not in entry order, answer the same through Open.
func TestCodedSnapshotGet(t *testing.T) {
	for _, dir := range []string{"testdata/snap", "testdata/snaprev"} {
		snap, err := coded.LoadCodedSnapshot(dir)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		pins := snap.Pins()
		for id := range coded.PinIDMembers() {
			row := pins.Get(id)
			found, ok := pins.Find(id.String())
			byCode, okCode := pins.FindByCode(id.Code())
			if row.ID() != id || !ok || found != row || !okCode || byCode != row {
				t.Errorf("%s: Get(%s) is the row of %s; Find %v, FindByCode %v", dir, id, row.ID(), ok && found == row, okCode && byCode == row)
			}
		}
	}
	medals, err := coded.LoadMedals("testdata/medals.cbin")
	if err != nil {
		t.Fatal(err)
	}
	for id := range coded.MedalIDMembers() {
		row := medals.Get(id)
		if found, ok := medals.Find(id.String()); row.ID() != id || row.Retired() != id.Retired() || !ok || found != row {
			t.Errorf("medals: Get(%s) is the row of %s, Find %v", id, row.ID(), ok && found == row)
		}
	}
}
