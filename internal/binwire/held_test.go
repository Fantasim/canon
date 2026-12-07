package binwire_test

import (
	"errors"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
)

// BINARY.md §6.3 "A ref" (BIN-24): a ref ending at a code is looked up in a held set by its key's wire text (fix.awards); fix.use's ref into fix.specs is looked up only in a held set naming fix.specs: a held key is read, a key the set lacks (an empty set too) is `unknownValue` at the ref, another table or nil looks nothing up; Vector 7's domain keys and its refs into its own table are never looked up in a held set.
func TestHeldRefs(t *testing.T) {
	all := samples(t)
	flow := mustSample(t, all, "flow.statuses")
	if _, err := binwire.Decode(flow.file, flow.p, flow.v, binwire.Held{"flow.statuses": {}}); err != nil {
		t.Errorf("flow.statuses, its own table held with no key: %v", err)
	}
	awards := mustSample(t, all, "fix.awards")
	_, err := binwire.Decode(awards.file, awards.p, awards.v, binwire.Held{"fix.badges": {"founder": true}})
	wantAward := diag.E8154.TextUnknownValue("awards.cbin", 0x60, "Award.badge", "veteran")
	if r := (*binwire.RefusalError)(nil); !errors.As(err, &r) || r.Variant != "unknownValue" || r.Offset != 0x60 || r.Error() != wantAward {
		t.Errorf("fix.awards, its coded ref's key not held: %v, want %s", err, wantAward)
	}
	s := mustSample(t, all, "fix.use")
	at := int64(headSize(s.file) + 4 + 1)
	want := diag.E8154.TextUnknownValue(s.v.Name+".cbin", at, "Use.spec", "x")
	cases := []struct {
		name    string
		held    binwire.Held
		refused bool
	}{
		{"nil", nil, false},
		{"another table named", binwire.Held{"fix.other": {}}, false},
		{"the key held", binwire.Held{"fix.specs": {"x": true}}, false},
		{"another key held", binwire.Held{"fix.specs": {"y": true}}, true},
		{"no key held", binwire.Held{"fix.specs": {}}, true},
	}
	for _, c := range cases {
		_, err := binwire.Decode(s.file, s.p, s.v, c.held)
		var r *binwire.RefusalError
		switch {
		case !c.refused && err != nil:
			t.Errorf("%s: %v, want the file read", c.name, err)
		case c.refused && (!errors.As(err, &r) || r.Variant != "unknownValue" || r.Offset != at || r.Error() != want):
			t.Errorf("%s: %v, want %s", c.name, err, want)
		}
	}
}
