package binwire_test

import (
	"bytes"
	"errors"
	"regexp"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// keyDepthValues are mem's values reading a dependent map's key by its depth (TYPES.md §11.5, DECISIONS 682): the outer key, the inner, the outer down a path (`U(o.x)`), the outermost and the middle of three, a shadowing binder; each writes arm 0 (a Bool), then arm 1 (the String "zz", the row's last bytes), where the key at any other depth selects the other arm.
var keyDepthValues = []string{"kouter", "kinner", "kpath", "kthree", "kmiddle", "kshadow"}

// depArms are the dependent nodes of a dump, `D` and the arm, in order: one digit, as the value's dump follows it.
var depArms = regexp.MustCompile(`D[0-9]`)

// zzTail is a row ending with tag 1 and the String "zz" (BINARY.md §4.4, §4.11).
var zzTail = []byte{1, 2, 'z', 'z'}

// TYPES.md §11.5, DECISIONS 682, BINARY.md §4.11 (BIN-12), §6.3: a dependent map's value reads the key of the map ir.Source.KeyDepth counts out from the innermost: Encode and Limits accept every key-depth value, the tags are that key's discriminant's members (D0 then D1; the key at another depth gives D1 then D0), DumpValue computes them alike, Decode accepts those bytes and re-encodes them, and the other tag on the String reads the arm it names, a Bool, refused `boolByte` at the String's length byte: a key's discriminant crosses a ref, so the tag is the value's arm.
func TestKeyDepth(t *testing.T) {
	pkgs := analyze(t, membersDir, nil)
	for _, name := range keyDepthValues {
		p, v := valueIn(t, pkgs, membersPkg, name)
		if err := binwire.Limits(p, v); err != nil {
			t.Errorf("%s: Limits: %v", name, err)
		}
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
		got := binwire.DumpNode(doc.Rows[0])
		if arms := depArms.FindAllString(got, -1); !slices.Equal(arms, []string{"D0", "D1"}) {
			t.Errorf("%s: arms %v, want [D0 D1]: %s", name, arms, got)
		}
		if want := binwire.DumpValue(p, &v.Type, v.V, methods); got != want {
			t.Errorf("%s: DumpValue %q, Decode %q", name, want, got)
		}
		if again, err := binwire.Reencode(doc); err != nil || !bytes.Equal(again, file) {
			t.Errorf("%s: re-encode differs (%v)", name, err)
		}
		otherTag(t, name, p, v, file)
	}
}

// otherTag checks that file with its last tag written 0 is refused `boolByte` at the String's length byte.
func otherTag(t *testing.T, name string, p *ir.Package, v *ir.Value, file []byte) {
	t.Helper()
	row := rowOf(file)
	if !bytes.HasSuffix(row, zzTail) {
		t.Errorf("%s: row %x does not end with %x", name, row, zzTail)
		return
	}
	other := editRow(func(r []byte) []byte { r[len(r)-len(zzTail)] = 0; return r })(slices.Clone(file))
	_, err := binwire.Decode(other, p, v, nil)
	at := int64(headSize(file) + 4 + len(row) - len(zzTail) + 1)
	want := diag.E8154.TextBoolByte(v.Name+".cbin", at, int64(zzTail[1]))
	var r *binwire.RefusalError
	if !errors.As(err, &r) || r.Variant != "boolByte" || r.Offset != at || r.Error() != want {
		t.Errorf("%s with the other tag: %v, want %s", name, err, want)
	}
}

// TYPES.md §11.5, DECISIONS 682, BINARY.md §4.11 (BIN-12): mem.nested reads the outer key (ea, count) under the inner one (sx, place): Encode writes member 0, the outer key's, where the inner key's would be 1; Limits accepts it.
func TestNestedBinder(t *testing.T) {
	p, v := valueIn(t, analyze(t, membersDir, nil), membersPkg, "nested")
	file, err := binwire.Encode(inputOf(t, p, v))
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	doc, err := binwire.Decode(file, p, v, nil)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got := binwire.DumpNode(doc.Rows[0]); !slices.Equal(depArms.FindAllString(got, -1), []string{"D0"}) {
		t.Errorf("read %s, want the arm of count, D0", got)
	}
	if err := binwire.Limits(p, v); err != nil {
		t.Errorf("Limits: %v", err)
	}
}

// TYPES.md §11.5, §11.1, FINGERPRINT.md §4.4: a key source reads only the keys of the dependent maps between it and its record or arm: MemberIn of kouter's inner value with no key or one key in scope is ErrInternal (key(1) out of range), with both keys member 0; a record field or a dependent arm reading a key of a map outside it is refused by Limits and DumpValue, never resolved to that outer key.
func TestKeyScope(t *testing.T) {
	pkgs := analyze(t, membersDir, nil)
	p, kv := valueIn(t, pkgs, membersPkg, "kouter")
	outer := kv.V.(*value.Map)
	inner := outer.Vals[0].(*value.Map)
	dep := kv.Type.Elem.Elem
	for n, keys := range [][]value.Value{nil, {inner.Keys[0]}} {
		if _, err := binwire.MemberIn(p, binwire.MemberScope{Keys: keys}, dep, inner.Vals[0]); !errors.Is(err, binwire.ErrInternal) {
			t.Errorf("%d keys in scope: %v, want ErrInternal", n, err)
		}
	}
	if m, err := binwire.MemberIn(p, binwire.MemberScope{Keys: []value.Value{outer.Keys[0], inner.Keys[0]}}, dep, inner.Vals[0]); err != nil || m != 0 {
		t.Errorf("both keys in scope: member %d (%v), want 0", m, err)
	}
	_, bk := valueIn(t, pkgs, membersPkg, "bykey")
	cases := []struct {
		name string
		t    *ir.TypeRef
		v    value.Value
	}{
		{"record", recordReadingKey(bk.Type.Named.(*ir.Record).Fields[1].Type), bk.V.(*value.Record).Fields[1]},
		{"arm", armReadingOuterKey(kv.Type), kv.V},
	}
	methods, _ := ir.DataMethods(p)
	for _, c := range cases {
		w := *kv
		w.Type, w.V = *c.t, c.v
		if err := binwire.Limits(p, &w); !errors.Is(err, binwire.ErrInternal) {
			t.Errorf("%s reading an outer key: Limits %v, want ErrInternal", c.name, err)
		}
		if got := binwire.DumpValue(p, &w.Type, w.V, methods); got != "" {
			t.Errorf("%s reading an outer key: DumpValue %q, want \"\"", c.name, got)
		}
	}
}

// recordReadingKey is bykey.targets' type `{e in evs: Target(e)}` with Target's field reading key(0)["shape"], a key of no map inside Target.
func recordReadingKey(m ir.TypeRef) *ir.TypeRef {
	elem := *m.Elem
	rec := *elem.Named.(*ir.Record)
	f := *rec.Fields[0]
	f.Type.Args = []*ir.Source{{From: types.ArgKey, WirePath: []string{"shape"}}}
	rec.Fields = []*ir.Field{&f}
	elem.Named = &rec
	m.Elem = &elem
	return &m
}

// armReadingOuterKey is kouter's type with W's text arm itself W(key(1)), a key of a map outside the arm.
func armReadingOuterKey(m ir.TypeRef) *ir.TypeRef {
	in := *m.Elem
	app := *in.Elem
	w := *app.Named.(*ir.Dependent)
	text := *w.Branches[1]
	text.Type = ir.TypeRef{Kind: types.TypeApp, Named: app.Named, Args: app.Args}
	w.Branches = []*ir.Branch{w.Branches[0], &text}
	app.Named = &w
	in.Elem = &app
	m.Elem = &in
	return &m
}
