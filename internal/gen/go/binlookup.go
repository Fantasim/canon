package gogen

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// binLookup reads a lookup, one level below its record (BINARY.md §4.12, §6.3): its domains, judged against the reader's (binDomains); then its cells in domain order, the first parameter slowest, as list elements of the result type, each one level below the lookup, at the site `<Record>.$<fn>()`, each stored at its parameters' indexes.
func (g *gen) binLookup(sb *strings.Builder, b *body, fn *ir.ExportFn, at binAt) {
	f := binFiniteOf(b, fn)
	if f == nil {
		g.failf(ErrMalformed, binNoLookupFormat, b.owner, fn.Name)
		return
	}
	if g.binResultWalks(f.res.T) {
		g.fail(newDetail(ErrMalformed, f.origin, lookupRefFormat, f.origin)) // E8019 ResolvedLookupResult
	}
	cat := at.in(binSite{owner: at.site.owner, field: dollar + fn.Name + funcScopeSuffix})
	cells := f.cells()
	fmt.Fprintf(sb, binPushFormat, g.lc.R)
	index := g.binDomains(sb, f, at.in(binSite{owner: at.site.owner, field: dollar + fn.Name}))
	res := f.res.T
	set := ""
	if f.res.Optional || res.Kind == types.Bool && !f.res.List {
		set = g.binBits(sb, strconv.Itoa(cells), cat)
	}
	c := g.temp(tempIndex)
	fmt.Fprintf(sb, defineFormat, c, zeroLit)
	idx := make([]string, len(f.dims))
	for n, d := range f.dims {
		i := g.temp(tempIndex)
		fmt.Fprintf(sb, rangeOpenFormat, i, strconv.Itoa(d))
		idx[n] = i
		if index[n] != "" {
			idx[n] = index[n] + lbracket + i + rbracket
		}
	}
	g.binCell(sb, f, binCellAt{recv: at.rec.recv, sub: strings.Join(binIndexes(idx), ""), set: set, c: c}, cat)
	fmt.Fprintf(sb, binIncFormat, c)
	sb.WriteString(strings.Repeat(closeBrace, len(f.dims)))
	fmt.Fprintf(sb, discardFormat, c)
	fmt.Fprintf(sb, binPopFormat, g.lc.R)
}

// binResultWalks reports a lookup result holding, through collections and an optional, a class that resolves a ref at load, which stage E refuses (E8019 ResolvedLookupResult).
func (g *gen) binResultWalks(t ir.TypeRef) bool {
	switch {
	case t.Kind == types.Record, t.Kind == types.Variant:
		return g.names.NeedsWalk(t.Named)
	case (t.Kind == types.List || t.Kind == types.Table || t.Kind == types.Map || t.Kind == types.Optional) && t.Elem != nil:
		return g.binResultWalks(*t.Elem)
	}
	return false
}

// binFiniteOf is b's lookup of fn, nil for none.
func binFiniteOf(b *body, fn *ir.ExportFn) *finiteMethod {
	for _, f := range b.finite {
		if f.fn == fn {
			return f
		}
	}
	return nil
}

// binCellAt is where a lookup's cell is read: its record, its indexes, the cell bit set ("" for none) and the cell's count in it.
type binCellAt struct{ recv, sub, set, c string }

// binCell reads one cell into its table: a Bool from the cell bit set, an optional cell only when its presence bit is set, else its value one level below; a ref cell's key, and its entry when resolved.
func (g *gen) binCell(sb *strings.Builder, f *finiteMethod, cell binCellAt, at binAt) {
	res := f.res
	if res.Optional {
		fmt.Fprintf(sb, ifOpenFormat, binDynBit(cell.set, cell.c))
	}
	switch {
	case !res.Optional && res.T.Kind == types.Bool && !res.List:
		g.binCellStore(sb, f, cell.recv+dot+f.store+cell.sub, binDynBit(cell.set, cell.c))
	case res.Ref != nil && !res.List:
		fmt.Fprintf(sb, binPushFormat, g.lc.R)
		k := g.binRefRead(sb, res.T, at, res.Main)
		fmt.Fprintf(sb, binPopFormat, g.lc.R)
		g.binRefCell(sb, f, cell, k, at)
	case res.Ref != nil && res.Resolved && res.Main:
		fmt.Fprintf(sb, binPushFormat, g.lc.R)
		keys, entries, _ := g.binRefLists(sb, res, res.T, at)
		fmt.Fprintf(sb, binPopFormat, g.lc.R)
		g.binListCell(sb, f, cell, binListRead{keys, entries})
	default:
		g.binCellStore(sb, f, cell.recv+dot+f.store+cell.sub, g.binChild(sb, f.res.T, at))
	}
	if res.Optional {
		sb.WriteString(closeBrace)
	}
}

