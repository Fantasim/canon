package binwire_test

import (
	"errors"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
)

// acrossCase is a value of hc read by a reader that looks refs up in the collections across names: the refusal's variant with its site and key, "" for a file read.
type acrossCase struct {
	name, value          string
	held, across         binwire.Held
	variant, site, refer string
}

// zonesSword and itemsSword name hc.zones and lib.items with sword alone.
var (
	zonesSword = binwire.Held{"hc.zones": {"sword": true}}
	itemsSword = binwire.Held{"lib.items": {"sword": true}}
)

// acrossCases: a ref is looked up in the collection it names itself, as `noEntry`, after its chain's closed id; never in the one its chain ends at, never through a `let` path, never in place of the file's own key column.
var acrossCases = []acrossCase{
	{name: "a key of its target", value: "link", across: binwire.Held{"hc.zones": {"axe": true}}},
	{name: "no key of its target", value: "link", across: zonesSword, variant: noEntryVariant, site: "Link.to", refer: "axe"},
	{name: "a target with no key", value: "link", across: binwire.Held{"hc.zones": nil}, variant: noEntryVariant, site: "Link.to", refer: "axe"},
	{name: "its chain's end lacks it", value: "link", across: itemsSword},
	{name: "a member no key of its target", value: "link", held: heldAll, across: zonesSword, variant: noEntryVariant, site: "Link.to", refer: "axe"},
	{name: "no member and no key", value: "link", held: heldNoAxe, across: zonesSword, variant: "unknownValue", site: "Link.to", refer: "axe"},
	{name: "another package's collection", value: "zones", across: itemsSword, variant: noEntryVariant, site: "Zone.item", refer: "axe"},
	{name: "the file's own value", value: "zones", across: zonesSword},
	{name: "a ref through a let path", value: "via", across: binwire.Held{"hc.set": nil, "hc.zones": nil, "lib.items": nil}},
}

// noEntryVariant is E8154's `noEntry`.
const noEntryVariant = "noEntry"

// BINARY.md §6 (item 2), §6.3, CODEGEN.md §5.8, §8a.12 CBR-02, CBR-14, DECISIONS 688, 774: a reader that looks refs up in collections other files hold (Reader.Across) refuses, at the ref and with `noEntry`, a key the collection the ref names lacks, where a ref into the file's own value is judged: after its chain's closed id. The end of a ref's chain, a target behind a `let` path and the file's own value are not looked up there, in both modes.
func TestVerdictAcross(t *testing.T) {
	pkgs := analyze(t, heldChainDir, nil)
	for _, c := range acrossCases {
		p, v := valueIn(t, pkgs, "hc", c.value)
		file, err := binwire.Encode(inputOf(t, p, v))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		for _, mode := range []binwire.Mode{binwire.Strict, binwire.TypeScript} {
			_, err := binwire.Verdict(p, v, file, binwire.Reader{Mode: mode, Held: c.held, Across: c.across})
			var r *binwire.RefusalError
			switch {
			case c.variant == "" && err != nil:
				t.Errorf("%s (mode %d): %v, want the file read", c.name, mode, err)
			case c.variant == "":
			case !errors.As(err, &r) || r.Variant != c.variant || r.Text(c.value) != acrossText(c, r.Offset):
				t.Errorf("%s (mode %d): %v, want %s of %s at %s", c.name, mode, err, c.variant, c.refer, c.site)
			case int(r.Offset) <= headSize(file) || string(file[r.Offset+1:][:len(c.refer)]) != c.refer:
				t.Errorf("%s (mode %d): refused at byte %d, which is no ref naming %s", c.name, mode, r.Offset, c.refer)
			}
		}
	}
}

// acrossText is the refusal of c at the ref at.
func acrossText(c acrossCase, at int64) string {
	if c.variant == noEntryVariant {
		return diag.E8154.TextNoEntry(c.value, at, c.site, c.refer)
	}
	return diag.E8154.TextUnknownValue(c.value, at, c.site, c.refer)
}
