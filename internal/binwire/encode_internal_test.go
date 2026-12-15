package binwire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

var (
	irBool    = ir.TypeRef{Kind: types.Bool}
	irInt     = ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	irFloat   = ir.TypeRef{Kind: types.Float, Bits: 64}
	irFloat32 = ir.TypeRef{Kind: types.Float, Bits: 32}
)

// class is a hand-built record type, as both the checker and the IR know it.
type class struct {
	t  *types.RecordType
	ir *ir.Record
}

// field is one field of a hand-built record: its name, IR type and optionality.
type field struct {
	name string
	t    ir.TypeRef
	opt  bool
}

func newClass(pkg, name string, fields ...field) class {
	c := class{t: &types.RecordType{Pkg: pkg, Name: name}, ir: &ir.Record{Pkg: pkg, Name: name}}
	for i, f := range fields {
		c.t.Fields = append(c.t.Fields, &types.Field{Name: f.name, Index: i, WirePath: []string{f.name}})
		c.ir.Fields = append(c.ir.Fields, &ir.Field{Name: f.name, WirePath: []string{f.name}, Type: f.t, Optional: f.opt})
	}
	return c
}

func (c class) ref() ir.TypeRef { return ir.TypeRef{Kind: types.Record, Named: c.ir} }

func (c class) value(fields ...value.Value) *value.Record {
	return &value.Record{T: c.t, Fields: fields}
}

func listOf(t ir.TypeRef) ir.TypeRef { return ir.TypeRef{Kind: types.List, Elem: &t} }

func optOf(t ir.TypeRef) ir.TypeRef { return ir.TypeRef{Kind: types.Optional, Elem: &t} }

func list(vals ...value.Value) *value.List { return &value.List{Elems: vals} }

func num(n int64) *value.Int { return &value.Int{V: n, T: types.IntType} }

func boolean(b bool) *value.Bool { return &value.Bool{V: b} }

func none() *value.None { return &value.None{} }

// encodeOne encodes the value name of type t as the only value of a hand-built package.
func encodeOne(t ir.TypeRef, v value.Value) ([]byte, error) {
	iv := &ir.Value{Name: "v", Schema: "fix.V@00000000", Type: t, V: v}
	return Encode(&Input{Pkg: &ir.Package{Name: "fix"}, Value: iv})
}

// rowOf is the bytes of row 0 of a one-chunk file b.
func rowOf(t *testing.T, b []byte) []byte {
	t.Helper()
	h := binary.LittleEndian.Uint32(b[headSizeAt:])
	end := binary.LittleEndian.Uint32(b[h:])
	return b[h+4 : h+4+end]
}

// BINARY.md §3 (BIN-02): CRC-32C's check value.
func TestCRC32C(t *testing.T) {
	if got := crc([]byte("123456789")); got != 0xE3069283 {
		t.Errorf("crc = %#x, want 0xe3069283", got)
	}
}

// BINARY.md §7 (BIN-25), §5.3: each limit check at max+1 is a *LimitError with its What, in Limits and Encode alike.
func TestLimits(t *testing.T) {
	e := newEncoder("v", nil, instanceResults())
	var le *LimitError
	if err := e.checkCount(MaxCount + 1); !errors.As(err, &le) || le.What != LimitCount || e.checkCount(MaxCount) != nil {
		t.Errorf("checkCount: %v", err)
	}
	e.level = MaxDepth + 1
	if err := e.depth(); !errors.As(err, &le) || le.What != LimitDepth {
		t.Errorf("depth: %v", err)
	}
	if err := checkFile("v", MaxFileBytes+1); !errors.As(err, &le) || le.What != LimitFile || checkFile("v", MaxFileBytes) != nil {
		t.Errorf("checkFile: %v", err)
	}
	long := &ir.Value{Name: "v", Schema: "fix." + strings.Repeat("a", MaxSchemaBytes+1-len("fix.@00000000")) + "@00000000",
		Type: irInt, V: num(1)}
	for _, c := range bothWalks(long) {
		if !errors.As(c.err, &le) || le.What != LimitSchema || le.N != MaxSchemaBytes+1 {
			t.Errorf("%s of a %d-byte identifier: %v", c.name, len(long.Schema), c.err)
		}
	}
}

// walkResult is what one of Limits and Encode returned.
type walkResult struct {
	name string
	err  error
}