// binIndexes are the index expressions of a cell.
func binIndexes(idx []string) []string {
	out := make([]string, len(idx))
	for i, x := range idx {
		out[i] = lbracket + x + rbracket
	}
	return out
}

// binCellStore stores a present cell x at cell: a {v, ok} pair, a value and its presence array, or the value.
func (g *gen) binCellStore(sb *strings.Builder, f *finiteMethod, cell, x string) {
	switch {
	case f.pair && !f.split:
		fmt.Fprintf(sb, cellPairFormat, cell, pairValue, pairOK, x)
	case f.split:
		fmt.Fprintf(sb, cellStoreFormat, cell, x)
		fmt.Fprintf(sb, markFormat, strings.Replace(cell, dot+f.store, dot+f.res.OKStore, 1))
	default:
		fmt.Fprintf(sb, cellStoreFormat, cell, x)
	}
}

// binRefCell stores a ref cell: its key, in the key table of a resolved result, and the entry it resolves to.
func (g *gen) binRefCell(sb *strings.Builder, f *finiteMethod, cell binCellAt, k binKey, at binAt) {
	res, recv, sub := f.res, cell.recv, cell.sub
	if !res.Resolved || !res.Main {
		g.binCellStore(sb, f, recv+dot+f.store+sub, k.stored)
		return
	}
	keys := recv + dot + res.KeyStore + sub
	if res.Optional {
		fmt.Fprintf(sb, cellPairFormat, keys, pairValue, pairOK, k.stored)
	} else {
		fmt.Fprintf(sb, cellStoreFormat, keys, k.stored)
	}
	fmt.Fprintf(sb, cellStoreFormat, recv+dot+f.store+sub, g.binResolve(sb, res.Ref, k, at))
}

// binListRead is a list of refs read: the lists of its keys and of the entries they resolve to.
type binListRead struct{ keys, entries string }

// binListCell stores a resolved list of refs cell: its keys in the key table, its entries in the cells, each a pair when optional.
func (g *gen) binListCell(sb *strings.Builder, f *finiteMethod, cell binCellAt, read binListRead) {
	keyCell := cell.recv + dot + f.res.KeyStore + cell.sub
	if f.res.Optional {
		fmt.Fprintf(sb, cellPairFormat, keyCell, pairValue, pairOK, read.keys)
	} else {
		fmt.Fprintf(sb, cellStoreFormat, keyCell, read.keys)
	}
	g.binCellStore(sb, f, cell.recv+dot+f.store+cell.sub, read.entries)
}

// binDependent is a dependent value (BINARY.md §4.11, §6.3): the uvarint of its discriminant's member, naming an arm that holds a value (`arm`), then the value as that arm's type, one level below; a tag whose discriminant lies in the record is compared with it at the record's end (D10). The arm is the tag: no key-to-branch table is held (DECISIONS 636).
func (g *gen) binDependent(sb *strings.Builder, t ir.TypeRef, at binAt) string {
	d, ok := t.Named.(*ir.Dependent)
	if !ok {
		g.failKind(t.Kind)
		return nilLit
	}
	var never []int
	for m, br := range d.ByMember {
		if br < 0 || br >= len(d.Branches) {
			never = append(never, m)
		}
	}
	off := g.temp(localAt)
	var tag, judge strings.Builder
	m := g.binOrdinal(&tag, len(d.ByMember), binArmKind, t, never)
	none := g.binNoneArgs(&judge, t.Args, at, off)
	if arm := g.binArmJudge(&judge, t, at, off, m); none || arm {
		fmt.Fprintf(sb, binOffsetFormat, off, g.lc.R)
	}
	sb.WriteString(tag.String() + judge.String())
	v := g.temp(tempValue)
	fmt.Fprintf(sb, binNewFormat, v, g.typeName(d))
	fmt.Fprintf(sb, switchTagFormat, m)
	arm := at
	arm.binds = append(append([][]*ir.Source(nil), at.binds...), t.Args)
	for i, br := range d.Branches {
		labels := make([]string, len(br.Members))
		for j, member := range br.Members {
			labels[j] = strconv.Itoa(member)
		}
		fmt.Fprintf(sb, caseFormat, strings.Join(labels, listSep))
		g.binArm(sb, d, i, v, arm)
	}
	sb.WriteString(closeBrace)
	return v
}

