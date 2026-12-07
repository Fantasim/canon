package ir_test

import (
	"testing"

	"github.com/fantasim/canonlang/internal/value"
)

// BINARY.md §4.11, DECISIONS 606, FINGERPRINT.md §4.4: in {e in evs: {i in ins: T(e)}} the discriminant path of T(e) starts at the outer key (Source.KeyDepth 1), so Entry indexes evs, whose entries an encoder reads there, and not ins, which no discriminant path crosses.
func TestEntryOuterKey(t *testing.T) {
	pkgs := analyzeE2E(t, entryOuterKey)
	p := irPackageNamed(t, pkgs, "a")
	outer := valueOf(pkgs, "a", "outer").V.(*value.Map)
	var evs []*value.Ref
	for _, k := range outer.Keys {
		evs = append(evs, k.(*value.Ref))
	}
	checkEntries(t, p, evs, valueOf(pkgs, "a", "evs").V.(*value.Table).Entries)
	for _, k := range outer.Vals[0].(*value.Map).Keys {
		if e := p.Entry(k.(*value.Ref)); e != nil {
			t.Errorf("Entry(%s) = %v: no discriminant path crosses ins", k.(*value.Ref).Key.Text(), e)
		}
	}
}
