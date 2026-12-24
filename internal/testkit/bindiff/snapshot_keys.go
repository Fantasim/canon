package bindiff

import (
	"encoding/binary"
	"slices"
	"strconv"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// headKeys are the keys that file, a file of v whose head binwire accepts, holds in its key column (BINARY.md §5.5), each as the wire text of a ref to it (§6.5): the column's own, but for codes, those of the entries they stand for; nil for a value that has no key column.
func headKeys(v *ir.Value, file []byte) (map[string]bool, error) {
	if !ir.IsContainer(v) {
		return nil, nil
	}
	f, err := frameOf(file)
	if err != nil {
		return nil, err
	}
	t := columnKey(v)
	s, err := parseSections(file[f.midAt:f.h-headTail], f.kind, f.r, file[flagsAt], columnForm(t))
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(s.keys))
	for _, k := range s.keys {
		out[keyText(t, k)] = true
	}
	return out, nil
}

// columnKey is the type of the keys v's key column holds: a table's own ids, else its key field's, a ref's at the end of its chain; where codes stand for them, Coded holds the codes.
func columnKey(v *ir.Value) ir.TypeRef {
	if v.Type.KeyedBy == nil {
		return ir.TypeRef{Kind: types.String, Coded: v.Type.Coded}
	}
	t := keyField(v).Type
	if t.Kind != types.Ref {
		return t
	}
	if leaf := ir.RefLeaf(t); leaf.Coded == nil {
		return *leaf.Key
	}
	return ir.RefLeaf(t)
}

// keyField is the field that keys v, a keyed list.
func keyField(v *ir.Value) *ir.Field {
	fields := v.Type.Elem.Named.(*ir.Record).Fields
	return fields[slices.IndexFunc(fields, func(f *ir.Field) bool { return f.Name == v.Type.KeyedBy.Name })]
}

// columnForm is the form of a key column whose keys are of type t (BINARY.md §5.5).
func columnForm(t ir.TypeRef) keyForm {
	switch {
	case t.Coded != nil || t.Kind == types.Int:
		return keyWide
	case t.Kind == types.Enum:
		return keyEnum
	}
	return keyString
}

// keyText is the wire text of key, one of a column whose keys are of type t: a String's bytes, an integer's decimal, an enum member's wire or, under @json(codes), its code (WIRE.md §5.9); a code is its entry's key.
func keyText(t ir.TypeRef, key []byte) string {
	switch columnForm(t) {
	case keyString:
		return string(key)
	case keyWide:
		var n int64
		_, _ = binary.Decode(key, binary.LittleEndian, &n)
		if t.Coded != nil {
			return t.Coded.Keys[slices.Index(t.Coded.Codes, n)]
		}
		return strconv.FormatInt(n, decimalBase)
	case keyEnum:
		en := t.Named.(*ir.Enum)
		m := en.Members[binary.LittleEndian.Uint32(key)]
		if en.JSONCodes {
			return strconv.FormatInt(m.Code, decimalBase)
		}
		return m.Wire
	}
	return ""
}

// chained is the first of values keyed by a ref into another of them that has no codes, "" for none. A ref to it ends its chain at that other one, where binwire.Verdict looks the key up too (BINARY.md §6.3) and a snapshot's reader does not (CODEGEN.md §5.11), so Reference cannot tell a key the one lacks from a key the other does.
func chained(p *ir.Package, values []*ir.Value) string {
	for _, v := range values {
		if v.Type.KeyedBy == nil {
			continue
		}
		t := keyField(v).Type
		if t.Kind != types.Ref {
			continue
		}
		leaf := ir.RefLeaf(t)
		if leaf.Coded == nil && leaf.Ref.Pkg == p.Name && slices.ContainsFunc(values, func(w *ir.Value) bool { return w != v && w.Name == leaf.Ref.Value }) {
			return v.Name
		}
	}
	return ""
}
