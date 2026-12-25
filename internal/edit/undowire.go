package edit

import (
	"encoding/json"
	"slices"

	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// readWire is v's wire in scope's rules (nil for none), re-encoded with each symbol as the token
// it was read from, when a JSON source states v and v holds a symbol the decoder read there
// (DECISIONS 175); false otherwise.
func (a *applier) readWire(v value.Value, scope *types.Field) (json.RawMessage, bool, error) {
	p := provOf(v)
	if p == nil || p.Kind != value.ProvJSON || !holdsDecoded(v) {
		return nil, false, nil
	}
	raw, err := a.wireText(v, scope)
	if err != nil {
		return nil, false, err
	}
	return raw, true, nil
}

// holdsDecoded reports v holding a symbol read from a JSON source (a symbol with provenance).
func holdsDecoded(v value.Value) bool {
	return holdsLeaf(v, func(v value.Value) bool {
		sym, isSym := v.(*value.Symbol)
		return isSym && sym.P != nil
	})
}

// holdsLeaf reports v, or a value inside it, one leaf accepts, no ref followed.
func holdsLeaf(v value.Value, leaf func(value.Value) bool) bool {
	inside := func(e value.Value) bool { return e != nil && holdsLeaf(e, leaf) }
	switch x := v.(type) {
	case *value.Record:
		return slices.ContainsFunc(x.Fields, inside)
	case *value.List:
		return slices.ContainsFunc(x.Elems, inside)
	case *value.Map:
		return slices.ContainsFunc(x.Keys, inside) || slices.ContainsFunc(x.Vals, inside)
	case *value.Table:
		return slices.ContainsFunc(x.Entries, func(e *value.Record) bool { return holdsLeaf(e, leaf) })
	}
	return leaf(v)
}
