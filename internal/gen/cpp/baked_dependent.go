package cppgen

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// fillDependent writes a dependent value, or each element of a list of them, into the branch the record's own discriminant selects (CODEGEN.md §5.6), an optional opt_t stores through its setter (§7.2).
func (g *gen) fillDependent(a at, p place, fields []*ir.Field, f *ir.Field, r *value.Record) {
	v := g.fieldOf(r, f.Name)
	if p.opt != nil && absent(v) {
		g.fillOpt(a, *p.opt, f.Type, v)
		return
	}
	d, br := g.recordBranch(fields, f, r, v)
	switch {
	case d == nil:
	case p.opt != nil:
		g.optBlock(a, *p.opt, g.globalStorage(f.Type, false), func(in at, local string) { g.fillBranch(in, local, d, br, v) })
	case f.Optional:
		a.line(emplaceStmtFormat, p.key, "")
		g.fillBranch(a, fmt.Sprintf(derefFormat, p.key), d, br, v)
	default:
		g.fillBranch(a, p.key, d, br, v)
	}
}

// fillBranch writes v, a dependent value of branch br of d or a list of them, into target.
func (g *gen) fillBranch(a at, target string, d *ir.Dependent, br int, v value.Value) {
	bt := d.Branches[br].Type
	one := func(lhs string, e value.Value) {
		if d.Pkg != g.p.Name { // another package's: its branch hook (CODEGEN.md §5.14)
			args := []string{g.element(bt, e)}
			if ir.DefinesRef(bt) {
				args = append(args, g.defineLit(bt, e))
			}
			a.line(assignFormat, lhs, g.makeCall(d.Pkg, g.pl.MakeBranchName(d, d.Branches[br]), args))
			return
		}
		a.line(emplaceBranchFormat, lhs, br, g.element(bt, e))
		if ir.DefinesRef(bt) {
			a.line(assignFormat, lhs+memberAccess+g.pl.Dependent(d).DefineValue, g.defineLit(bt, e))
		}
	}
	l, isList := v.(*value.List)
	if !isList {
		one(target, v)
		return
	}
	a.line(resizeFormat, target, strconv.Itoa(len(l.Elems)))
	if g.dependentLoop(a, target, d, br, l) {
		return
	}
	for i, e := range l.Elems {
		one(fmt.Sprintf(indexFormat, target, strconv.Itoa(i)), e)
	}
}

// dependentLoop writes a list of dependent values of branch br from arrays by one loop: the
// values, and a define ref's values; false when they stay per element (DECISIONS 392).
func (g *gen) dependentLoop(a at, target string, d *ir.Dependent, br int, l *value.List) bool {
	bt := d.Branches[br].Type
	name, ok := g.hoistElems(bt, l.Elems)
	if !ok {
		return false
	}
	elem := fmt.Sprintf(indexFormat, target, indexLocal)
	arg := fmt.Sprintf(nestedLeafFormat, g.storage(bt), name, indexLocal)
	args := []string{arg}
	var defines string
	if ir.DefinesRef(bt) {
		items := make([]string, len(l.Elems))
		for i, e := range l.Elems {
			items[i] = g.defineLit(bt, e)
		}
		defines = fmt.Sprintf(indexFormat, g.pool.array(cppInt64, items), indexLocal)
		args = append(args, defines)
	}
	a.line(countForFormat, indexLocal, indexLocal, len(l.Elems), indexLocal)
	switch {
	case d.Pkg != g.p.Name: // another package's: its branch hook (CODEGEN.md §5.14)
		a.in().line(assignFormat, elem, g.makeCall(d.Pkg, g.pl.MakeBranchName(d, d.Branches[br]), args))
	default:
		a.in().line(emplaceBranchFormat, elem, br, arg)
		if defines != "" {
			a.in().line(assignFormat, elem+memberAccess+g.pl.Dependent(d).DefineValue, defines)
		}
	}
	a.line(closeBrace)
	return true
}

// defineLit is the value of the define a key e of ref type t names, from the package's define table (CODEGEN.md §5.8).
func (g *gen) defineLit(t ir.TypeRef, e value.Value) string {
	d := ir.DefinesOf(g.p, ir.DefineTarget(t))
	r, isRef := e.(*value.Ref)
	i := -1
	if d != nil && isRef {
		i = slices.Index(d.Names, r.Key.S)
	}
	if i < 0 || i >= len(d.Values) {
		g.malformed(defineMissing, g.at)
		return cppInvalid
	}
	return intLit(d.Values[i])
}

// bakedBranch is the dependent type app applies and the branch r's discriminant selects, read down ir.DiscFields' path; nil where stage E refuses (E8019 DependentType, E3801).
func (g *gen) bakedBranch(fields []*ir.Field, app ir.TypeRef, r *value.Record) (*ir.Dependent, int) {
	d, ok := app.Named.(*ir.Dependent)
	path := ir.DiscFields(fields, app)
	if !ok || path == nil {
		g.malformed(dependentBadPath, g.at)
		return nil, 0
	}
	disc := value.Value(r)
	for _, f := range path {
		rec, isRecord := disc.(*value.Record)
		if !isRecord {
			g.malformed(dependentBadPath, g.at)
			return nil, 0
		}
		disc = g.fieldOf(rec, f.Name)
	}
	m := -1
	switch x := disc.(type) {
	case *value.Member:
		m = x.Index
	case *value.Bool:
		m = boolOrdinal(x.V)
	}
	if m < 0 || m >= len(d.ByMember) || d.ByMember[m] < 0 || d.ByMember[m] >= len(d.Branches) {
		g.malformed(dependentNoBranch, g.at)
		return nil, 0
	}
	return d, d.ByMember[m]
}

// boolOrdinal is a Bool's position in its domain, false then true: 0 or 1, as a Bool define writes it too (CODEGEN.md §5.6, §5.10, §7.9).
func boolOrdinal(b bool) int {
	if b {
		return 1
	}
	return 0
}

// fillDefine writes a define ref's values beside its keys, from the package's define table (CODEGEN.md §5.8).
func (g *gen) fillDefine(a at, lhs string, f *ir.Field, v value.Value) {
	if _, member, ok := g.pl.DefineValue(f); ok {
		g.fillDefineTo(a, lhs+memberAccess+member, f, v)
	}
}

// fillDefineTo writes the values of define ref f's keys v into dst.
func (g *gen) fillDefineTo(a at, dst string, f *ir.Field, v value.Value) {
	lookup := func(e value.Value) string { return g.defineLit(f.Type, e) }
	l, isList := v.(*value.List)
	if !isList {
		a.line(assignFormat, dst, lookup(v))
		return
	}
	items := make([]string, len(l.Elems))
	for i, e := range l.Elems {
		items[i] = lookup(e)
	}
	storage := g.storage(defineValueType(f.Type))
	if g.hoists(len(items)) { // DECISIONS 392
		a.line(assignFormat, dst, rangeOf(storage, g.pool.array(cppInt64, items)))
		return
	}
	a.line(assignFormat, dst, storage+openBrace+strings.Join(items, listSep)+closeBrace)
}
