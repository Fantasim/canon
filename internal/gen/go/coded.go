package gogen

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// codedView is the data of the codedID template: a closed coded id's count, Code, FromCode through its strategy, and members (CODEGEN.md §5.3, DECISIONS 619, 620).
type codedView struct {
	Name, Value, Count, Code, Type, CodeOf, FromCode, Arg, Slot string
	Under, Slots, Codes, ByCode, Slices, Members, Live, Iter    string
	Retired                                                     string
	N                                                           int
	Direct, Search                                              bool
}

// writeCodedID writes a coded table's closed id, in every mode: the baked id's struct holding the entry position, its vars and methods, then the codes in entry order that Code reads, the tables of its CodeIndexOf strategy, <Id>Count, <Id>FromCode, <Id>Members and <Id>LiveMembers (CODEGEN.md §5.2, §5.3; DECISIONS 619, 620).
func (g *gen) writeCodedID(s *enumSpec, set *ir.IDSet) {
	if len(set.Codes) != len(s.consts) {
		g.failf(ErrMalformed, codedCountFormat, s.value, len(set.Codes), len(s.consts))
		return
	}
	g.writeID(s)
	table := func(role string) string { return g.names.TableName(role, s.name) }
	v := codedView{
		Name: s.name, Value: s.value, Count: g.names.CountName(s.name), Code: ir.GoCode, Type: codeType(set), CodeOf: table(ir.GoTableCodeOf),
		FromCode: g.names.FromCodeName(s.name), Arg: codeParam, Slot: slotOf(codeParam, set.Index.First), Under: s.under,
		Members: g.names.MembersName(s.name), Live: g.names.LiveMembersName(s.name), Iter: g.use(iterPkg, iterPkg), Retired: ir.GoRetired, N: len(set.Codes),
	}
	g.writeTable(v.CodeOf, v.Type, codeLiterals(set.Codes))
	switch set.Index.Kind {
	case ir.CodeDirect:
		v.Direct, v.Slots = true, table(ir.GoTableCodeSlots)
		g.writeTable(v.Slots, smallestUint(len(set.Codes)+1), codeSlots(set.Codes, set.Index))
	case ir.CodeSearch:
		v.Search, v.Codes, v.ByCode, v.Slices = true, table(ir.GoTableCodes), table(ir.GoTableByCode), g.use(slicesPkg, slicesPkg)
		at := order(len(set.Codes), func(a, b int) int { return cmp.Compare(set.Codes[a], set.Codes[b]) })
		g.writeTable(v.Codes, v.Type, codeLiterals(pick(set.Codes, at)))
		g.writeTable(v.ByCode, s.under, indexLiterals(at))
	case ir.CodeOffset: // code − first: no table
	}
	g.exec(tmplCodedID, v)
}

// openIDSpec is a coded table's id that its types emit opens: an opened @codes enum named as the id, holding the key (CODEGEN.md §5.2, §5.3; DECISIONS 339, 619).
func (g *gen) openIDSpec(v *ir.Value, rec *ir.Record) *enumSpec {
	set := v.Type.Coded
	s := &enumSpec{name: g.names.IDTypeName(rec), under: goString, parseArg: keyArg, members: true, open: true, wiresAreNames: true, codes: codeType(set)}
	if len(set.Codes) != len(v.IDs) {
		g.failf(ErrMalformed, codedCountFormat, v.Name, len(set.Codes), len(v.IDs))
		return s
	}
	if len(set.Codes) > 0 && set.Index.Kind == ir.CodeOffset {
		s.first = firstLiteral(set.Index.First)
	}
	numbers := codeLiterals(set.Codes)
	for i, key := range v.IDs {
		s.consts = append(s.consts, enumConst{g.names.IDMemberName(rec, key), strconv.Quote(key), withRetired("", set.Retired[i]), set.Codes[i], set.Retired[i]})
		s.names, s.wires, s.numbers = append(s.names, key), append(s.wires, key), append(s.numbers, numbers[i])
	}
	return s
}

// codeType is the Go type of a coded id's code: its @stable field's integer type (CODEGEN.md §4.1, §5.3).
func codeType(set *ir.IDSet) string {
	if set.Signed {
		return signedTypes[set.Bits]
	}
	return unsignedTypes[set.Bits]
}

// codeLiterals are codes as Go integer literals: a Canon Int, unsigned ones included, lies in int64 (TYPES.md §7.2).
func codeLiterals(codes []int64) []string {
	out := make([]string, len(codes))
	for i, c := range codes {
		out[i] = strconv.FormatInt(c, decimal)
	}
	return out
}

// codeFinder is FindBy of a coded table's code field: Get, or a data container's Find, of <Id>FromCode, with no index of its own (CODEGEN.md §5.9, DECISIONS 619).
type codeFinder struct {
	Method, Type, FromCode, Store, Key string
	At                                 int
}

// codeFinder is coded table value v's code finder, nil when v is not coded; Store reads the code field of an entry of rec, Key is its JSON key.
func (g *gen) codeFinder(v *ir.Value, rec *ir.Record) *codeFinder {
	at, ok := ir.CodeField(v)
	if !ok || at >= len(rec.Fields) {
		return nil
	}
	f := rec.Fields[at]
	return &codeFinder{g.names.FindByName(f), g.goType(f.Type), g.names.FromCodeName(g.idType(rec)), g.fieldRead(rec, f), strings.Join(f.WirePath, dot), at}
}
