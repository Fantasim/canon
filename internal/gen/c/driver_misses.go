package cgen

import (
	_ "embed"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The checks of an enum's, a kind's and an id's helpers (CT-13).
var (
	//go:embed text/driver/helper_check.txt
	helperCheckFormat string
	//go:embed text/driver/helper_miss.txt
	helperMissFormat string
)

// codeSet is an enum's or a coded id's codes, their type's width and signedness (CS-08, CS-09).
type codeSet struct {
	codes  []int64
	bits   int
	signed bool
}

// helpers is a C enum's name, the helpers' names it has, and its members' enumerators in declaration order.
type helpers struct {
	typ, live             string
	members, alive, wires []string
	codes                 *codeSet
	member                bool
}

// misses are CT-13's checks of the package's enums, kinds and ids (Member, LiveMember, FromWire and FromCode misses with *out zero; CS-08, CS-09, §8a.9) and adds their CT-14 probes.
func (d *driver) misses() string {
	var b strings.Builder
	for _, h := range d.helperSets() {
		b.WriteString(d.helperMisses(h))
	}
	return b.String()
}

// helperSets are the package's enums, variant kinds and table ids, in that order, each with the helpers it has.
func (d *driver) helperSets() []helpers {
	pl := d.g.pl
	var out []helpers
	for _, e := range typesOf[*ir.Enum](d.g.p) {
		out = append(out, d.enumSet(e))
	}
	for _, v := range typesOf[*ir.Variant](d.g.p) {
		h := helpers{typ: pl.KindName(v)}
		for _, c := range v.Cases {
			h.members = append(h.members, pl.KindMember(v, c))
			h.wires = append(h.wires, c.Name, c.Wire)
		}
		out = append(out, h)
	}
	return append(out, d.idSets()...)
}

// enumSet is an enum's helpers: Member, LiveMember with retired members, FromCode under @codes (CS-08).
func (d *driver) enumSet(e *ir.Enum) helpers {
	pl := d.g.pl
	h := helpers{typ: pl.EnumName(e), member: true}
	for _, m := range e.Members {
		h.members = append(h.members, pl.Enumerator(e, m))
		h.wires = append(h.wires, m.Name, m.Wire)
		if !m.Retired {
			h.alive = append(h.alive, pl.Enumerator(e, m))
		}
	}
	if len(h.alive) < len(h.members) {
		h.live = pl.EnumLiveCount(e)
	}
	if e.Codes != nil {
		h.codes = enumCodes(e)
	}
	return h
}

// idSets are the ids of the package's tables: a coded table's codes, another's entry positions (CS-09).
func (d *driver) idSets() []helpers {
	var out []helpers
	for _, v := range d.g.p.Values {
		if v.Type.Kind != types.Table || v.Type.Elem == nil {
			continue
		}
		rec, ok := v.Type.Elem.Named.(*ir.Record)
		if !ok {
			continue
		}
		h := helpers{typ: d.g.pl.IDName(rec)}
		keys := v.IDs
		if set := v.Type.Coded; set != nil {
			keys = set.Keys
			h.codes = idCodes(set)
		}
		for _, key := range keys {
			h.members = append(h.members, d.g.pl.IDMember(rec, key))
		}
		h.wires = keys
		out = append(out, h)
	}
	return out
}

// helperMisses checks one enum's, kind's or id's helpers and adds the probes of their traps (CT-13, CT-14).
func (d *driver) helperMisses(h helpers) string {
	var b strings.Builder
	at := func(word string) string { return d.g.pl.Helper(h.typ, word) }
	if h.member {
		for i, m := range h.members {
			fmt.Fprintf(&b, helperCheckFormat, at(cruntime.CMember), i, m)
		}
		d.probe(probeMember, at(cruntime.CMember), fmt.Sprintf(voidCallFormat, at(cruntime.CMember), strconv.Itoa(len(h.members))+lowerUnsigned))
	}
	if h.live != "" {
		for i, m := range h.alive {
			fmt.Fprintf(&b, helperCheckFormat, at(cruntime.CLiveMember), i, m)
		}
		d.probe(probeLiveMember, at(cruntime.CLiveMember), fmt.Sprintf(voidCallFormat, at(cruntime.CLiveMember), strconv.Itoa(len(h.alive))+lowerUnsigned))
	}
	fmt.Fprintf(&b, helperMissFormat, h.typ, d.fresh(outVar), at(cruntime.CFromWire), absentWire(h.wires))
	if past, ok := h.codes.past(h.typ); ok {
		d.probe(probeToWirePast, at(cruntime.CToWire), fmt.Sprintf(voidCallFormat, at(cruntime.CToWire), past))
	}
	outside := fmt.Sprintf(castNumberFormat, h.typ, len(h.members))
	if h.codes != nil {
		codeType := intType(h.codes.bits, h.codes.signed)
		absent := absentCodes(h.codes)
		for _, c := range absent {
			literal := fmt.Sprintf(castFormat, codeType, intMacro(h.codes.bits, h.codes.signed, c))
			fmt.Fprintf(&b, helperMissFormat, h.typ, d.fresh(outVar), at(cruntime.CFromCode), literal)
		}
		if len(absent) == 0 {
			return b.String()
		}
		outside = fmt.Sprintf(castFormat, h.typ, intMacro(h.codes.bits, h.codes.signed, absent[0]))
	}
	d.probe(probeToWire, at(cruntime.CToWire), fmt.Sprintf(voidCallFormat, at(cruntime.CToWire), outside))
	return b.String()
}

// absentWire is a C string no wire, name or key of wires is: one byte longer than the longest (CT-13).
func absentWire(wires []string) string {
	longest := 0
	for _, w := range wires {
		longest = max(longest, len(w))
	}
	return fmt.Sprintf(strOfFormat, quote(strings.Repeat(absentByte, longest+1), true))
}

// absentCodes are codes of s's type no member holds: just below the least and just above the greatest when the type
// has them, and the first gap between (CT-13).
func absentCodes(s *codeSet) []int64 {
	lo, hi := codeRange(s.bits, s.signed)
	vals := make([]*big.Int, len(s.codes))
	for i, c := range s.codes {
		vals[i] = big.NewInt(c)
		if !s.signed {
			vals[i] = unsignedOf(c)
		}
	}
	slices.SortFunc(vals, func(a, b *big.Int) int { return a.Cmp(b) })
	var out []int64
	one := big.NewInt(1)
	if len(vals) == 0 {
		return []int64{0}
	}
	if below := new(big.Int).Sub(vals[0], one); below.Cmp(lo) >= 0 {
		out = append(out, toCode(below))
	}
	if above := new(big.Int).Add(vals[len(vals)-1], one); above.Cmp(hi) <= 0 {
		out = append(out, toCode(above))
	}
	for i := 1; i < len(vals); i++ {
		if gap := new(big.Int).Add(vals[i-1], one); gap.Cmp(vals[i]) < 0 {
			return append(out, toCode(gap))
		}
	}
	return out
}

// past is a value of C type typ past the codes' own type whose low bits are a member's code, which no member holds and every function judges as it was passed (CS-10; DECISIONS 781 (1)); false for codes as wide as the C int an enum is passed as, and for none.
func (s *codeSet) past(typ string) (string, bool) {
	if s == nil || len(s.codes) == 0 || s.bits >= bits32 {
		return "", false
	}
	return fmt.Sprintf(castNumberFormat, typ, s.codes[0]+1<<s.bits), true
}

// codeRange is the least and the greatest value of an integer type of bits, signed or not.
func codeRange(bits int, signed bool) (*big.Int, *big.Int) {
	span := new(big.Int).Lsh(big.NewInt(1), uint(bits))
	if !signed {
		return big.NewInt(0), span.Sub(span, big.NewInt(1))
	}
	half := new(big.Int).Rsh(span, 1)
	return new(big.Int).Neg(half), half.Sub(half, big.NewInt(1))
}

// toCode is the int64 whose 64 bits hold x, as the IR stores an unsigned code past INT64_MAX.
func toCode(x *big.Int) int64 {
	if x.IsInt64() {
		return x.Int64()
	}
	return new(big.Int).Sub(x, new(big.Int).Lsh(big.NewInt(1), bits64)).Int64()
}
