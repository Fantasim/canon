package binwire_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// rowsOf are a value's rows and their type (BINARY.md §5.1): a list's elements, a table's records, else the value.
func rowsOf(v *ir.Value) (*ir.TypeRef, []value.Value) {
	switch x := v.V.(type) {
	case *value.List:
		if v.Type.Elem != nil {
			return v.Type.Elem, x.Elems
		}
	case *value.Table:
		rows := make([]value.Value, len(x.Entries))
		for i, r := range x.Entries {
			rows[i] = r
		}
		return v.Type.Elem, rows
	}
	return &v.Type, []value.Value{v.V}
}

// encoded is the file of ev, or false for a value with no binary form.
func encoded(t *testing.T, ev exampleValue) ([]byte, bool) {
	t.Helper()
	b, err := binwire.Encode(inputOf(t, ev.p, ev.v))
	if errors.Is(err, binwire.ErrNoForm) {
		return nil, false
	}
	if err != nil {
		t.Fatalf("%s.%s: %v", ev.p.Name, ev.v.Name, err)
	}
	return b, true
}

// allValues are the values of examples/, the vectors and the fixtures.
func allValues(t *testing.T) []exampleValue {
	t.Helper()
	out := exampleValues(t)
	for _, p := range slices.Concat(analyze(t, vectorsDir, nil), analyze(t, fixturesProject, nil)) {
		for _, v := range p.Values {
			out = append(out, exampleValue{p, v})
		}
	}
	return out
}

// BINARY.md §2, §8 (BIN-01, BIN-26): every value of examples/, the vectors and the fixtures decodes; each row's DumpNode equals DumpValue of the value, and the re-encode of the Doc, its tags from the Doc, equals the file.
func TestRoundTripExamples(t *testing.T) {
	for _, ev := range allValues(t) {
		file, ok := encoded(t, ev)
		if !ok {
			continue
		}
		name := ev.p.Name + "." + ev.v.Name
		doc, err := binwire.Decode(file, ev.v, carriedFns(ev.p, ev.v), nil)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		methods, _ := ir.DataMethods(ev.p)
		rowType, rows := rowsOf(ev.v)
		if len(doc.Rows) != len(rows) {
			t.Errorf("%s: %d rows, want %d", name, len(doc.Rows), len(rows))
			continue
		}
		for i, r := range rows {
			if got, want := binwire.DumpNode(doc.Rows[i]), binwire.DumpValue(ev.p, rowType, r, methods); got != want {
				t.Errorf("%s row %d:\n got %s\nwant %s", name, i, got, want)
			}
		}
		again, err := binwire.Reencode(doc)
		if err != nil || !bytes.Equal(again, file) {
			t.Errorf("%s: re-encode (%v):\n%x\nwant:\n%x", name, err, again, file)
		}
	}
}

// documentOf is the JSON document gen/json writes for v: its `$fns` when v carries them (WIRE.md §8).
func documentOf(t *testing.T, p *ir.Package, v *ir.Value) []byte {
	t.Helper()
	methods, _ := ir.DataMethods(p)
	fns, err := ir.PackageFns(carriedFns(p, v))
	if err != nil {
		t.Fatal(err)
	}
	b, err := (&wire.Document{Schema: v.Schema, Kind: v.Type.Kind, V: v.V, Fns: fns, Methods: methods}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// BINARY.md §2 (BIN-01; ADR-0028 adjudications A7, C9): for every value of examples/ and the vectors, Doc.Document equals the JSON document gen/json writes for it, `$fns` included where the value carries them.
func TestDocumentEqualsJSON(t *testing.T) {
	for _, ev := range allValues(t) {
		file, ok := encoded(t, ev)
		if !ok {
			continue
		}
		doc, err := binwire.Decode(file, ev.v, carriedFns(ev.p, ev.v), nil)
		if err != nil {
			t.Errorf("%s.%s: %v", ev.p.Name, ev.v.Name, err)
			continue
		}
		got, err := doc.Document()
		if want := documentOf(t, ev.p, ev.v); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s.%s (%v):\n%s\nwant:\n%s", ev.p.Name, ev.v.Name, err, got, want)
		}
	}
}

// CONFORMANCE §9.2, BINARY.md §4.11 (BIN-12): DumpValue computes a dependent value's arm through its discriminant as Encode does, refs resolved through the package: each row of mem's values dumps as Decode reads it, and mem.nested, which Encode refuses, dumps as "".
func TestDumpValueMember(t *testing.T) {
	pkgs := analyze(t, membersDir, nil)
	for _, name := range []string{"rewards", "bykey", "outers", "h"} {
		p, v := valueIn(t, pkgs, membersPkg, name)
		file, ok := encoded(t, exampleValue{p, v})
		if !ok {
			t.Fatalf("%s: no binary form", name)
		}
		doc, err := binwire.Decode(file, v, nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		methods, _ := ir.DataMethods(p)
		rowType, rows := rowsOf(v)
		for i, r := range rows {
			got := binwire.DumpValue(p, rowType, r, methods)
			if want := binwire.DumpNode(doc.Rows[i]); got == "" || got != want {
				t.Errorf("%s row %d: DumpValue %q, want %q", name, i, got, want)
			}
		}
	}
	p, v := valueIn(t, pkgs, membersPkg, "nested")
	methods, _ := ir.DataMethods(p)
	if got := binwire.DumpValue(p, &v.Type, v.V, methods); got != "" {
		t.Errorf("nested: DumpValue %q, want \"\"", got)
	}
}
