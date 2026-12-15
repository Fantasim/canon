package cppgen

import (
	"cmp"
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// The text of a ref's, a literal union's, a dependent value's and a bits mask's read (BINARY.md §4.2, §4.9-§4.11, §6.3).
var (
	//go:embed text/bin/coded_ref.txt
	binCodedRefText string
	//go:embed text/bin/no_entry.txt
	binNoEntryText string
	//go:embed text/bin/kept_entry.txt
	binKeptEntryText string
	//go:embed text/bin/owner_entry.txt
	binOwnerEntryText string
	//go:embed text/bin/union_open.txt
	binUnionOpenText string
	//go:embed text/bin/union_close.txt
	binUnionCloseText string
	//go:embed text/bin/dep_open.txt
	binDepOpenText string
	//go:embed text/bin/dep_close.txt
	binDepCloseText string
	//go:embed text/bin/bits_mask.txt
	binBitsMaskText string
	//go:embed text/bin/define_at.txt
	binDefineAtText string
	//go:embed text/bin/coded_signed.txt
	binCodedSignedText string
	//go:embed text/bin/coded_unsigned.txt
	binCodedUnsignedText string
	//go:embed text/bin/break.txt
	binBreakText string
	//go:embed text/bin/case.txt
	binCaseText string
	//go:embed text/bin/emplace.txt
	binEmplaceText string
	//go:embed text/bin/switch.txt
	binSwitchText string
)

// binRef is a ref's key at its chain's leaf (BINARY.md §4.9, §6.3), read as binKeyOf says it is written and held: a coded table's code, within its code type (`intRange`), then held by a member (`unknownValue`); a key held as another package's closed id, its wire text, then held by a member (`unknownValue`); else the key. Then a ref into a value whose head the reader holds names a key of its key column (`noEntry`), and a ref into another package's keyed list its owner's hook resolves names an element of it (`noEntry`), at the moment it is read.
func (g *gen) binRef(a binAt) {
	k, ok := g.binKeyOf(a.t)
	if !ok {
		g.malformed(kindText(a.t.Kind), g.at)
		return
	}
	defines := ir.DefinesOf(g.p, ir.DefineTarget(a.t))
	find := g.binOwnerFind(a.t)
	at := ""
	if k.id != "" || g.binHeadSlot(a.t) >= 0 || defines != nil && a.define != "" || find != "" {
		at = g.binAtLocal(a)
	}
	switch {
	case k.set != nil:
		g.binCodedRef(a, k, at)
		g.binLookup(a, k, at)
	case k.closed():
		g.binHeldKey(a, k, at)
	default:
		g.binValue(binAt{depth: a.depth, t: k.wire, dst: a.dst, site: a.site, n: a.n})
		g.binLookup(a, k, at)
	}
	if find != "" {
		_, wire := g.binKeyRead(k, a.n, a.dst)
		g.c.textf(a.depth, binOwnerEntryText, find, a.dst, at, g.siteTemplate(binVariantNoEntry), quote(a.site.text()), wire)
	}
	if defines != nil && a.define != "" {
		g.binUsesDefine()
		g.c.textf(a.depth, binDefineAtText, g.pl.DefinesName(defines), a.dst, a.define, at, g.siteTemplate(binVariantUnknownValue), quote(a.site.text()))
	}
}

// binCodedRef is a coded ref: a svarint for a signed code type, else a uvarint, within the code type, then a member's code, its position through detail::<Rec>IdOrdinalOfCode (BINARY.md §6.3, ADR-0028 §6.7).
func (g *gen) binCodedRef(a binAt, k binKey, at string) {
	h, q := g.binKeyHelpers(k)
	b := codeBasic(k.set)
	lo, hi, _ := b.Limits()
	read := binCodedSignedText
	if !k.set.Signed {
		read = binCodedUnsignedText
	}
	g.c.textf(a.depth, read, a.n, intLit(lo), intLit(hi), quote(b.String()))
	g.c.textf(a.depth, binCodedRefText, a.n, q+detailPrefix+h.OrdinalOfCode, intType(k.wire), len(k.set.Codes), at, g.siteTemplate(binVariantUnknownValue), quote(a.site.text()), a.dst, q+h.Members)
}

// binLookup refuses `noEntry` for a ref into a value of this emit whose head the reader holds while it reads (the value it opens, or every value of a snapshot, ADR-0028 §6.14) when the key names no row of its key column.
func (g *gen) binLookup(a binAt, k binKey, at string) {
	slot := g.binHeadSlot(a.t)
	if slot < 0 {
		return
	}
	key, wire := g.binKeyRead(k, a.n, a.dst)
	g.binUsesHas()
	if a.kept > 0 && k.set == nil { // a coded ref's resolver reads its row by its code, no search to spare
		g.c.textf(a.depth, binKeptEntryText, slot, key, at, g.siteTemplate(binVariantNoEntry), quote(a.site.text()), wire, a.kept-1)
		return
	}
	g.c.textf(a.depth, binNoEntryText, slot, key, at, g.siteTemplate(binVariantNoEntry), quote(a.site.text()), wire)
}

// binOwnerFind is the owner's Find a ref of type t goes through in this package's reader of another package's class, when that package's hook resolves t into its keyed list: a key naming no element is refused as it is read, so no resolved getter meets a missing row (CODEGEN.md §2.8 Refs, §5.9); "" for any other ref.
func (g *gen) binOwnerFind(t ir.TypeRef) string {
	if g.view == "" || g.view == g.p.Name || t.Ref == nil || !t.Ref.Keyed || !g.pl.OwnerChecks(t, g.view) {
		return ""
	}
	return g.qualifier(t.Ref.Pkg) + g.ownerAccessor(t) + findCallPrefix
}

// binHeadSlot is the place among the emit's values of the table or keyed list a ref of type t names in this package, whose key column a reader looks its keys up in; -1 for any other ref (BINARY.md §6.3).
func (g *gen) binHeadSlot(t ir.TypeRef) int {
	r := t.Ref
	if r == nil || r.Pkg != g.p.Name || r.Value == "" {
		return -1
	}
	return slices.IndexFunc(g.values, func(v *ir.Value) bool { return v.Name == r.Value && ir.IsContainer(v) })
}

// binUnion is a literal union: its selector, at most its literal count (`selector`), then for 0 its base, which adds no level, refused `literal` when its wire is a string equal to a literal; it stores its wire text (BINARY.md §4.10, CODEGEN.md §4.1).
func (g *gen) binUnion(a binAt) {
	if a.t.Elem == nil || !g.stringWire(a.t) {
		g.refuseUnion(a.t)
		return
	}
	lits := make([]string, len(a.t.Literals))
	for i, l := range a.t.Literals {
		lits[i] = viewLit(l)
	}
	base := *a.t.Elem
	key, ok := g.binKeyOf(base)
	if !ok {
		g.malformed(kindText(base.Kind), g.at)
		return
	}
	y := fmt.Sprintf(binBaseFormat, a.n)
	typ := quote(canonType(a.t))
	g.c.textf(a.depth, binUnionOpenText, a.n, len(lits)+1, typ, strings.Join(lits, listSep), a.dst, g.storage(base), g.blankInit(g.storage(base), base.Named, initBraces))
	g.binValue(binAt{depth: a.depth + 1, t: base, dst: y, site: a.site, n: a.n + 1})
	if key.closed() { // its wire is the text just read, its member only checked
		g.c.linef(a.depth+1, unusedFormat, y)
	}
	_, wire := g.binKeyRead(key, a.n+1, y)
	g.c.textf(a.depth, binUnionCloseText, a.n, wire, typ, a.dst)
}

// binDependent is the uvarint of its discriminant's member, naming an arm that holds a value (`arm`), noted with its record's judgements, then the value as that arm's type, one level below; the arm is the tag's, never a key-to-branch table's (BINARY.md §4.11, §6.3; DECISIONS 636).
func (g *gen) binDependent(a binAt) {
	dep, ok := a.t.Named.(*ir.Dependent)
	if !ok {
		g.malformed(dependentElsewhere, g.at)
		return
	}
	typ := quote(canonType(a.t))
	at, m := fmt.Sprintf(binAtFormat, a.n), fmt.Sprintf(optVarFormat, a.n)
	g.c.textf(a.depth, binDepOpenText, a.n, len(dep.ByMember), typ)
	g.binNoteDep(a, dep, at, m)
	g.c.textf(a.depth, binSwitchText, m)
	g.bin.binds = append(g.bin.binds, a.t.Args)
	for b, br := range dep.Branches {
		g.binArm(a, dep, b, br)
	}
	g.bin.binds = g.bin.binds[:len(g.bin.binds)-1]
	g.c.textf(a.depth, binDepCloseText, at, typ, m)
}

// binArm reads arm b of dep as the case of the tags naming it: emplaced in this package's dependent class, built through its branch's make hook in another package's (CODEGEN.md §5.14).
func (g *gen) binArm(a binAt, dep *ir.Dependent, b int, br *ir.Branch) {
	for m, arm := range dep.ByMember {
		if arm == b {
			g.c.textf(a.depth, binCaseText, m)
		}
	}
	g.c.linef(a.depth+1, openBrace)
	y, s := fmt.Sprintf(argVarFormat, a.n), g.storage(br.Type)
	args, define := []string{fmt.Sprintf(moveFormat, y)}, ""
	if ir.DefinesOf(g.p, ir.DefineTarget(br.Type)) != nil { // the define's value beside the key (DECISIONS 298)
		define = a.dst + memberAccess + g.pl.Dependent(dep).DefineValue
	}
	if dep.Pkg == g.p.Name {
		g.c.textf(a.depth+depthTwo, binEmplaceText, y, a.dst, b, g.blankExpr(s, br.Type.Named))
	} else {
		g.c.linef(a.depth+depthTwo, localFormat, s, y, g.blankInit(s, br.Type.Named, initBraces))
		if define != "" {
			define = fmt.Sprintf(binDefineLocalFormat, a.n)
			g.c.linef(a.depth+depthTwo, memberFormat, cppInt64, define, initZero)
			args = append(args, define)
		}
	}
	g.binChild(binAt{depth: a.depth + depthTwo, t: br.Type, dst: y, site: a.site, n: a.n + 1, define: define})
	if dep.Pkg != g.p.Name {
		g.c.linef(a.depth+depthTwo, assignFormat, a.dst, g.makeCall(dep.Pkg, g.pl.MakeBranchName(dep, br), args))
	}
	g.c.textAt(a.depth+depthTwo, binBreakText)
	g.c.linef(a.depth+1, closeBrace)
}

// binBitsMask is an `enc=bits` list: the uvarint of its members' codes' OR, its members in ascending code order, at most 2^63 − 1 with every bit some member's code (`bitsMask`), then its count refinement (BINARY.md §4.2, WIRE.md §5.3).
func (g *gen) binBitsMask(a binAt) {
	e, ok := a.t.Elem.Named.(*ir.Enum)
	if !ok {
		g.malformed(kindText(a.t.Kind), g.at)
		return
	}
	var codes, ords []string
	for _, m := range membersByCode(e) {
		codes, ords = append(codes, fmt.Sprintf(binCodeLitFormat, e.Members[m].Code)), append(ords, fmt.Sprint(m))
	}
	at := g.binAtLocal(a)
	g.c.textf(a.depth, binBitsMaskText, a.n, len(codes), strings.Join(codes, listSep), strings.Join(ords, listSep), a.dst, g.enumHelpers(e).Members, at)
	g.binRefine(a, countType(a.t), fmt.Sprintf(sizeCallFormat, a.dst), at, binVariantElementCount)
}

// membersByCode are an enum's member indices with a code above 0, in ascending code order.
func membersByCode(e *ir.Enum) []int {
	var out []int
	for i, m := range e.Members {
		if m.Code > 0 {
			out = append(out, i)
		}
	}
	slices.SortStableFunc(out, func(x, y int) int { return cmp.Compare(e.Members[x].Code, e.Members[y].Code) })
	return out
}