// binArm reads arm i of d into the new value v: its value, and a define branch's value (CODEGEN.md §5.6, §5.8), stored in this package's type, or built through the owner's branch hook (CODEGEN.md §5.14).
func (g *gen) binArm(sb *strings.Builder, d *ir.Dependent, i int, v string, at binAt) {
	if d.Pkg != g.p.Name {
		defer g.withRT(d.Pkg)() // a value of that package: its refs are its owner's (CODEGEN.md §2.8)
	}
	t := d.Branches[i].Type
	at.define = ir.DefineTarget(t) != nil
	var x, define string
	if g.names.Dependent(d).Branches[i].AsValue != "" && t.Kind == types.Ref {
		fmt.Fprintf(sb, binPushFormat, g.lc.R)
		k := g.binRefRead(sb, t, at, false)
		fmt.Fprintf(sb, binPopFormat, g.lc.R)
		x, define = k.stored, k.define
	} else {
		x = g.binChild(sb, t, at)
	}
	n := g.names.Dependent(d)
	if d.Pkg != g.p.Name {
		args := []string{x}
		if define != "" {
			args = append(args, define)
		}
		fmt.Fprintf(sb, cellStoreFormat, pointer+v, g.qualify(d.Pkg, g.names.MakeBranchName(d, d.Branches[i]))+callArgs(args))
		return
	}
	if define != "" {
		fmt.Fprintf(sb, assignFormat, v, n.DefineStore, define)
	}
	fmt.Fprintf(sb, assignPairFormat, v+dot+n.BranchStore, v+dot+n.ValueStore, n.Branches[i].Member, x)
}

// binDomains reads a lookup's domains in parameter order (BINARY.md §4.12, §6.3): nothing for an enum or a Bool; an integer's first value and count; a ref's count, then its keys, each one level below and checked as a key of its type, never looked up; then, when one is read, their cell count (`cells` at the lookup's first byte) and each against the reader's: an integer's first value and count (`domain`), a ref's keys increasing (`domainOrder` at the first out of place), then equal to the reader's in key order (`domain` at the count). It is, per parameter, the table from a cell's position in the file's key order to its index in entry order, "" when they agree.
func (g *gen) binDomains(sb *strings.Builder, f *finiteMethod, at binAt) []string {
	index := make([]string, len(f.fn.Params))
	start, counts, judge := "", []string{}, strings.Builder{}
	for i, p := range f.fn.Params {
		if p.Type.Kind != types.Int && p.Type.Kind != types.Ref {
			counts = append(counts, strconv.Itoa(f.dims[i]))
			continue
		}
		if start == "" {
			start = g.binOffset(sb)
		}
		want, _ := tableDomain(f.fn, i)
		if p.Type.Kind == types.Int {
			counts = append(counts, g.binIntDomain(sb, &judge, want, at))
			continue
		}
		n, perm := g.binRefDomain(sb, &judge, p.Type, want, at)
		counts, index[i] = append(counts, goUint64+lparen+n+rparen), perm
	}
	if start != "" {
		fmt.Fprintf(sb, discardFormat, g.lc.R+dot+fmt.Sprintf(binCellsCall, start, strings.Join(counts, listSep)))
		sb.WriteString(judge.String())
	}
	return index
}