// bothWalks are Limits and Encode of v, as the only value of a hand-built package.
func bothWalks(v *ir.Value) []walkResult {
	_, err := Encode(&Input{Pkg: &ir.Package{Name: "fix"}, Value: v})
	return []walkResult{{"Limits", Limits(&ir.Package{Name: "fix"}, v)}, {"Encode", err}}
}

// BINARY.md §7 (BIN-25): `record Node { next: Node? }` nests 512 levels, not 513, in Limits and Encode alike.
func TestLimitsDepth(t *testing.T) {
	node := newClass("fix", "Node")
	node.t.Fields = []*types.Field{{Name: "next", WirePath: []string{"next"}}}
	node.ir.Fields = []*ir.Field{{Name: "next", WirePath: []string{"next"}, Type: node.ref(), Optional: true}}
	for _, c := range []struct {
		levels int
		deep   bool
	}{{MaxDepth, false}, {MaxDepth + 1, true}} {
		var v value.Value = none()
		for range c.levels {
			v = node.value(v)
		}
		iv := &ir.Value{Name: "v", Schema: "fix.Node@00000000", Type: node.ref(), V: v}
		for _, w := range bothWalks(iv) {
			var le *LimitError
			if got := errors.As(w.err, &le) && le.What == LimitDepth; got != c.deep || !c.deep && w.err != nil {
				t.Errorf("%s of %d levels: %v", w.name, c.levels, w.err)
			}
		}
	}
}

// BINARY.md §4.7, §4.13 (BIN-08, BIN-14): a list of `record M {}` has no form, a list of `M?` has one.
func TestZeroSizeEncode(t *testing.T) {
	m := newClass("fix", "M")
	holder := newClass("fix", "H", field{"ms", listOf(m.ref()), false})
	if _, err := encodeOne(listOf(m.ref()), list(m.value())); !errors.Is(err, ErrNoForm) {
		t.Errorf("[M]: %v, want ErrNoForm", err)
	}
	if _, err := encodeOne(holder.ref(), holder.value(list(m.value()))); !errors.Is(err, ErrNoForm) {
		t.Errorf("a field [M]: %v, want ErrNoForm", err)
	}
	opts := newClass("fix", "O", field{"ms", listOf(optOf(m.ref())), false})
	b, err := encodeOne(opts.ref(), opts.value(list(m.value(), none())))
	if want := []byte{2, 1}; err != nil || !bytes.Equal(rowOf(t, b), want) {
		t.Errorf("[M?]: %v, row %x, want %x", err, rowOf(t, b), want)
	}
	if _, err := encodeOne(listOf(optOf(m.ref())), list(m.value(), none())); err != nil {
		t.Errorf("a list value [M?]: %v", err)
	}
}

// BINARY.md §4.1 (BIN-03): −0.0 is written +0.0, as Float and as Float32.
func TestNegativeZeroEncode(t *testing.T) {
	c := newClass("fix", "Z", field{"f", irFloat, false}, field{"g", irFloat32, false})
	neg := math.Copysign(0, -1)
	b, err := encodeOne(c.ref(), c.value(&value.Float{V: neg}, &value.Float{V: neg}))
	if want := make([]byte, 12); err != nil || !bytes.Equal(rowOf(t, b), want) {
		t.Errorf("-0.0: %v, row %x, want %x", err, rowOf(t, b), want)
	}
}

// BINARY.md §4.7 (BIN-08): a present element of `[Bool?]` is one byte: `[true, none, false]` is 03 05 01 00.
func TestBoolOptElements(t *testing.T) {
	c := newClass("fix", "B", field{"xs", listOf(optOf(irBool)), false})
	b, err := encodeOne(c.ref(), c.value(list(boolean(true), none(), boolean(false))))
	if want := []byte{3, 5, 1, 0}; err != nil || !bytes.Equal(rowOf(t, b), want) {
		t.Errorf("[true, none, false]: %v, row %x, want %x", err, rowOf(t, b), want)
	}
}

