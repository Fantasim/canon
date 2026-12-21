package clayout_test

import (
	"math"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// drawer draws the synthetic package's cells from bytes, 0 past their end.
type drawer struct {
	data []byte
	at   int
}

func (s *drawer) byte() byte {
	if s.at >= len(s.data) {
		return 0
	}
	s.at++
	return s.data[s.at-1]
}

func (s *drawer) u64() uint64 {
	var x uint64
	for range 8 {
		x = x<<8 | uint64(s.byte())
	}
	return x
}

// pattern is how a column draws its cells: how often a cell is absent, and the range of its values.
type pattern struct {
	absent, spread byte
}

func (s *drawer) pattern() pattern { return pattern{s.byte() % 5, s.byte() % 6} }

// none reports an absent cell: never, always, or one row in two, three or five.
func (s *drawer) none(p pattern) bool {
	switch p.absent {
	case 1:
		return true
	case 2:
		return s.byte()%2 == 0
	case 3:
		return s.byte()%3 == 0
	case 4:
		return s.byte()%5 != 0
	}
	return false
}

// code is a value in the pattern's range: one value, small, medium, signed small, full width, or a few
// widely spread values.
func (s *drawer) code(p pattern) uint64 {
	switch p.spread {
	case 0:
		return 42
	case 1:
		return uint64(s.byte() % 8)
	case 2:
		return uint64(s.byte())<<2 | uint64(s.byte()%4)
	case 3:
		return uint64(int64(s.byte()%16) - 8)
	case 4:
		return s.u64()
	}
	return uint64(s.byte()%4) << 40
}

var (
	intType   = ir.TypeRef{Kind: types.Int, Bits: 64, Signed: true}
	uintType  = ir.TypeRef{Kind: types.Int, Bits: 64}
	synthEnum = &ir.Enum{Pkg: "demo", Name: "Color", Members: []*ir.EnumMember{
		{Name: "red", Wire: "red"}, {Name: "green", Wire: "g", Index: 1}, {Name: "blue", Wire: "blue", Index: 2},
		{Name: "gray", Wire: "gray", Index: 3, Retired: true},
	}}
	words = []string{"", "a", "ab", "b", "cab", "zz", "ab\x00c"}
	// synthCoded is a coded table the synthetic refs name by entry position.
	synthCoded = &ir.IDSet{Table: "demo.coded", Bits: 64, Signed: true, Keys: []string{"k0", "k1", "k2", "k3", "k4"}, Codes: []int64{9, -4, 30, 7, 1000}}
)

// synthField is one field of the synthetic record and how a cell of it is drawn.
type synthField struct {
	name string
	t    ir.TypeRef
	opt  bool
	draw func(s *drawer, p pattern) value.Value
}

var synthFields = []synthField{
	{"i", intType, true, func(s *drawer, p pattern) value.Value { return &value.Int{V: int64(s.code(p))} }},
	{"u", uintType, true, func(s *drawer, p pattern) value.Value { return &value.Int{V: int64(s.code(p))} }},
	{"f", ir.TypeRef{Kind: types.Float, Bits: 64}, true, func(s *drawer, p pattern) value.Value { return &value.Float{V: finite(s.code(p), p)} }},
	{"g", ir.TypeRef{Kind: types.Float, Bits: 32}, true, func(s *drawer, p pattern) value.Value {
		return &value.Float{V: float64(float32(finite(s.code(p), p)))}
	}},
	{"s", ir.TypeRef{Kind: types.String}, true, func(s *drawer, p pattern) value.Value { return &value.Str{V: words[s.code(p)%uint64(len(words))]} }},
	{"b", ir.TypeRef{Kind: types.Bool}, true, func(s *drawer, p pattern) value.Value { return &value.Bool{V: s.code(p)%2 == 1} }},
	{"d", ir.TypeRef{Kind: types.Duration}, true, func(s *drawer, p pattern) value.Value { return &value.Dur{Ms: int64(s.code(p))} }},
	{"e", ir.TypeRef{Kind: types.Enum, Named: synthEnum}, true, func(s *drawer, p pattern) value.Value {
		return &value.Member{Index: int(s.code(p) % 4)}
	}},
	{"t", ir.TypeRef{Kind: types.List, Elem: &intType}, false, func(s *drawer, p pattern) value.Value {
		l := &value.List{}
		for range s.code(p) % 4 {
			l.Elems = append(l.Elems, &value.Int{V: int64(s.code(p))})
		}
		return l
	}},
	{"q", ir.TypeRef{Kind: types.Bool}, false, func(s *drawer, p pattern) value.Value { return &value.Bool{V: s.code(p)%3 == 0} }},
	{"r", ir.TypeRef{Kind: types.Ref, Coded: synthCoded}, true, func(s *drawer, p pattern) value.Value {
		return &value.Ref{Key: value.Key{S: synthCoded.Keys[s.code(p)%5]}}
	}},
}

// finite is a float drawn from a code: 0.1 (no binary32) for one value, exactly a binary32 for small spreads,
// else the code's bits, a NaN replaced.
func finite(c uint64, p pattern) float64 {
	if p.spread == 0 {
		return 0.1
	}
	if p.spread != 4 {
		return float64(int64(c)) / 4
	}
	if f := math.Float64frombits(c); !math.IsNaN(f) {
		return f
	}
	return 0.1
}

// synthPackage is a package of two values drawn from data: a list of records with an optional field of
// every scalar kind, a list and a required Bool; and a list of nodes, a recursive class through an
// optional field.
func synthPackage(data []byte) *ir.Package {
	s := &drawer{data: data}
	rec := &ir.Record{Pkg: "demo", Name: "Row"}
	for _, f := range synthFields {
		rec.Fields = append(rec.Fields, &ir.Field{Name: f.name, Type: f.t, Optional: f.opt})
	}
	n := int(s.byte())%150 + 1
	pats := make([]pattern, len(synthFields))
	for i := range pats {
		pats[i] = s.pattern()
	}
	rows := &value.List{}
	for range n {
		r := &value.Record{}
		for i, f := range synthFields {
			if f.opt && s.none(pats[i]) {
				r.Fields = append(r.Fields, &value.None{})
				continue
			}
			r.Fields = append(r.Fields, f.draw(s, pats[i]))
		}
		rows.Elems = append(rows.Elems, r)
	}
	node := synthNode()
	return &ir.Package{Name: "demo", Types: []ir.Type{synthEnum, rec, node}, Values: []*ir.Value{
		{Name: "rows", Type: ir.TypeRef{Kind: types.List, Elem: &ir.TypeRef{Kind: types.Record, Named: rec}}, V: rows},
		{Name: "nodes", Type: ir.TypeRef{Kind: types.List, Elem: &ir.TypeRef{Kind: types.Record, Named: node}}, V: nodes(s, int(s.byte())%80+1)},
	}}
}

func synthNode() *ir.Record {
	node := &ir.Record{Pkg: "demo", Name: "Node"}
	node.Fields = []*ir.Field{{Name: "v", Type: intType}, {Name: "next", Type: ir.TypeRef{Kind: types.Record, Named: node}, Optional: true}}
	return node
}

// nodes are n nodes, each with a chain of 0 to 2 nodes after it.
func nodes(s *drawer, n int) *value.List {
	out := &value.List{}
	for i := range n {
		var next value.Value = &value.None{}
		for j := range int(s.byte() % 3) {
			next = &value.Record{Fields: []value.Value{&value.Int{V: int64(i*10 + j)}, next}}
		}
		out.Elems = append(out.Elems, &value.Record{Fields: []value.Value{&value.Int{V: int64(i)}, next}})
	}
	return out
}
