package gogen

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// placed is a struct member with the alignment of its Go type (CODEGEN.md §6.1).
type placed struct {
	member
	align int
}

// storageOrder is members in four groups, by alignment 8, 4, 2, then 1 byte, declaration order inside a group (CODEGEN.md §6.1, DECISIONS 628).
func storageOrder(members []placed) []member {
	sorted := slices.Clone(members)
	slices.SortStableFunc(sorted, func(a, b placed) int { return cmp.Compare(b.align, a.align) })
	out := make([]member, len(sorted))
	for i, p := range sorted {
		out[i] = p.member
	}
	return out
}

// recordMembers are the members of a record's or case's struct in storage order: a row's id and retired flag, each slot's storage but its presence flag, each lookup's cells, then present_bits.
func (g *gen) recordMembers(b *body) []member {
	var ms []placed
	if b.idType != "" {
		ms = append(ms, placed{member{ir.GoIDStore, b.idType}, g.ownIDAlign(b)}, placed{member{ir.GoRetiredStore, goBool}, alignByte})
	}
	for _, s := range b.slots {
		for _, m := range g.members(s) {
			ms = append(ms, placed{m, g.memberAlign(s, m)})
		}
	}
	for _, f := range b.finite {
		ms = append(ms, placed{member{f.store, g.storageType(f)}, g.cellAlign(f.res)})
		if g.isData() && f.res.Resolved {
			ms = append(ms, placed{member{f.res.KeyStore, g.keyStorageType(f)}, g.keyAlign(f.res)})
		}
	}
	if b.bits > 0 {
		ms = append(ms, placed{member{ir.GoPresentBits, fmt.Sprintf(presentBitsType, presentBytes(b.bits))}, alignByte})
	}
	return storageOrder(ms)
}

// numberBits gives each slot of b read as (T, bool) its presence bit: fields, then precomputed results, each in declaration order, as b holds them (DECISIONS 628).
func numberBits(b *body) {
	for _, s := range b.slots {
		if s.needsOK() && !s.isInput() {
			s.bit = b.bits
			b.bits++
		}
	}
}

// presenceBit is the slot's bit in its record's present_bits, -1 when nothing or a presence flag marks it.
func presenceBit(s *slot) int { return s.bit }

// presentBytes is the size of present_bits holding n bits.
func presentBytes(n int) int { return (n + bitsPerByte - 1) / bitsPerByte }

// presentRead is the expression reporting the slot present on recv: its bit, else its presence flag.
func presentRead(s *slot, recv string) string {
	if k := presenceBit(s); k >= 0 {
		return fmt.Sprintf(presentReadFormat, recv, ir.GoPresentBits, k/bitsPerByte, k%bitsPerByte)
	}
	return recv + dot + s.OKStore
}

// presentSet is the statement marking the slot present on recv: setting its bit, else its presence flag.
func presentSet(s *slot, recv string) string {
	if k := presenceBit(s); k >= 0 {
		return fmt.Sprintf(presentSetFormat, recv, ir.GoPresentBits, k/bitsPerByte, k%bitsPerByte)
	}
	return fmt.Sprintf(markFormat, recv+dot+s.OKStore)
}

// presentLit is present_bits of a literal with the bits set, "" when none is.
func presentLit(n int, set []int) string {
	if len(set) == 0 {
		return ""
	}
	terms := make([][]string, presentBytes(n))
	for _, k := range set {
		terms[k/bitsPerByte] = append(terms[k/bitsPerByte], fmt.Sprintf(presentTermFormat, k%bitsPerByte))
	}
	items := make([]string, len(terms))
	for i, t := range terms {
		items[i] = zeroLit
		if len(t) > 0 {
			items[i] = strings.Join(t, presentTermSep)
		}
	}
	return fmt.Sprintf(presentBitsType, len(items)) + lbrace + strings.Join(items, listSep) + rbrace
}

// slotBit is the presence bit of the slot of b holding field f or precomputed fn, -1 when it has none (reads of self, §5.10).
func slotBit(b *body, f *ir.Field, fn *ir.ExportFn) int {
	if b == nil {
		return noBit
	}
	for _, s := range b.slots {
		if f != nil && s.src == f || fn != nil && s.fn == fn {
			return presenceBit(s)
		}
	}
	return noBit
}

