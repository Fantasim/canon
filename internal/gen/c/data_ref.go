package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The checks of a ref, a literal union and a dependent value (CODEGEN.md §8a.12 CBR-02; BINARY.md §4.9-§4.11, §6.3).
var (
	//go:embed text/bin/held.txt
	binHeldText string
	//go:embed text/bin/base_open.txt
	binBaseOpenText string
	//go:embed text/bin/switch_open.txt
	binSwitchOpenText string
	//go:embed text/bin/switch_none.txt
	binSwitchNoneText string
	//go:embed text/bin/switch_arm.txt
	binSwitchArmText string
	//go:embed text/bin/switch_break.txt
	binSwitchBreakText string
	//go:embed text/bin/switch_all.txt
	binSwitchAllText string
	//go:embed text/bin/judge_call.txt
	binJudgeCallText string
)

// keyForm is a ref's, a key field's or a literal union's base's key at its chain's leaf: what a file writes of it, and the id holding it in memory when it is one (BINARY.md §4.9, §5.5; CODEGEN.md §8a.5 CS-15).
type keyForm struct {
	wire ir.TypeRef // a String, an integer or an enum; a coded key's code
	set  *ir.IDSet  // a coded table's ids, nil for any other
	pl   *ir.CNamePlan
	rec  *ir.Record // the table's record whose id holds the key, nil for a key held as the file writes it
}

// keyOf is the key of a value of type t (CBR-02): a coded table's code; the id of another package's table whose C emit is baked, found by its wire key; else the key itself, its refinement left to the list it is of.
func (g *gen) keyOf(t *ir.TypeRef) keyForm {
	leaf := ir.RefLeaf(*t)
	k := keyForm{wire: leaf}
	if leaf.Kind != types.Ref {
		return k
	}
	rec, _ := leaf.Ref.Elem.(*ir.Record)
	switch {
	case leaf.Coded != nil:
		k.set, k.rec, k.pl = leaf.Coded, rec, g.planOf(leaf.Ref.Pkg)
		k.wire = ir.TypeRef{Kind: types.Int, Bits: k.set.Bits, Signed: k.set.Signed}
	case g.heldTable(leaf.Ref):
		k.rec, k.pl = rec, g.planOf(leaf.Ref.Pkg)
		k.wire = ir.TypeRef{Kind: types.String}
	case leaf.Key != nil:
		k.wire = *leaf.Key
		k.wire.Range = nil
	default:
		g.fail(binStemHeld)
	}
	return k
}

// heldTable reports a ref into another package's table whose C emit is baked, held as that table's id (CS-15; DECISIONS 689).
func (g *gen) heldTable(t *ir.RefTarget) bool {
	return t.Pkg != g.p.Name && t.Coll == types.CollLet && !t.Keyed && !t.Local && len(t.Path) == 0 && g.foreignTable(t) != nil
}

// id is the id type of the table k names.
func (k keyForm) id() string { return k.pl.IDName(k.rec) }

// helper is the public helper word of k's id (DECISIONS 778).
func (k keyForm) helper(word string) string { return k.pl.Helper(k.id(), word) }

// codeType is the C type of a coded key's codes.
func (k keyForm) codeType() string { return intType(width(ir.TypeRef{Bits: k.set.Bits}), k.set.Signed) }

// judgeRef checks a ref's key as its chain's leaf is written, then what holds it: a member's code, another package's id, a define where §5.8 gives its value (`unknownValue`), and only then a key of the file's own column, or of another file's of its snapshot (`noEntry`; BINARY.md §6.3, CODEGEN.md §5.11, DECISIONS 689).
func judgeRef(j *judging, depth int, t *ir.TypeRef) string {
	k := j.r.g.keyOf(t)
	column := j.r.columnOf(j.of.refs, t)
	defines := ir.DefinesOf(j.r.g.p, ir.DefineTarget(*t))
	if !j.define {
		defines = nil
	}
	at := ""
	if k.rec != nil || column != "" || defines != nil {
		at = j.at(depth, j.n+1, true)
	}
	var x string
	if k.set != nil {
		x = j.codedKey(depth, k, at)
	} else {
		x = j.value(depth, &k.wire)
	}
	if k.set == nil && k.rec != nil {
		s := search{k.id(), idVar, k.helper(cruntime.CFromWire), x}
		j.search(depth, s, at, cruntime.BinVariantUnknownValue, localText(x))
	}
	if defines != nil {
		s := search{intType(bits64, true), valueVar, j.r.use(binStemDefine), x + argSep + j.r.definedIn(defines)}
		j.search(depth, s, at, cruntime.BinVariantUnknownValue, localText(x))
	}
	if column != "" {
		s := search{countType, rowVar, finder(k.wire), column + argSep + columnKey(k.wire, x)}
		j.search(depth, s, at, cruntime.BinVariantNoEntry, j.r.wireText(k, x))
	}
	return x
}

