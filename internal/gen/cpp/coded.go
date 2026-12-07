package cppgen

import (
	_ "embed"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
)

var (
	//go:embed text/find_by_code.txt
	findByCodeText string
	//go:embed text/entry_read_coded.txt
	entryReadCodedText string
	//go:embed text/row_decode_coded.txt
	rowDecodeCodedText string
)

// codedSpec fills container spec s of coded table value v of rec: its code field, whose FindBy<F> goes through the id and holds no index, and, in a loaded container, its rows keyed by the coded id (CODEGEN.md §5.3, §5.9; DECISIONS 619).
func (g *gen) codedSpec(s *containerSpec, v *ir.Value, rec *ir.Record) {
	at, ok := ir.CodeField(v)
	if !ok || at >= len(rec.Fields) {
		return
	}
	s.code, s.id = rec.Fields[at], g.pl.IDName(rec)
	if !g.baked() {
		s.key = s.id
	}
}

// indexed are the @stable fields of s a FindBy<F> index serves: all but a coded table's code field (CODEGEN.md §5.9, DECISIONS 619).
func (s containerSpec) indexed() []*ir.Field {
	var out []*ir.Field
	for _, f := range s.stable {
		if f != s.code {
			out = append(out, f)
		}
	}
	return out
}

// idPosition is the position of id expression x of coded id s.id in its table: its ordinal, never a static_cast of the code (CODEGEN.md §5.3, DECISIONS 619).
func (g *gen) idPosition(s containerSpec, x string) string {
	return fmt.Sprintf(helperFormat, detailPrefix+g.pl.EnumHelpers(s.id).Ordinal, x)
}

// codedGet is a baked coded table's Get: the row at the id's ordinal, std::abort() when the ordinal is the member count (CODEGEN.md §5.3, §5.9; DECISIONS 296, 619).
func (g *gen) codedGet(s containerSpec) {
	g.h.linef(1, codedGetFormat, s.elem, s.id, detailPrefix+g.pl.EnumHelpers(s.id).Ordinal)
}

// codedFind is a loaded coded table's Find of a key or FindBy<F> of its code field fn: the id the key's or the code's helper gives, then its row; none for a key or a code no entry holds (CODEGEN.md §5.9, DECISIONS 619).
func (g *gen) codedFind(s containerSpec, fn, param, typ, helper string) {
	local := indexLocal
	for local == param {
		local += underscore
	}
	g.h.linef(1, codedFindFormat, s.elem, fn, typ, param, s.id, local, helper)
}

// codedFindByDef defines a baked coded table's FindBy<F> of its code field: Get of <Id>FromCode, with no index of its own (CODEGEN.md §5.9, DECISIONS 619).
func (g *gen) codedFindByDef(s containerSpec) {
	fn := g.pl.FindBy(s.code).Func
	sig := fmt.Sprintf(findDefFormat, s.elem, s.name, fn, g.storage(s.code.Type))
	g.c.printf(findByCodeText, sig, s.id, g.pl.EnumHelpers(s.id).FromCode)
}

// codedRowRead reads a loaded coded table's row: its $id and $retired, then the row, then its $id through <Id>FromWire, a key the id lacks refused with `unknown value <key>`, then its code field, which must be its id's code, in the order of Go's and TypeScript's loaders (CODEGEN.md §5.3; owed 69: until the binary reader replaces this loader).
func (g *gen) codedRowRead(s containerSpec, rec *ir.Record, decode string) {
	g.c.write(entryReadCodedText)
	code := g.entryField(rec, s.code)
	g.c.printf(rowDecodeCodedText, decode, idMember, code, g.storage(s.code.Type), quote(wireName(s.code)), g.pl.EnumHelpers(s.id).FromWire)
}

// codeRank is the place of key among C++'s values of coded id set: its code, the id's underlying value (CODEGEN.md §5.6, §5.9; DECISIONS 619). A key the id lacks is malformed IR, which valid IR never reaches.
func (g *gen) codeRank(set *ir.IDSet, key string) keyRank {
	i := slices.Index(set.Keys, key)
	if i < 0 || i >= len(set.Codes) {
		g.malformed(bakedEntryKey, g.at)
		return keyRank{}
	}
	return keyRank{n: set.Codes[i]}
}

// codedRef is the closed coded id a ref's chain ends in, qualified when imported (CODEGEN.md §5.3, §5.6; DECISIONS 619).
func (g *gen) codedRef(ref ir.TypeRef) (string, bool) {
	leaf := ir.RefLeaf(ref)
	if leaf.Coded == nil {
		return "", false
	}
	return g.idEnum(leaf)
}

// codedTable is the coded table value of the package whose rows are rec's, nil when none is: one at most, since a second table of its record is E8005 idType (CODEGEN.md §5.3; DECISIONS 348, 619).
func (g *gen) codedTable(rec *ir.Record) *ir.Value {
	for _, v := range g.p.Values {
		if v.Type.Coded != nil && v.Type.Elem != nil && v.Type.Elem.Named == rec {
			return v
		}
	}
	return nil
}

// openIDRef is the opened coded id class a ref is held as, qualified when imported: the ref's coded table is one its owner's types emit opens (CODEGEN.md §5.3, §5.8; DECISIONS 362, 619).
func (g *gen) openIDRef(t ir.TypeRef) (string, bool) {
	if !g.pl.CodedOpen(t) {
		return "", false
	}
	rec, ok := t.Ref.Elem.(*ir.Record)
	if !ok {
		return "", false
	}
	return g.qualifier(t.Ref.Pkg) + g.pl.IDName(rec), true
}

// codedOrdinal is detail::<Id>Ordinal of the closed coded id a ref is held as, qualified when imported; "" for any other ref (CODEGEN.md §5.3, DECISIONS 619).
func (g *gen) codedOrdinal(t ir.TypeRef) string {
	if _, ok := g.idEnum(t); !ok || t.Coded == nil {
		return ""
	}
	rec, _ := t.Ref.Elem.(*ir.Record)
	return g.qualifier(t.Ref.Pkg) + detailPrefix + g.pl.EnumHelpers(g.pl.IDName(rec)).Ordinal
}

// refText is the format turning the key of ref t into the text of a load error: a coded id's wire, through ToWire, else its key's text (CODEGEN.md §5.3, §5.8; DECISIONS 619).
func (g *gen) refText(t ir.TypeRef) string {
	if t.Coded != nil {
		return g.keyText(&t)
	}
	return g.keyText(t.Key)
}

// enumRow reports a row of rec holding an id enum: a coded table's in every mode, else a baked table's that is no nested row (CODEGEN.md §5.3, §5.9; DECISIONS 619).
func (g *gen) enumRow(rec *ir.Record) bool {
	return g.codedTable(rec) != nil || g.baked() && !g.pl.NestedRow(rec)
}
