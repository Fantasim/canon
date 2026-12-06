package ir

import (
	"math"
	"math/big"
	"slices"

	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// IDSet is the id of a public coded table (CODEGEN.md §5.3, DECISIONS 619; IMPLEMENTATION-PLAN §4.5): Table its qualified let, Bits and Signed its code field's integer type (aliases expanded, refinements dropped), Keys, Codes and Retired its entries in entry order, Index how a code finds its position (CodeIndexOf of Codes).
type IDSet struct {
	Table   string
	Bits    int
	Signed  bool
	Keys    []string
	Codes   []int64
	Retired []bool
	Index   CodeIndex
	defines letDefines
}

// letDefines is the let's @cpp(defines:) and its place among the package's declarations, which order its defines (CODEGEN.md §2.7, §7.9).
type letDefines struct {
	prefix  string
	present bool
	order   int
}

// CodeIndexKind is how a code finds its member's position: CodeOffset, CodeDirect or CodeSearch (CODEGEN.md §5.2, DECISIONS 620).
type CodeIndexKind uint8

// CodeIndex is CodeIndexOf's choice: First is the first code for CodeOffset (0 with no code), the smallest for CodeDirect and CodeSearch; Span is CodeDirect's slot count, largest − smallest + 1, and 0 otherwise.
type CodeIndex struct {
	Kind  CodeIndexKind
	First int64
	Span  uint64
}

// CodeIndexOf is how a code finds its position (CODEGEN.md §5.2 "From a code to a position", DECISIONS 620), codes in the member tables' order: offset when each code is the first plus its position, else direct when the span is at most CodeDirectSlotsPerMember per member and CodeDirectMaxSlots, else search. The span less one is exact for the whole Int range and compared before one is added; the member count, never the span, is multiplied.
func CodeIndexOf(codes []int64) CodeIndex {
	if offsetCodes(codes) {
		first := int64(0)
		if len(codes) > 0 {
			first = codes[0]
		}
		return CodeIndex{Kind: CodeOffset, First: first}
	}
	lo, hi := slices.Min(codes), slices.Max(codes)
	gap := new(big.Int).Sub(big.NewInt(hi), big.NewInt(lo)) // the span less one, exact: below 2^64
	slots := big.NewInt(int64(len(codes)) * CodeDirectSlotsPerMember)
	if gap.Cmp(slots) < 0 && gap.Cmp(big.NewInt(CodeDirectMaxSlots)) < 0 {
		return CodeIndex{Kind: CodeDirect, First: lo, Span: gap.Uint64() + 1}
	}
	return CodeIndex{Kind: CodeSearch, First: lo}
}

// offsetCodes reports codes each the previous plus one, never wrapping past math.MaxInt64, vacuously with fewer than two.
func offsetCodes(codes []int64) bool {
	for i := 1; i < len(codes); i++ {
		if codes[i-1] == math.MaxInt64 || codes[i] != codes[i-1]+1 {
			return false
		}
	}
	return true
}

// buildIDSet is the IDSet of the evaluated coded table val, the let table, whose code field is field number at of its record, of integer type code.
func buildIDSet(val value.Value, table string, at int, code TypeRef) *IDSet {
	set := &IDSet{Table: table, Bits: code.Bits, Signed: code.Signed}
	if tbl, ok := val.(*value.Table); ok {
		for _, e := range tbl.Entries {
			n, _ := fieldAt(e, at).(*value.Int)
			if n == nil || e.Ident == nil {
				continue
			}
			set.Keys, set.Codes, set.Retired = append(set.Keys, e.Ident.Key.Text()), append(set.Codes, n.V), append(set.Retired, e.Ident.Retired)
		}
	}
	set.Index = CodeIndexOf(set.Codes)
	return set
}

// fieldAt is field i of record r, nil when it has none.
func fieldAt(r *value.Record, i int) value.Value {
	if i < 0 || i >= len(r.Fields) {
		return nil
	}
	return r.Fields[i]
}

// codeFieldAt is the code field of t, a coded stable table once aliases are expanded, and its index among its record's fields; nil when t is not coded (types.CodeField).
func codeFieldAt(t types.Type) (*types.Field, int) {
	if t == nil {
		return nil, 0
	}
	tbl, _ := t.Base().(*types.TableType)
	f := types.CodeField(tbl)
	if f == nil {
		return nil, 0
	}
	rec, _ := tbl.Elem.Base().(*types.RecordType)
	return f, slices.Index(rec.Fields, f)
}

// codedType reports t a coded stable table (types.CodeField).
func codedType(t types.Type) bool {
	f, _ := codeFieldAt(t)
	return f != nil
}

// codedSet is the one IDSet of let name of package pkg when it is a public coded table that is not broken and has a value, nil otherwise: built once, so every ref into it shares it (IMPLEMENTATION-PLAN §4.5, DECISIONS 619; adjudication A18: a local one has none).
func (s *stage) codedSet(pkg, name string) *IDSet {
	key := pkg + qnameSep + name
	if set, done := s.idSets[key]; done {
		return set
	}
	s.idSets[key] = nil
	obj := s.letObj(pkg, name)
	if obj == nil || s.info.Broken[obj] || isLocalDecl(obj.Decl()) {
		return nil
	}
	f, at := codeFieldAt(obj.Type())
	if f == nil {
		return nil
	}
	val, ok := s.in.Host.Value(s.ctx, pkg, name)
	if !ok {
		return nil
	}
	set := buildIDSet(val, key, at, s.ref(f.Type))
	set.defines.prefix, set.defines.present = definesOf(obj.Decl().(*syntax.LetDecl).Annotations)
	set.defines.order = slices.Index(s.units[pkg].cp.Decls, obj)
	s.idSets[key] = set
	return set
}
