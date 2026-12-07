package binwire_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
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

// noneArgShapesDir holds values typed by applications whose arguments cross a ref or a key, or whose expansion is optional.
const noneArgShapesDir = "testdata/nonearg"

// TYPES.md §11.1, §11.6, BINARY.md §4.3, §4.11, §6.3 (DECISIONS 606, 685): a value whose type's argument crosses a ref or a key (rx, rk), a dependent whose argument besides its discriminant crosses a ref (ry), and an applied record whose argument crosses a ref or a key, read by no match (ha, hp, hk, and hm in a dependent's arm), are written: a source leaving the record is not judged, and only a discriminant is read through Package.Entry; a required field whose expansion is optional holds its own absence (rg, the `00` of BINARY.md §4.3). Each is encoded, decoded, dumped as Decode reads it and re-encoded byte for byte. It fails when Encode follows a source the decoder does not judge, or writes a none expansion as an absent field.
func TestNoneArgShapes(t *testing.T) {
	pkgs := analyze(t, noneArgShapesDir, nil)
	for _, name := range []string{"rx", "rk", "ry", "rg", "ha", "hp", "hk", "hm"} {
		p, v := valueIn(t, pkgs, "na", name)
		file, err := binwire.Encode(inputOf(t, p, v))
		if err != nil {
			t.Errorf("%s: Encode: %v", name, err)
			continue
		}
		doc, err := binwire.Decode(file, p, v, nil)
		if err != nil {
			t.Errorf("%s: Decode: %v", name, err)
			continue
		}
		methods, _ := ir.DataMethods(p)
		if got, want := binwire.DumpNode(doc.Rows[0]), binwire.DumpValue(p, &v.Type, v.V, methods); got != want {
			t.Errorf("%s: DumpValue %q, Decode %q", name, want, got)
		}
		if again, err := binwire.Reencode(doc); err != nil || !bytes.Equal(again, file) {
			t.Errorf("%s: re-encode differs (%v)", name, err)
		}
	}
}

// TYPES.md §11.6 (DECISIONS 685): rg with its argument none is a required field computing Never, which verification refuses: Encode gives ErrInternal naming why, not the discriminant member a dependent type lacks.
func TestNoneArgEncodeWhy(t *testing.T) {
	p, v := valueIn(t, analyze(t, noneArgShapesDir, nil), "na", "rg")
	w := *v
	rec := *v.V.(*value.Record)
	rec.Fields = slices.Clone(rec.Fields)
	rec.Fields[0] = &value.None{}
	w.V = &rec
	_, err := binwire.Encode(inputOf(t, p, &w))
	if !errors.Is(err, binwire.ErrInternal) || strings.Contains(err.Error(), "discriminant") {
		t.Errorf("rg with its argument none: %v, want ErrInternal without a discriminant", err)
	}
}

// DECISIONS 606, TYPES.md §11.2: an argument that cannot be read is nil, and a discriminant read through it is ErrInternal, never a member: MemberIn of nonedisc's dependent type with its discriminant read from a parameter bound to nothing. A pin: it fails when a nil argument selects a member.
func TestNilArgumentSelectsNoMember(t *testing.T) {
	s := mustSample(t, samples(t), "fix.nonedisc")
	dep := s.v.Type.Named.(*ir.Record).Fields[1].Type
	dep.Args = []*ir.Source{{From: types.ArgParam}}
	rec := s.v.V.(*value.Record)
	if m, err := binwire.MemberIn(s.p, binwire.MemberScope{Params: []value.Value{nil}}, &dep, rec.Fields[1]); !errors.Is(err, binwire.ErrInternal) {
		t.Errorf("a discriminant read from a nil argument: member %d (%v), want ErrInternal", m, err)
	}
}
