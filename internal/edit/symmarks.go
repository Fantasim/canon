package edit

import (
	"encoding/json"

	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// symMarks is what the typer knew of the symbols it made: the JSON token a FromJSON value wrote each decoded one with
// (DECISIONS 175), the keys given as path keys (API.md E25), and the words a Source qualified one through (`WB` of
// `WB.if`, DECISIONS 366); and the provenance of every value a FromJSON gave, which reads as a loaded file's.
type symMarks struct {
	decoded  map[*value.Prov]bool
	tokens   map[*value.Symbol]json.RawMessage
	pathKeys map[*value.Symbol]bool
	through  map[*value.Symbol][]string
}

func newSymMarks() *symMarks {
	return &symMarks{decoded: map[*value.Prov]bool{}, tokens: map[*value.Symbol]json.RawMessage{}, pathKeys: map[*value.Symbol]bool{}, through: map[*value.Symbol][]string{}}
}

// qualifier is the words a Source qualified s through, false when it gave s bare.
func (m *symMarks) qualifier(s *value.Symbol) ([]string, bool) {
	if m == nil {
		return nil, false
	}
	q, ok := m.through[s]
	return q, ok
}

// given reports v a value a FromJSON gave.
func (m *symMarks) given(v value.Value) bool { return m != nil && m.decoded[provOf(v)] }

// noteTokens notes each value of v, which the decoder read from f, and the token of every symbol.
func (m *symMarks) noteTokens(v value.Value, f *source.File) {
	if m == nil {
		return
	}
	if p := provOf(v); p != nil {
		m.decoded[p] = true
	}
	switch x := v.(type) {
	case *value.Symbol:
		if x.P != nil && x.P.Span.File == f.ID && int(x.P.Span.End) <= len(f.Content) {
			m.tokens[x] = f.Content[x.P.Span.Start:x.P.Span.End]
		}
	case *value.Record:
		m.noteAll(x.Fields, f)
	case *value.List:
		m.noteAll(x.Elems, f)
	case *value.Map:
		m.noteAll(x.Keys, f)
		m.noteAll(x.Vals, f)
	case *value.Table:
		for _, e := range x.Entries {
			m.noteTokens(e, f)
		}
	}
}

func (m *symMarks) noteAll(vs []value.Value, f *source.File) {
	for _, v := range vs {
		m.noteTokens(v, f)
	}
}

// pathKey reports s given as a path key: matched as a Canon name, then as a wire value (E25).
func (m *symMarks) pathKey(s *value.Symbol) bool {
	return m != nil && m.pathKeys[s]
}

// dependentKey is a name given as a key of a dependent key type, a symbol (TYPES.md 11.5).
func (tc *typing) dependentKey(lit Lit, kt types.Type) (value.Value, bool) {
	if !dependent(kt) {
		return nil, false
	}
	switch k := lit.(type) {
	case Key:
		return &value.Symbol{Name: string(k), T: kt}, true
	case PathKey:
		s := &value.Symbol{Name: string(k), T: kt}
		if tc.ty.marks != nil {
			tc.ty.marks.pathKeys[s] = true
		}
		return s, true
	}
	return nil, false
}
