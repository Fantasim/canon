package cgen

import (
	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
)

// foreignOrdinal is the code-to-position of another package's codes as this package holds them, in domain order: its
// own copy of the codes in one of CL-17's forms, arrays of this package's .gen.c stamped here, defined once per key,
// static inline in the header (inline) or in .gen.c (stable) (DECISIONS 759 (4); CL-14).
func (g *gen) foreignOrdinal(base, key string, codes []int64, codeType *ir.TypeRef) (string, error) {
	if name, ok := g.ordinals[key]; ok {
		return name, nil
	}
	en := clayout.CodeTable(key, codes, codeType.Signed)
	b := &block{owner: base, byName: map[string]*cArray{}, global: g.globalRef, value: &valueStamp{}}
	g.own(b, arraysOf([]*clayout.Column{en.Codes}, en.OfCode))
	t := &table{ordinal: g.stamped(b, base), n: len(codes), codes: codeType, codeCol: en.Codes, ofCode: en.OfCode}
	inline := g.e.CHeader == ir.CHeaderInline
	text, err := ordinalText(b, t, inline)
	if err != nil {
		return "", err
	}
	if inline {
		b.inl.write(text)
	} else {
		b.c.write(text)
	}
	g.close(b)
	if g.ordinals == nil {
		g.ordinals = map[string]string{}
	}
	g.ordinals[key] = g.real(t.ordinal)
	return g.ordinals[key], nil
}