// search is a search of a key: the type and the letter of the local it finds into, its function and its arguments.
type search struct{ typ, letter, find, args string }

// search refuses key k at offset at as variant when s finds nothing.
func (j *judging) search(depth int, s search, at, variant string, k keyText) {
	found := fmt.Sprintf(freshFormat, s.letter, j.n)
	j.w.line(depth, declFormat, s.typ, found)
	d := j.r.refusal(variant, j.site, "")
	j.w.textf(depth, k.format, fmt.Sprintf(binMissFormat, s.find, s.args, found), j.r.refuser(k.refuser), at, d, k.expr)
}

// codedKey reads a coded table's code within its code type (`intRange`), then held by a member (`unknownValue`).
func (j *judging) codedKey(depth int, k keyForm, at string) string {
	n, x := j.local()
	b := types.Basic{K: types.Int, Bits: k.set.Bits, Signed: k.set.Signed}
	j.item(depth, n, b, b.Signed)
	code := columnKey(k.wire, x)
	j.w.textf(depth, binRefuseWithText, fmt.Sprintf(binNotHeldFormat, j.r.held(k), code), j.r.refuser(binStemRefuseNumber), at, j.r.refusal(cruntime.BinVariantUnknownValue, j.site, ""), code)
	return x
}

// held is the function reporting a code a member of k's table has, retired ones included.
func (r *reader) held(k keyForm) string {
	key := fnKey{word: binStemHeld, of: k.rec}
	if name, ok := r.made[key]; ok {
		return name
	}
	name := r.name(binStemHeld + underscore + k.rec.QName())
	r.made[key] = name
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binHeldText, name, k.id(), k.helper(cruntime.CFromCode), k.codeType()))
	return name
}

// keyText is a key's text in a refusal: the refusing function that takes it, the statement calling it, and the text's expression. A text goes by address: a compiler that passes a canon_str by value through memory keeps a copy of it for every call (CBR-07).
type keyText struct{ refuser, format, expr string }

// localText is the text held by local x.
func localText(x string) keyText {
	return keyText{binStemRefuseText, binRefuseWithText, fmt.Sprintf(addressFormat, x)}
}

// wireText is the wire text of a key read into x (BINARY.md §6.5, WIRE.md §5.9): a coded ref's entry key, a String, an enum member's wire or, under @json(codes), its code, an integer's decimal.
func (r *reader) wireText(k keyForm, x string) keyText {
	switch {
	case k.set != nil:
		return keyText{binStemRefuseText, binRefuseNamedText, fmt.Sprintf(callFormat, k.helper(cruntime.CToWire), k.idOf(x))}
	case k.wire.Kind == types.Int:
		return keyText{binStemRefuseNumber, binRefuseWithText, columnKey(k.wire, x)}
	case k.wire.Kind != types.Enum:
		return localText(x)
	}
	en, _ := k.wire.Named.(*ir.Enum)
	member := r.member(en, x)
	if en != nil && en.JSONCodes {
		return keyText{binStemRefuseNumber, binRefuseWithText, fmt.Sprintf(castFormat, intType(bits64, true), member)}
	}
	return keyText{binStemRefuseText, binRefuseNamedText, r.enumWire(en, member)}
}

// member is the enum value of ordinal x: the ordinal itself, or its member's code under @codes, through Member.
func (r *reader) member(en *ir.Enum, x string) string {
	if en == nil {
		r.fail(x)
		return x
	}
	pl := r.g.plan(en)
	if en.Codes == nil {
		return fmt.Sprintf(castFormat, pl.EnumName(en), x)
	}
	return fmt.Sprintf(callFormat, pl.Helper(pl.EnumName(en), cruntime.CMember), fmt.Sprintf(castFormat, sizeType, x))
}

// enumWire is an enum value's wire string.
func (r *reader) enumWire(en *ir.Enum, v string) string {
	pl := r.g.plan(en)
	return fmt.Sprintf(callFormat, pl.Helper(pl.EnumName(en), cruntime.CToWire), v)
}

// idOf is the id of a coded key whose code is x.
func (k keyForm) idOf(x string) string { return fmt.Sprintf(doubleCastFormat, k.id(), k.codeType(), x) }