// BINARY.md §5.4 (BIN-18): an empty table and an empty list are head-only files, C = 0 and H the file's length.
func TestEmptyCollections(t *testing.T) {
	c := newClass("fix", "E", field{"n", irInt, false})
	elem := c.ref()
	for _, cs := range []struct {
		name string
		t    ir.TypeRef
		v    value.Value
	}{{"table", ir.TypeRef{Kind: types.Table, Elem: &elem}, &value.Table{}}, {"list", listOf(irInt), list()}} {
		b, err := encodeOne(cs.t, cs.v)
		if err != nil || int(binary.LittleEndian.Uint32(b[headSizeAt:])) != len(b) || binary.LittleEndian.Uint32(b[20:]) != 0 {
			t.Errorf("empty %s: %v, %x", cs.name, err, b)
		}
	}
}

// BINARY.md §5.2, §5.7 (BIN-16, BIN-22): the value Package.FnsValue names has flag 01 and the block; another value of the package has flag 00 and no block, and Fns given for it is ErrInternal; only translated fns set no flag.
func TestFlagsFns(t *testing.T) {
	total := &ir.ExportFn{Name: "total", Kind: ir.FnPrecomputed, Result: irInt, Value: num(3)}
	p := &ir.Package{Name: "fix", FnsValue: "a", Fns: []*ir.ExportFn{total}}
	a := &ir.Value{Name: "a", Schema: "fix.a@00000000", Type: irInt, V: num(1)}
	b := &ir.Value{Name: "b", Schema: "fix.b@00000000", Type: irInt, V: num(2)}
	fns, err := ir.PackageFns(p.Fns)
	if err != nil {
		t.Fatal(err)
	}
	carrier, err := Encode(&Input{Pkg: p, Value: a, Fns: fns})
	other, otherErr := Encode(&Input{Pkg: p, Value: b})
	if err != nil || otherErr != nil || carrier[13] != FlagFns || other[13] != 0 || len(carrier) <= len(other) {
		t.Errorf("carrier %v %x, other %v %x", err, carrier, otherErr, other)
	}
	if _, err := Encode(&Input{Pkg: p, Value: b, Fns: fns}); !errors.Is(err, ErrInternal) {
		t.Errorf("fns for b: %v, want ErrInternal", err)
	}
	translated := &ir.Package{Name: "fix", FnsValue: "a", Fns: []*ir.ExportFn{{Name: "f", Kind: ir.FnTranslated, Result: irInt}}}
	empty, err := ir.PackageFns(translated.Fns)
	if got, encErr := Encode(&Input{Pkg: translated, Value: a, Fns: empty}); err != nil || encErr != nil || got[13] != 0 {
		t.Errorf("translated only: %v %v %x", err, encErr, got)
	}
}

// BINARY.md §4.11 (BIN-12): a discriminant crossing a ref in a package whose Entry is nil, or a member whose arm does not fit the value, is ErrInternal, never a guessed arm.
func TestDependentInternal(t *testing.T) {
	kind := &ir.Enum{Pkg: "fix", Name: "Kind", Members: []*ir.EnumMember{{Name: "a"}, {Name: "b", Index: 1}}}
	kindT := &types.EnumType{Pkg: "fix", Name: "Kind", Members: []*types.Member{{Name: "a"}, {Name: "b", Index: 1}}}
	str := ir.TypeRef{Kind: types.String}
	dep := &ir.Dependent{Pkg: "fix", Name: "P", Disc: &ir.TypeRef{Kind: types.Enum, Named: kind}, ByMember: []int{0, 1},
		Branches: []*ir.Branch{{Name: "a", Type: irInt}, {Name: "b", Type: str}}}
	app := ir.TypeRef{Kind: types.TypeApp, Named: dep, Args: []*ir.Source{{From: types.ArgField, WirePath: []string{"kind"}}}}
	task := newClass("fix", "Task", field{"kind", ir.TypeRef{Kind: types.Enum, Named: kind}, false}, field{"p", app, false})
	ok, err := encodeOne(task.ref(), task.value(&value.Member{Enum: kindT, Index: 1}, &value.Str{V: "x"}))
	if want := []byte{1, 1, 1, 'x'}; err != nil || !bytes.Equal(rowOf(t, ok), want) {
		t.Errorf("b => String: %v, row %x, want %x", err, rowOf(t, ok), want)
	}
	if _, err := encodeOne(task.ref(), task.value(&value.Member{Enum: kindT}, &value.Str{V: "x"})); !errors.Is(err, ErrInternal) {
		t.Errorf("a String under the Int arm: %v, want ErrInternal", err)
	}
	target := &types.Collection{Kind: types.CollLet, Pkg: "fix", Name: "tasks"}
	viaRef := ir.TypeRef{Kind: types.TypeApp, Named: dep, Args: []*ir.Source{{From: types.ArgField, WirePath: []string{"task"}}}}
	dep.DiscPath = []string{"kind"}
	holder := newClass("fix", "H", field{"task", ir.TypeRef{Kind: types.Ref, Key: &str}, false}, field{"p", viaRef, false})
	r := &value.Ref{T: &types.RefType{Target: target}, Key: value.Key{S: "t1"}}
	if _, err := encodeOne(holder.ref(), holder.value(r, num(1))); !errors.Is(err, ErrInternal) {
		t.Errorf("a ref crossed with a nil Entry: %v, want ErrInternal", err)
	}
}