// binIntDomain reads an integer domain's first value and count, and writes to judge their judgment against the reader's want (`domain` at the first value); it is the count.
func (g *gen) binIntDomain(sb, judge *strings.Builder, want []value.Value, at binAt) string {
	off := g.binOffset(sb)
	lo := g.binCall(sb, fmt.Sprintf(binIntCall, intLit(math.MinInt64), intLit(math.MaxInt64), strconv.Quote(types.IntType.String())))
	n := g.binCall(sb, binUvarintCall)
	first := int64(0)
	if len(want) > 0 {
		if x, ok := want[0].(*value.Int); ok {
			first = x.V
		}
	}
	cond := lo + binDiffers + intLit(first) + orSep + n + binDiffers + strconv.Itoa(len(want))
	fmt.Fprintf(judge, binUnlessFormat, cond, g.binRefuse(off, binDomainRefusal, at.site))
	return n
}

// binRefDomain reads a ref domain's count and keys, noting whether they increase and equal the reader's want in key order, and writes their judgment to judge; it is the count and the table from a key's position in that order to its entry's.
func (g *gen) binRefDomain(sb, judge *strings.Builder, t ir.TypeRef, want []value.Value, at binAt) (string, string) {
	off := g.binOffset(sb)
	n := g.binCall(sb, fmt.Sprintf(binCountCall, 1))
	keys, perm, typ := g.binDomainKeys(t, want)
	table, same, order, prev, j, kat := g.temp(tempValue), g.temp(tempOK), g.temp(localAt), g.temp(tempKey), g.temp(tempIndex), g.temp(localAt)
	fmt.Fprintf(sb, binDomainOpenFormat, table, typ, strings.Join(keys, listSep), same, order, n, len(keys), prev, j, g.lc.R, kat)
	k := g.binDomainKey(sb, t, at, kat)
	fmt.Fprintf(sb, binDomainCloseFormat, g.lc.R, j, order, k, prev, kat, table, same)
	fmt.Fprintf(judge, ifOpenFormat, order+binNotBefore)
	judge.WriteString(g.binRefuse(order, binDomainOrderVariant, at.site))
	judge.WriteString(closeBrace)
	fmt.Fprintf(judge, ifOpenFormat, not+same)
	judge.WriteString(g.binRefuse(off, binDomainRefusal, at.site))
	judge.WriteString(closeBrace)
	return n, binIntTableOpen + strings.Join(perm, listSep) + rbrace
}

// binDomainKey reads a ref domain's key at kat, one level below: a coded ref's code, its own checks then a member's (`unknownValue`), as an int64; else the key, as its leaf's type reads it, never looked up.
func (g *gen) binDomainKey(sb *strings.Builder, t ir.TypeRef, at binAt, kat string) string {
	leaf := ir.RefLeaf(t)
	if leaf.Coded != nil {
		return g.binCodedKey(sb, leaf, at, binCodedAt{off: kat}).order
	}
	kt := g.binKeyType(t)
	kt.Range = nil
	return g.binValue(sb, kt, at)
}

// binDomainKeys are the reader's domain of a ref parameter as the file writes it, each key a Go literal in key order (BINARY.md §4.12, §5.5): a coded ref's codes ascending, else String keys by bytes; with, for each, its entry's position in want, and the keys' Go type.
func (g *gen) binDomainKeys(t ir.TypeRef, want []value.Value) ([]string, []string, string) {
	leaf := ir.RefLeaf(t)
	type key struct {
		text string
		code int64
		at   int
	}
	var ks []key
	for i, v := range want {
		r, ok := v.(*value.Ref)
		if !ok {
			continue
		}
		k := key{text: r.Key.Text(), at: i}
		if leaf.Coded != nil {
			if c := slices.Index(leaf.Coded.Keys, k.text); c >= 0 && c < len(leaf.Coded.Codes) {
				k.code = leaf.Coded.Codes[c]
			}
		}
		ks = append(ks, k)
	}
	slices.SortStableFunc(ks, func(a, b key) int {
		if leaf.Coded != nil {
			return cmp.Compare(a.code, b.code)
		}
		return cmp.Compare(a.text, b.text)
	})
	lits, perm := make([]string, len(ks)), make([]string, len(ks))
	for i, k := range ks {
		lits[i], perm[i] = strconv.Quote(k.text), strconv.Itoa(k.at)
		if leaf.Coded != nil {
			lits[i] = intLit(k.code)
		}
	}
	if leaf.Coded != nil {
		return lits, perm, goInt64
	}
	return lits, perm, goString
}
