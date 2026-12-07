package cppgen

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

var (
	//go:embed text/code_offset.txt
	codeOffsetText string
	//go:embed text/code_direct.txt
	codeDirectText string
)

// ordinal writes, in detail, how a closed @codes enum or a closed coded id finds a member's position from a code: its strategy's tables and detail::<E>OrdinalOfCode, then detail::<E>Ordinal of a value, then ToPosition; each returns the member count for a code no member holds (CODEGEN.md §5.2 "From a code to a position", §5.3; DECISIONS 383, 620).
func (g *gen) ordinal(s enumSpec) {
	h, code := g.pl.EnumHelpers(s.name), intType(*s.codes)
	sig := fmt.Sprintf(ordinalOfCodeSigFormat, h.OrdinalOfCode, code)
	n := len(s.members)
	g.h.line(detailOpen)
	switch {
	case n == 0: // no member: an offset with first 0 that finds nothing (CODEGEN.md §5.3)
		g.h.printf(emptyOrdinalFormat, h.OrdinalOfCode, code)
	case s.index.Kind == ir.CodeOffset:
		g.h.printf(codeOffsetText, sig, intLit(s.index.First), n)
	case s.index.Kind == ir.CodeDirect:
		g.h.printf(codeDirectText, underlying(nil, n+1), s.index.Span, h.CodeSlots, braced(intTexts(codeSlots(s))), sig, intLit(s.index.First), n)
	default:
		g.searchOrdinal(s, h, code, sig)
	}
	g.h.printf(ordinalOfValueFormat, fmt.Sprintf(ordinalSigFormat, h.Ordinal, s.name), h.OrdinalOfCode, code)
	g.h.line(detailClose)
	g.h.blank()
	g.h.printf(toPositionFormat, ir.CppToPosition, s.name, detailPrefix+h.Ordinal)
}

// codeSlots are a direct strategy's slots: the position of the member holding each code from the smallest, the member count where none does (CODEGEN.md §5.2).
func codeSlots(s enumSpec) []int {
	out := make([]int, s.index.Span)
	for i := range out {
		out[i] = len(s.members)
	}
	for i, m := range s.members {
		out[m.code-s.index.First] = i // within the span, at most CodeDirectMaxSlots: no overflow
	}
	return out
}

// searchOrdinal writes the codes ascending, the positions of their members in the smallest unsigned type, and the search of them (CODEGEN.md §5.2; DECISIONS 383, 430).
func (g *gen) searchOrdinal(s enumSpec, h ir.CppEnumHelpers, code, sig string) {
	order := byCode(s.members)
	g.h.printf(cellsFormat, code, len(order), h.Codes, braced(column(s.members, order, codeText)))
	g.h.printf(cellsFormat, underlying(nil, len(order)), len(order), h.CodeOrdinals, braced(intTexts(order)))
	g.h.write(strings.TrimSuffix(search{
		sig: sig, keys: h.Codes, key: codeField, hit: fmt.Sprintf(indexFormat, h.CodeOrdinals, loVar), miss: fmt.Sprintf(sizeCallFormat, h.Codes),
	}.text(), newline))
}