// finder is the search of a key column holding keys of type t (BINARY.md §5.5).
func finder(t ir.TypeRef) string {
	if t.Kind == types.String {
		return cruntime.BinFindStr
	}
	return cruntime.BinFindInt
}

// columnKey is a key read into x as its column holds it: a String, or a number as an int64_t.
func columnKey(t ir.TypeRef, x string) string {
	if t.Kind == types.String || t.Kind == types.Int && (t.Signed || t.Bits == 0) {
		return x
	}
	return fmt.Sprintf(castFormat, intType(bits64, true), x)
}

// judgeUnion is a literal union: its selector, at most its literal count (`selector`), then for 0 its base, which adds no level, refused `literal` at the selector when its wire is a string equal to a literal (BINARY.md §4.10).
func judgeUnion(j *judging, depth int, t *ir.TypeRef) string {
	n, x, cond := j.n+1, "", ""
	body := j.take(func() {
		x = j.ordinal(depth, len(t.Literals)+1, cruntime.BinVariantSelector, t)
		j.w.textf(depth, binBaseOpenText, x)
		if cond = j.spelled(t, j.value(depth+1, t.Elem)); cond != "" {
			j.refuse(depth+1, cond, atOf(n), j.r.refusal(cruntime.BinVariantLiteral, binwire.TypeName(t), ""))
		}
		j.w.text(depth, blockClose)
	})
	j.at(depth, n, cond != "")
	j.w.write(body)
	return x
}

// spelled is the test that the base read into y is written as one of t's literals: a string compared with each, a member or a code whose wire is one named; "" when none can be.
func (j *judging) spelled(t *ir.TypeRef, y string) string {
	k := j.r.g.keyOf(t.Elem)
	var same []string
	switch en, _ := k.wire.Named.(*ir.Enum); {
	case k.set != nil:
		for i, key := range k.set.Keys {
			if slices.Contains(t.Literals, key) {
				same = append(same, fmt.Sprintf(binSameFormat, columnKey(k.wire, y), intMacro(bits64, true, k.set.Codes[i])))
			}
		}
	case k.wire.Kind == types.String:
		return fmt.Sprintf(binIsLiteralFormat, j.r.literalTest(), y, j.r.literalsAt(t.Literals), len(t.Literals))
	case en != nil && !en.JSONCodes:
		for i, m := range en.Members {
			if slices.Contains(t.Literals, m.Wire) {
				same = append(same, fmt.Sprintf(binSameFormat, y, countText(i)))
			}
		}
	default:
		j.r.fail(j.site)
	}
	return strings.Join(same, orText)
}

// literalTest is the function reporting a string equal to one of a run of the file's literals.
func (r *reader) literalTest() string {
	r.use(binStemLiteral)
	return r.use(binStemIsLiteral)
}

// judgeDependent is the uvarint of its discriminant's member, naming an arm that holds a value (`arm`), noted with its record's judgements, then the value as that arm's type, one level below (BINARY.md §4.11, §6.3).
func judgeDependent(j *judging, depth int, t *ir.TypeRef) string {
	dep, ok := t.Named.(*ir.Dependent)
	if !ok {
		j.r.fail(j.site)
		return ""
	}
	n, nt, none := j.n+1, j.noteOf(t, dep), slices.ContainsFunc(dep.ByMember, func(b int) bool { return b < 0 })
	at := j.at(depth, n, none || nt.judges())
	x := j.ordinal(depth, len(dep.ByMember), cruntime.BinVariantArm, t)
	j.noteDependent(depth, nt, at, x)
	j.w.textf(depth, binSwitchOpenText, x)
	outer := j.define
	for b, br := range dep.Branches {
		j.define = ir.DefineTarget(br.Type) != nil
		arm := j.take(func() { j.child(depth+1, &br.Type) })
		j.w.textf(depth, binSwitchArmText, caseLabels(dep, b))
		j.w.write(arm)
		j.w.lines(depth, binSwitchBreakText)
	}
	j.define = outer
	if none {
		j.w.textf(depth, binSwitchNoneText, j.r.refuserOfArm(), at, j.r.textExpr(binwire.TypeName(t)), x)
	} else {
		j.w.lines(depth, binSwitchAllText)
	}
	return x
}

// caseLabels are the case labels of the members that branch b of dep holds.
func caseLabels(dep *ir.Dependent, b int) string {
	var w strings.Builder
	for m, arm := range dep.ByMember {
		if arm == b {
			fmt.Fprintf(&w, binCaseLabelFormat, m)
		}
	}
	return w.String()
}

// refuserOfArm is the function refusing a tag whose member holds no value.
func (r *reader) refuserOfArm() string { return r.use(binStemRefuseArm) }