// BINARY.md §4.2, owed 119: a member built by hand without its Enum is refused with ErrInternal, never a nil dereference; Canon-built IR always sets it.
func TestEnumWithoutType(t *testing.T) {
	kind := &ir.Enum{Pkg: "fix", Name: "Kind", Members: []*ir.EnumMember{{Name: "a"}}}
	if _, err := encodeOne(ir.TypeRef{Kind: types.Enum, Named: kind}, &value.Member{}); !errors.Is(err, ErrInternal) {
		t.Errorf("a member without its enum: %v, want ErrInternal", err)
	}
}

// BINARY.md §9 (BIN-17, BIN-27): an identifier of 486 bytes ends at byte 512, where Marker reads it; a 26-byte prefix with L = 0 has no marker.
func TestMarker(t *testing.T) {
	id := "fix." + strings.Repeat("a", MaxSchemaBytes-len("fix.@00000000")) + "@00000000"
	b, err := Encode(&Input{Pkg: &ir.Package{Name: "fix"}, Value: &ir.Value{Name: "v", Schema: id, Type: irInt, V: num(1)}})
	if err != nil || string(b[markerFixed:MarkerBytes]) != id {
		t.Fatalf("%v: the identifier does not end at byte 512", err)
	}
	if got, ok := Marker(b[:MarkerBytes]); !ok || got != id {
		t.Errorf("Marker of the first 512 bytes: %q %v", got, ok)
	}
	if got, ok := Marker(b[:MarkerBytes-1]); ok {
		t.Errorf("Marker of 511 bytes: %q, want none", got)
	}
	prefix := append(append(Magic[:0:0], Magic[:]...), make([]byte, markerFixed-len(Magic))...)
	if got, ok := Marker(prefix); ok {
		t.Errorf("Marker of L = 0: %q, want none", got)
	}
}

// BINARY.md §5.7, §7 (BIN-22, BIN-25): the package functions' results nest from level 2 (the block's row is level 1): in the carrier, a result 511 records deep is within the limit and one 512 deep is LimitDepth, in Limits and Encode alike.
func TestLimitsPackageFns(t *testing.T) {
	node := newClass("fix", "Node")
	node.t.Fields = []*types.Field{{Name: "next", WirePath: []string{"next"}}}
	node.ir.Fields = []*ir.Field{{Name: "next", WirePath: []string{"next"}, Type: node.ref(), Optional: true}}
	a := &ir.Value{Name: "a", Schema: "fix.a@00000000", Type: irInt, V: num(1)}
	for _, c := range []struct {
		levels int
		deep   bool
	}{{MaxDepth - 1, false}, {MaxDepth, true}} {
		var deep value.Value = none()
		for range c.levels {
			deep = node.value(deep)
		}
		p := &ir.Package{Name: "fix", FnsValue: "a", Fns: []*ir.ExportFn{{Name: "f", Kind: ir.FnPrecomputed, Result: node.ref(), Value: deep}}}
		fns, err := ir.PackageFns(p.Fns)
		if err != nil {
			t.Fatal(err)
		}
		_, encErr := Encode(&Input{Pkg: p, Value: a, Fns: fns})
		for _, w := range []walkResult{{"Limits", Limits(p, a)}, {"Encode", encErr}} {
			var le *LimitError
			if got := errors.As(w.err, &le) && le.What == LimitDepth; got != c.deep || !c.deep && w.err != nil {
				t.Errorf("%s of a %d-deep package fn result: %v", w.name, c.levels, w.err)
			}
		}
	}
}
