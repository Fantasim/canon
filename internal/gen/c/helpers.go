package cgen

import (
	_ "embed"
	"fmt"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

var (
	//go:embed text/member.txt
	memberText string
	//go:embed text/ordinal_none.txt
	ordinalNoneText string
	//go:embed text/ordinal_offset.txt
	ordinalOffsetText string
	//go:embed text/ordinal_direct.txt
	ordinalDirectText string
	//go:embed text/ordinal_search.txt
	ordinalSearchText string
	//go:embed text/ordinal_search_from.txt
	ordinalSearchFromText string
	//go:embed text/to_string.txt
	toStringText string
	//go:embed text/from_wire.txt
	fromWireText string
	//go:embed text/from_wire_none.txt
	fromWireNoneText string
	//go:embed text/is_retired.txt
	isRetiredText string
	//go:embed text/from_code.txt
	fromCodeText string
	//go:embed text/live_member.txt
	liveMemberText string
)

// table is what a type's helpers read (CS-08, CS-09, CL-18): its C type and name, its member count, its code type and
// code column when its values are codes (nil for positions), its string columns, retired bits and lookups, and the
// plan's code-to-position.
type table struct {
	typ, ordinal string
	n            int
	codes        *ir.TypeRef
	codeCol      *clayout.Column
	names, wires *clayout.Column
	retired      *clayout.Column
	find, ofCode *clayout.Lookup
}

// codeType is the C type of the table's codes.
func (t *table) codeType() string { return intType(width(*t.codes), t.codes.Signed) }

// passedType is the C type a code-to-position takes a value of codes in: for codes of up to 32 bits uint32_t, to which C converts every value and which keeps a C int whole, so that one no member holds is not narrowed to one a member holds; that of wider codes (CS-10; DECISIONS 781 (1)).
func passedType(codes *ir.TypeRef) string {
	if width(*codes) <= bits32 {
		return intType(bits32, false)
	}
	return intType(width(*codes), codes.Signed)
}

// passed is v, of the C type of codes, as a code-to-position takes it.
func passed(codes *ir.TypeRef, v string) string {
	if typ := passedType(codes); typ != intType(width(*codes), codes.Signed) {
		return fmt.Sprintf(castFormat, typ, v)
	}
	return v
}

// codeWord is the unsigned type a code-to-position counts codes in, the passed code less the code base in it, wrapping, and a count n of codes in it.
func (t *table) codeWord(base uint64, n int) (typ, from, count string) {
	bits, code := bits32, cruntime.CParamCode
	if width(*t.codes) > bits32 {
		bits, code = bits64, fmt.Sprintf(castFormat, uint64Type, code)
	}
	return intType(bits, false), fmt.Sprintf(fromBaseFormat, code, wordMacro(bits, base)), intMacro(bits, false, int64(n))
}

// check is the trap of a position past the count, or the trap alone when there is no member (§8a.9).
func check(at string, n int) string {
	if n == 0 {
		return fmt.Sprintf(trapAlwaysFormat, at)
	}
	return fmt.Sprintf(trapPastFormat, at, n)
}

// position is the declaration position of value v of the table: the value, or its code's (CL-17).
func (t *table) position(v string) string {
	if t.codes == nil {
		return fmt.Sprintf(castFormat, sizeType, v)
	}
	return fmt.Sprintf(callCastFormat, t.ordinal, passedType(t.codes), v)
}

// member is the table's value at position at: the position, or the code its code table holds (CL-18).
func (t *table) member(b *block, at string, inline bool) (string, error) {
	if t.codes == nil {
		return fmt.Sprintf(castFormat, t.typ, at), nil
	}
	code, err := read(b, t.codeCol, at, inline)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(doubleCastFormat, t.typ, t.codeType(), code[0]), nil
}

// helper declares a helper in the header under its stamped name, behind a static inline wrapper of its public name (CS-04 rule 3), and returns the stamped name its .gen.c definition takes.
func (g *gen) helper(b *block, word, result, params, args string) string {
	stamped := g.stamped(b, g.pl.Helper(b.owner, word))
	b.inl.line(0, prototypeFormat, result, stamped, params)
	b.inl.line(0, wrapperFormat, result, g.pl.Helper(b.owner, word), params, stamped, args)
	b.c.blank()
	return stamped
}

// stringHelpers writes ToName (when the table has names) and ToWire: a member's string, trapping past the count (CS-08, CS-09).
func (g *gen) stringHelpers(b *block, t *table) error {
	for _, w := range []struct {
		word string
		col  *clayout.Column
	}{{cruntime.CToName, t.names}, {cruntime.CToWire, t.wires}} {
		if w.col == nil {
			continue
		}
		s, err := read(b, w.col, cruntime.CParamPos, false)
		if err != nil {
			return err
		}
		name := g.helper(b, w.word, strType, fmt.Sprintf(valueParamFormat, t.typ, cruntime.CParamView), cruntime.CParamView)
		b.c.write(fmt.Sprintf(toStringText, name, t.typ, t.position(cruntime.CParamView), check(cruntime.CParamPos, t.n), g.pl.Pool(), s[0], s[1], cruntime.CParamView))
	}
	return nil
}

// fromWire is FromWire: a binary search of the wires by bytes through the sorted index (CL-17); false and *out zero for a miss.
func (g *gen) fromWire(b *block, t *table) error {
	if t.n == 0 {
		name := g.helper(b, cruntime.CFromWire, boolType, fmt.Sprintf(fromWireParams, t.typ), fromWireArgs)
		b.c.write(fmt.Sprintf(fromWireNoneText, name, t.typ))
		return nil
	}
	at, err := lookupAt(b, t.find, cruntime.CLocalProbe, false)
	if err != nil {
		return err
	}
	s, err := read(b, t.wires, cruntime.CLocalAt, false)
	if err != nil {
		return err
	}
	m, err := t.member(b, cruntime.CLocalAt, false)
	if err != nil {
		return err
	}
	name := g.helper(b, cruntime.CFromWire, boolType, fmt.Sprintf(fromWireParams, t.typ), fromWireArgs)
	b.c.write(fmt.Sprintf(fromWireText, name, t.typ, t.n, at, g.pl.Pool(), s[0], s[1], m))
	return nil
}

// isRetired is IsRetired: the retired bit of a member, trapping past the count (CS-08, CS-09).
func (g *gen) isRetired(b *block, t *table) error {
	r, err := read(b, t.retired, cruntime.CParamPos, false)
	if err != nil {
		return err
	}
	name := g.helper(b, cruntime.CIsRetired, boolType, fmt.Sprintf(valueParamFormat, t.typ, cruntime.CParamView), cruntime.CParamView)
	b.c.write(fmt.Sprintf(isRetiredText, name, t.typ, t.position(cruntime.CParamView), check(cruntime.CParamPos, t.n), r[0], cruntime.CParamView))
	return nil
}

// fromCode is FromCode: the member of a code, false and *out zero for a code no member holds (CS-08, CS-09).
func (g *gen) fromCode(b *block, t *table) {
	code := passed(t.codes, cruntime.CParamCode)
	miss := fmt.Sprintf(missFormat, t.ordinal, code, t.n)
	if t.n == 0 {
		miss = fmt.Sprintf(noMemberFormat, t.ordinal, code)
	}
	name := g.helper(b, cruntime.CFromCode, boolType, fmt.Sprintf(fromCodeParams, t.codeType(), t.typ), fromCodeArgs)
	b.c.write(fmt.Sprintf(fromCodeText, name, t.codeType(), t.typ, miss))
}

// liveMember is LiveMember: the i-th member not retired, in declaration order, trapping past the live count (CS-08).
func (g *gen) liveMember(b *block, t *table, live int) error {
	r, err := read(b, t.retired, cruntime.CParamPos, false)
	if err != nil {
		return err
	}
	m, err := t.member(b, cruntime.CParamPos, false)
	if err != nil {
		return err
	}
	name := g.helper(b, cruntime.CLiveMember, t.typ, sizeParamIndex, cruntime.CParamIndex)
	b.c.write(fmt.Sprintf(liveMemberText, name, t.typ, check(cruntime.CParamIndex, live), t.n, r[0], m))
	return nil
}

// memberFn is the inline Member: the member at a declaration position, trapping past the count (CS-08).
func (g *gen) memberFn(b *block, t *table) error {
	m, err := t.member(b, cruntime.CParamPos, true)
	if err == nil {
		b.inl.write(fmt.Sprintf(memberText, t.typ, g.pl.Helper(b.owner, cruntime.CMember), check(cruntime.CParamPos, t.n), m))
	}
	return err
}

// ordinalFn is the inline code-to-position and ToPosition (CL-17).
func (g *gen) ordinalFn(b *block, t *table) error {
	text, err := ordinalText(b, t, true)
	if err != nil {
		return err
	}
	b.inl.write(text)
	b.inl.line(0, toPositionFormat, g.pl.Helper(b.owner, cruntime.CToPosition), t.typ, cruntime.CParamView, t.ordinal, passedType(t.codes))
	return nil
}

// ordinalText is a code-to-position (CL-17) of a value as it was passed (passedType): offset, a direct array, or a search of the code table in ascending order (searchText); the count for a code no member holds; its arrays read from the header when inline.
func ordinalText(b *block, t *table, inline bool) (string, error) {
	typ, l := passedType(t.codes), t.ofCode
	switch {
	case t.n == 0:
		return fmt.Sprintf(ordinalNoneText, t.ordinal, typ), nil
	case l.Form == clayout.FormOffset:
		word, from, count := t.codeWord(l.Base, t.n)
		return fmt.Sprintf(ordinalOffsetText, t.ordinal, typ, word, from, count, t.n), nil
	case l.Form == clayout.FormDirect:
		word, from, count := t.codeWord(l.Base, l.Index.Count)
		at, err := lookupAt(b, l, cruntime.CParamIndex, inline)
		return fmt.Sprintf(ordinalDirectText, t.ordinal, typ, word, from, count, t.n, at), err
	}
	return t.searchText(b, inline)
}

// searchText is the code-to-position that searches the code table, in the codes' order: codes of up to 32 bits less the smallest, which keeps the order of signed ones.
func (t *table) searchText(b *block, inline bool) (string, error) {
	typ, l := passedType(t.codes), t.ofCode
	at, err := lookupAt(b, l, cruntime.CLocalProbe, inline)
	if err != nil {
		return "", err
	}
	code, err := read(b, t.codeCol, cruntime.CLocalAt, inline)
	if err != nil {
		return "", err
	}
	if width(*t.codes) > bits32 {
		return fmt.Sprintf(ordinalSearchText, t.ordinal, typ, t.n, at, typ, code[0]), nil
	}
	_, from, _ := t.codeWord(l.Base, t.n)
	held := fmt.Sprintf(fromBaseFormat, fmt.Sprintf(castFormat, typ, code[0]), wordMacro(bits32, l.Base))
	return fmt.Sprintf(ordinalSearchFromText, t.ordinal, from, t.n, at, held), nil
}

// lookupAt is a lookup's position at index i: i itself when the rows are in key order, else its index array's entry (CL-17).
func lookupAt(b *block, l *clayout.Lookup, i string, inline bool) (string, error) {
	if l == nil || l.Index == nil {
		return i, nil
	}
	r := &reading{b: b, inline: inline, col: &clayout.Column{Path: l.Name}}
	text, err := r.window(l.Index, i)
	return fmt.Sprintf(castFormat, sizeType, addBase(text, l.Index.Base)), err
}
