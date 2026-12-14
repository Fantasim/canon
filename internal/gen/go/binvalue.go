package gogen

import (
	"cmp"
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// Templates embedded from text/ (ADR-0028 §15.1 rule 1a).
var (
	//go:embed text/bin_unless_format.txt
	binUnlessFormat string
	//go:embed text/bin_later_format.txt
	binLaterFormat string
	//go:embed text/bin_bool_ordinal_format.txt
	binBoolOrdinalFormat string
	//go:embed text/bin_define_find_format.txt
	binDefineFindFormat string
	//go:embed text/bin_define_value_format.txt
	binDefineValueFormat string
	//go:embed text/bin_resolve_format.txt
	binResolveFormat string
	//go:embed text/bin_bool_elems_format.txt
	binBoolElemsFormat string
	//go:embed text/bin_present_count_format.txt
	binPresentCountFormat string
	//go:embed text/bin_break_failed_format.txt
	binBreakFailedFormat string
	//go:embed text/bin_keep_key_format.txt
	binKeepKeyFormat string
	//go:embed text/bin_keep_map_key_format.txt
	binKeepMapKeyFormat string
	//go:embed text/bin_mask_members_format.txt
	binMaskMembersFormat string
	//go:embed text/bin_later_call_format.txt
	binLaterCallFormat string
	//go:embed text/bin_keep_later_format.txt
	binKeepLaterFormat string
	//go:embed text/bin_rows_open_format.txt
	binRowsOpenFormat string
	//go:embed text/bin_rows_close_format.txt
	binRowsCloseFormat string
	//go:embed text/bin_index_format.txt
	binIndexFormat string
	//go:embed text/bin_row_of_format.txt
	binRowOfFormat string
	//go:embed text/bin_alloc_doc_format.txt
	binAllocDocFormat string
	//go:embed text/bin_rank_format.txt
	binRankFormat string
	//go:embed text/bin.txt
	binText string
	//go:embed text/bin_domain_open_format.txt
	binDomainOpenFormat string
	//go:embed text/bin_domain_close_format.txt
	binDomainCloseFormat string
)

// binAt is where a value is read (BINARY.md §6.3, §6.5): its static site, the arguments of the dependent values enclosing it in its record, innermost last, which its own arguments may be bound to, and the record being read.
type binAt struct {
	site   binSite
	binds  [][]*ir.Source
	rec    *binRec
	class  any    // the class whose reader is written: its holders say which refs resolve and which file a ref is checked in
	define bool   // a value a define value getter reads: its refs into a load.defines table are looked up (CODEGEN.md §5.8)
	wires  string // the wire texts a keyed list's element reader fills (binWireFields), "" for none
}

// in is the position at site, inside the same record.
func (a binAt) in(site binSite) binAt {
	a.site = site
	return a
}

// below is the position one site level further, at l.
func (a binAt) below(l binwire.Level) binAt { return a.in(a.site.below(l)) }

// binReaders reads a value written as its own bytes, by its kind (DECISIONS 26): each writes its statements to sb and returns a local, or an expression of locals, of the value's Go type (a ref's key for a ref).
var binReaders [types.Error + 1]func(*gen, *strings.Builder, ir.TypeRef, binAt) string

func init() {
	binReaders = [types.Error + 1]func(*gen, *strings.Builder, ir.TypeRef, binAt) string{
		types.Bool: (*gen).binBoolByte, types.Int: (*gen).binInt, types.Float: (*gen).binFloat, types.String: (*gen).binString,
		types.Duration: (*gen).binDuration, types.Enum: (*gen).binEnum, types.Record: (*gen).binRecordValue,
		types.Variant: (*gen).binVariantValue, types.Case: (*gen).binCaseValue, types.Optional: (*gen).binOptional,
		types.List: (*gen).binList, types.Map: (*gen).binMap, types.Table: (*gen).binNested,
		types.Ref: (*gen).binRef, types.LitUnion: (*gen).binUnion, types.TypeApp: (*gen).binDependent,
	}
}

// binValue reads a value of t outside a bit area (BINARY.md §4, §6.3): first noting, for its record's end, an argument of its type that reads none (TYPES.md §11.6).
func (g *gen) binValue(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	if int(t.Kind) >= len(binReaders) || binReaders[t.Kind] == nil {
		g.failKind(t.Kind)
		return zeroLit
	}
	g.binNoneArgs(sb, t.NoneArgs, at, "")
	return binReaders[t.Kind](g, sb, t, at)
}

// binChild reads a value of t one level below the current one (BINARY.md §7): Push judges the depth at its first byte, unless its type is zero-size, whose values have no byte of their own.
func (g *gen) binChild(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	if ir.ZeroSize(&t) {
		return g.binValue(sb, t, at)
	}
	fmt.Fprintf(sb, binPushFormat, g.lc.R)
	x := g.binValue(sb, t, at)
	fmt.Fprintf(sb, binPopFormat, g.lc.R)
	return x
}

// binOffset binds the offset of the next item to a new local: the byte a refusal of it names.
func (g *gen) binOffset(sb *strings.Builder) string {
	at := g.temp(localAt)
	fmt.Fprintf(sb, binOffsetFormat, at, g.lc.R)
	return at
}

// binCall binds a reader call returning one item to a new local.
func (g *gen) binCall(sb *strings.Builder, call string) string {
	v := g.temp(tempValue)
	fmt.Fprintf(sb, defineFormat, v, g.lc.R+dot+call)
	return v
}

// binRefinements is the E8154 variant refusing a value outside its refinement, by its kind (CODEGEN.md §5.15).
var binRefinements = map[types.Kind]string{
	types.Int: binValueRefusal, types.Float: binValueRefusal, types.Duration: binValueRefusal, types.String: binByteLengthVariant,
	types.List: binElementCountVariant, types.Map: binElementCountVariant, types.DepMap: binElementCountVariant,
}

// binRefines reports a value of t whose read checks a refinement, which names its first byte.
func binRefines(t ir.TypeRef) bool {
	_, ok := binRefinements[t.Kind]
	return ok && ir.RangeFailure(&t) != "" && (!ir.Implied(&t, false) || !ir.Implied(&t, true))
}

// binOffsetIf binds the next item's offset when a check of it may name it, "" otherwise.
func (g *gen) binOffsetIf(sb *strings.Builder, needed bool) string {
	if !needed {
		return ""
	}
	return g.binOffset(sb)
}

// binBoolByte is a Bool written as its own byte, 00 or 01 (BINARY.md §4.1).
func (g *gen) binBoolByte(sb *strings.Builder, _ ir.TypeRef, _ binAt) string {
	return g.binCall(sb, binByteCall)
}

// binInt is a svarint or uvarint within its type (`intRange`), then within its refinement (`value`).
func (g *gen) binInt(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	off := g.binOffsetIf(sb, binRefines(t))
	lo, hi := intBounds(t)
	var n string
	if t.Signed {
		n = g.binCall(sb, fmt.Sprintf(binIntCall, intLit(lo), intLit(hi), strconv.Quote(binIntType(t))))
	} else {
		n = g.binCall(sb, fmt.Sprintf(binUintCall, hi, strconv.Quote(binIntType(t))))
	}
	x := n
	if typ := g.goType(t); typ != goInt64 && typ != goUint64 {
		x = typ + lparen + n + rparen
	}
	g.binRefine(sb, t, x, off, at)
	return x
}

// binFloat is a Float's 8 bytes or a Float32's 4, finite and not negative zero (`float`), then its refinement.
func (g *gen) binFloat(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	off := g.binOffsetIf(sb, binRefines(t))
	call := binFloat64Call
	if t.Bits == float32Bits {
		call = binFloat32Call
	}
	x := g.binCall(sb, call)
	g.binRefine(sb, t, x, off, at)
	return x
}

// binString is a String's length and UTF-8 bytes, a copy (D7), then its byte length's refinement (`byteLength`).
func (g *gen) binString(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	off := g.binOffsetIf(sb, binRefines(t))
	x := g.binCall(sb, binStringCall)
	g.binRefine(sb, t, x, off, at)
	return x
}

// binDuration is the svarint of its milliseconds within ±9,223,372,036,854 (`intRange`), then its refinement.
func (g *gen) binDuration(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	off := g.binOffsetIf(sb, binRefines(t))
	n := g.binCall(sb, fmt.Sprintf(binIntCall, intLit(-durationMaxMs), intLit(durationMaxMs), strconv.Quote(types.DurationType.String())))
	x := g.temp(tempValue)
	fmt.Fprintf(sb, defineFormat, x, g.ownRT()+durationFromMs+n+rparen)
	g.binRefine(sb, t, x, off, at)
	return x
}

// binRefine refuses x, read at off as t, outside t's range or length refinement (CODEGEN.md §5.15): `value`, `byteLength` or `elementCount` at its first byte, a collection's count.
func (g *gen) binRefine(sb *strings.Builder, t ir.TypeRef, x, off string, at binAt) {
	variant := binRefinements[t.Kind]
	if !binRefines(t) {
		return
	}
	measured := g.measure(t, x)
	if t.Kind == types.List || t.Kind == types.Map || t.Kind == types.DepMap {
		measured = goInt64 + lparen + lenCall + x + rparen + rparen
	}
	cond := g.rangeCond(t, measured)
	if cond == "" {
		return
	}
	fmt.Fprintf(sb, binUnlessFormat, cond, g.binRefuse(off, variant, at.site, strconv.Quote(ir.RangeText(&t))))
}

// binOrdinal reads an ordinal below n of what (BinMember, BinCase, BinSelector or BinArm) of the type t, never the arms listed, into a new int local.
func (g *gen) binOrdinal(sb *strings.Builder, n int, what string, t ir.TypeRef, never []int) string {
	var tail strings.Builder
	for _, m := range never {
		tail.WriteString(listSep + strconv.Itoa(m))
	}
	return g.binCall(sb, fmt.Sprintf(binOrdinalCall, n, g.ownRT(), what, strconv.Quote(binTypeText(t)), tail.String()))
}

// binEnum is a member's ordinal (`member`): this package's member built directly, another package's through its Members table (ADR-0028 D11).
func (g *gen) binEnum(sb *strings.Builder, t ir.TypeRef, _ binAt) string {
	e, ok := t.Named.(*ir.Enum)
	if !ok {
		g.failf(ErrMalformed, noEnumFormat, g.at)
		return zeroLit
	}
	m := g.binOrdinal(sb, len(e.Members), binMemberKind, t, nil)
	return g.binMember(e, m)
}

// binMember is the member of e at ordinal m: E{uintN(m)} for this package's opaque enum, its members table in declaration order for a @codes one, members<Pkg><E>() for another package's.
func (g *gen) binMember(e *ir.Enum, m string) string {
	name := g.goName(e)
	switch {
	case e.Pkg != g.p.Name:
		return g.names.MembersVar(e) + callSuffix + lbracket + m + rbracket
	case g.opaqueEnum(e):
		return name + lbrace + smallestUint(len(e.Members)) + lparen + m + rparen + rbrace
	}
	return g.names.TableName(ir.GoTableMembers, name) + lbracket + m + rbracket
}

// binOptional is `T?` written anywhere else than in a bit area or a presence bit set: a byte, 00 for none, or 01 then the value; it adds no level (BINARY.md §4.3).
func (g *gen) binOptional(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	elem := g.sub(t.Elem)
	v := g.temp(tempValue)
	fmt.Fprintf(sb, varFormat, v, g.optionalType(t))
	fmt.Fprintf(sb, ifOpenFormat, g.lc.R+dot+binByteCall)
	fmt.Fprintf(sb, assignLineFormat, v, g.binPointer(sb, elem, g.binValue(sb, elem, at)))
	sb.WriteString(closeBrace)
	return v
}

// binPointer is x, a value of t, as an optional holds it: itself for a kind held by pointer, else the address of a local copy.
func (g *gen) binPointer(sb *strings.Builder, t ir.TypeRef, x string) string {
	if ir.GoPointerKind(t.Kind) {
		return x
	}
	p := g.temp(tempElem)
	fmt.Fprintf(sb, defineFormat, p, x)
	return ampersand + p
}

// binUnion is a literal union: its selector below the literal count plus one (`selector`), then for 0 its base, which adds no level; a base whose wire is a literal is `literal` at the selector (BINARY.md §4.10, §6.3), the wire of a key its reader may leave holding no member being the text read (binwires.go). The Go value is the union's wire string.
func (g *gen) binUnion(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	g.stringWire(t) // Go holds a union as its wire string: stage E refuses any other (E8019)
	off := g.binOffsetIf(sb, len(t.Literals) > 0)
	sel := g.binOrdinal(sb, len(t.Literals)+1, binSelectorKind, t, nil)
	v := g.temp(tempValue)
	fmt.Fprintf(sb, varFormat, v, goString)
	fmt.Fprintf(sb, ifOpenFormat, sel+binIsZero)
	base := g.sub(t.Elem)
	x, text := g.binKeyValue(sb, base, at)
	if text != "" {
		fmt.Fprintf(sb, discardFormat, x) // a union holds its wire string, never the id
	}
	fmt.Fprintf(sb, assignLineFormat, v, cmp.Or(text, g.binWire(base, x)))
	if len(t.Literals) > 0 {
		fmt.Fprintf(sb, ifOpenFormat, strings.Join(literalTests(v, t.Literals), orSep))
		fmt.Fprintf(sb, binLiteralFormat, g.lc.R, off, strconv.Quote(binTypeText(t)))
		sb.WriteString(closeBrace)
	}
	sb.WriteString(elseLine)
	quoted := make([]string, len(t.Literals))
	for i, l := range t.Literals {
		quoted[i] = strconv.Quote(l)
	}
	fmt.Fprintf(sb, binLiteralPickFormat, v, strings.Join(quoted, listSep), sel)
	sb.WriteString(closeBrace)
	return v
}

// binWire is a union base's JSON wire string (WIRE.md §5.9, TYPES.md §13.2): a String itself, an enum member's wire, a ref's key at its chain's leaf.
func (g *gen) binWire(t ir.TypeRef, x string) string {
	switch t.Kind {
	case types.Enum:
		return x + dot + ir.GoWire + callSuffix
	case types.Ref:
		if kt := g.binKeyType(t); kt.Kind != types.String {
			return g.binWire(kt, x)
		}
		return g.binKeyText(t, x)
	default:
		return goString + lparen + x + rparen
	}
}

// binKeyText is a ref's key x as its String: a closed id's key, else the key itself (CODEGEN.md §5.3, §5.8).
func (g *gen) binKeyText(t ir.TypeRef, x string) string {
	if g.idRef(ir.RefLeaf(t)) {
		return x + dot + ir.GoString + callSuffix
	}
	return goString + lparen + x + rparen
}
