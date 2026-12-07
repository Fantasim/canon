package binwire_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/value"
)

// noneArgSamples are fix's values typed by an application one of whose arguments is an optional field, each written with that argument present.
var noneArgSamples = []string{"fix.nonearg", "fix.nonedisc", "fix.noneother", "fix.noneflags"}

// TYPES.md §11.6, BINARY.md §6.3 (DECISIONS 307, 685): with its arguments present a value is read and re-encoded; with the argument and the value both absent (`{}`, `{ a: ka }`) it is read too: only a present value whose argument reads none is refused. It fails when the decoder judges an absent value or an argument that is present.
func TestNoneArgAccepted(t *testing.T) {
	all := samples(t)
	for _, name := range noneArgSamples {
		s := mustSample(t, all, name)
		doc, err := decodeSample(s, s.file)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if again, err := binwire.Reencode(doc); err != nil || !bytes.Equal(again, s.file) {
			t.Errorf("%s: re-encode differs (%v)", name, err)
		}
	}
	absent := map[string][]byte{"fix.nonearg": {0}, "fix.nonedisc": {0}, "fix.noneother": {0, 2, 'k', 'a'}, "fix.noneflags": {0, 0}}
	for _, name := range noneArgSamples {
		s := mustSample(t, all, name)
		if _, err := decodeSample(s, withRow(absent[name])(slices.Clone(s.file))); err != nil {
			t.Errorf("%s with the value absent: %v", name, err)
		}
	}
}

// TYPES.md §11.6, BINARY.md §6.3 (DECISIONS 685): Encode never writes a present value whose argument reads none, which verification refuses: a value built so is ErrInternal, in a type function without a match as in a dependent one. It fails when Encode writes the value.
func TestNoneArgEncode(t *testing.T) {
	all := samples(t)
	for _, c := range []struct {
		name string
		arg  int
	}{{"fix.nonearg", 0}, {"fix.nonedisc", 0}, {"fix.noneother", 1}, {"fix.noneflags", 0}} {
		s := mustSample(t, all, c.name)
		v := *s.v
		rec := *v.V.(*value.Record)
		rec.Fields = slices.Clone(rec.Fields)
		rec.Fields[c.arg] = &value.None{}
		v.V = &rec
		if _, err := binwire.Encode(inputOf(t, s.p, &v)); !errors.Is(err, binwire.ErrInternal) {
			t.Errorf("%s with its argument none: %v, want ErrInternal", c.name, err)
		}
	}
}
