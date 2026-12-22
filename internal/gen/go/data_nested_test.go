package gogen_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
)

// BINARY.md §6.3, TYPES.md §9.1's E3102 at read time: a nested keyed list refuses a repeated key (`keyRepeat`), whatever its key type: an Int, a plain enum, a @codes enum, a ref into a keyed list and a ref held as another package's closed id.
func TestDataBoxesRuns(t *testing.T) {
	t.Parallel()
	d := buildDataSources(t, map[string]string{"base/base.canon": boxesBaseSource, "boxes/boxes.canon": boxesSource})
	held := binwire.Held{"base.ranks": {"low": true, "top": true}}
	at := func(v, label string) (binValue, int) {
		bv := d.value(t, "boxes", v)
		return bv, bv.itemAt(t, label)
	}
	box, item := at("box", "box.items[1].a")
	crate, slot := at("crate", "crate.slots[1].size")
	vault, bin := at("vault", "vault.bins[1].grade")
	tickets, ticket := at("ticketBox", "ticketBox.tickets[1].label")
	trophy, award := at("trophy", "trophy.awards[1].rank")
	data := d.badCases(t, "boxes", held, []dataCase{
		{"dupbox", "box", sealed(box.file, setByte(item, 2)), "keyRepeat"},
		{"dupcrate", "crate", sealed(crate.file, setByte(slot, 0)), "keyRepeat"},
		{"dupvault", "vault", sealed(vault.file, setByte(bin, 0)), "keyRepeat"},
		{"dupticketbox", "ticketBox", sealed(tickets.file, replaceAt(ticket+1, "a")), "keyRepeat"},
		{"duptrophy", "trophy", sealed(trophy.file, replaceAt(award+1, "low")), "keyRepeat"},
	})
	for name, bv := range map[string]binValue{"box": box, "crate": crate, "vault": vault, "ticketbox": tickets, "trophy": trophy} { //canon:unordered each file alone
		data["good/"+name+".cbin"] = bv.file
	}
	d.runBuilt(t, "go/boxes", "testdata/smoke/data_boxes_test.go", data)
}