// alignOf is the alignment of goType(t): a table entry per kind, a ref's its key's, a pointer's for every other kind (string, Duration, a pointer, a collection, an optional).
func (g *gen) alignOf(t ir.TypeRef) int {
	if t.Kind == types.Ref {
		return g.refAlign(t)
	}
	if f, ok := alignKinds[t.Kind]; ok {
		return f(g, t)
	}
	return alignWord
}

// widthAlign is a number's: its width in bytes.
func widthAlign(_ *gen, t ir.TypeRef) int { return t.Bits / bitsPerByte }

// boolAlign is a Bool's.
func boolAlign(*gen, ir.TypeRef) int { return alignByte }

// positionAlign is the alignment of the position type of n members (smallestUint).
func positionAlign(n int) int { return uintAligns[smallestUint(n)] }

// enumAlign is an enum's: an opened enum's string, a @codes enum's code type, else its position type (CODEGEN.md §5.2).
func (g *gen) enumAlign(t ir.TypeRef) int {
	e, ok := t.Named.(*ir.Enum)
	switch {
	case !ok || ir.OpenEnum(g.p, g.e, e):
		return alignWord
	case e.Codes != nil:
		return e.Codes.Bits / bitsPerByte
	}
	return positionAlign(len(e.Members))
}

// kindAlign is a variant kind enum's: its position type (CODEGEN.md §5.5).
func (g *gen) kindAlign(t ir.TypeRef) int {
	v, ok := t.Named.(*ir.Variant)
	if !ok {
		return alignWord
	}
	return positionAlign(len(v.Cases))
}

// refAlign is a ref's key's (keyType): an id struct's position type, a string id's, else its key type's. Another package's baked table's entry count is not known here: its id is taken as uint32's.
func (g *gen) refAlign(t ir.TypeRef) int {
	switch {
	case g.idRef(t) && t.Coded != nil:
		return positionAlign(len(t.Coded.Codes))
	case g.idRef(t) && t.Ref.Pkg == g.p.Name:
		return positionAlign(len(g.tableIDs(t.Ref.Value)))
	case g.idRef(t):
		return alignHalf
	case ir.IsTableRef(t.Ref), isFieldRef(t.Ref), t.Key == nil:
		return alignWord
	}
	return g.alignOf(*t.Key)
}

// tableIDs are the entry keys of this package's table value name.
func (g *gen) tableIDs(name string) []string {
	for _, v := range g.p.Values {
		if v.Name == name {
			return v.IDs
		}
	}
	return nil
}

// ownIDAlign is the alignment of b's row id: the position type of a closed id, enumerating its table's entries (a coded table in every mode, any table in a baked emit), else a string's (CODEGEN.md §5.3).
func (g *gen) ownIDAlign(b *body) int {
	rec, _ := b.key.(*ir.Record)
	v := g.tableOf[rec]
	switch {
	case v == nil, v.Type.Coded != nil && ir.OpenID(g.e, v), v.Type.Coded == nil && g.isData():
		return alignWord
	}
	return positionAlign(len(v.IDs))
}

// memberAlign is the alignment of member m of slot s: its main value, its key, its define's value or its presence flag.
func (g *gen) memberAlign(s *slot, m member) int {
	switch m.name {
	case s.Store:
		return g.mainAlign(s)
	case s.KeyStore:
		return g.keyAlign(s)
	case s.OKStore:
		return alignByte
	}
	return alignWord // a define's value: int64 or rt.List
}

// mainAlign is the alignment of mainType(s): a resolved ref's entry pointer or list, else the value's.
func (g *gen) mainAlign(s *slot) int {
	if s.Ref != nil {
		return alignWord
	}
	return g.alignOf(s.T)
}

// keyAlign is the alignment of slotKeyType(s).
func (g *gen) keyAlign(s *slot) int {
	if s.List {
		return alignWord
	}
	return g.alignOf(s.refType())
}

// cellAlign is the alignment of a lookup's cell (cellType), a pair's its value's.
func (g *gen) cellAlign(res *slot) int {
	if res.hasMain() {
		return g.mainAlign(res)
	}
	return g.keyAlign(res)
}
