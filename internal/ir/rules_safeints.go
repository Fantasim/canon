package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// checkSafeInts is E8101: every integer a TypeScript emit writes fits a number, unless its field or fn has @ts(bigint) (CODEGEN.md §4.1, DECISIONS 279(d), 540 (D-TSBIGFN)): values with the stored results of the records they hold, coded ids' codes, constants, ref keys, and the package's precomputed fn results and lookup tables, whose finding (variant `result`) names the fn. A fn or value the mode already refuses gets none, one finding per cause: no value's own data in `types` mode, which emits none (decision 194; selectedValues), nothing in a refused mode (decision 213), no package fn in data mode (E8013) or types mode (E8014), no method table keyed by a ref in data mode (E8013).
func (s *stage) checkSafeInts(u *unit, es *emitSite) {
	c := &safeInts{s: s, u: u, mode: es.e.Mode, byRecv: map[*ExportFn]map[*value.Record]*Instance{}, seen: map[*value.Record]bool{}, walked: map[intWalk]bool{}}
	if !modeRefused(es.e) {
		written := selectedValues(u, es.e)
		for _, v := range written {
			c.check(v.v.V, intSite{field: v.v.Name}, v.span().span())
		}
		c.codedIDs(written)
	}
	for _, cs := range u.consts {
		c.check(cs.c.V, intSite{field: cs.c.Name}, cs.span())
	}
	if modeRefused(es.e) || es.e.Mode == ModeData || es.e.Mode == ModeTypes {
		return // a package fn is E8013's in data mode and E8014's in types mode: one finding per cause
	}
	for _, site := range u.fns {
		if site.fn.Kind != FnTranslated && !site.text {
			c.span = site.span()
			c.results(site.fn, site.fn.Value, site.fn.Table)
		}
	}
}

// codedIDs is E8101 `field` at each coded table whose id the ts emit declares without writing its rows (types mode, a value its values leaves out): <Id>Codes holds every code, a number unless the code field has @ts(bigint) (CODEGEN.md §5.3, DECISIONS 619); a written table's codes are its rows' fields, reported there.
func (c *safeInts) codedIDs(written []*valueSite) {
	for _, v := range c.u.values {
		f, _ := codeFieldAt(v.t)
		if f == nil || v.v.Type.Coded == nil || bigField(f) || slices.Contains(written, v) {
			continue
		}
		c.span = v.span().span()
		label := c.fieldLabel(v.t.Base().(*types.TableType).Elem, f.Name)
		for _, code := range v.v.Type.Coded.Codes {
			if outsideSafe(code) {
				c.report(&value.Int{V: code}, intSite{field: label})
			}
		}
	}
}

// safeInts finds the unsafe integers of one ts emit, reporting them at span, the value, constant or fn being checked; byRecv indexes each method's stored results by receiver; seen holds the records already checked, once each, since one record may be reached from several values or results; walked the lists, maps and tables already walked, once per site and span, since a shared one holds the same findings each time (ADR-0027 §17.3).
type safeInts struct {
	s      *stage
	u      *unit
	mode   Mode
	byRecv map[*ExportFn]map[*value.Record]*Instance
	seen   map[*value.Record]bool
	walked map[intWalk]bool
	span   source.Span
}

// intWalk is a list, map or table met at a site, reported at a span: E8101 names the site's field and bigint flag and is reported at the span, so these three decide what a second meeting would report.
type intWalk struct {
	c    value.Value
	site intSite
	span source.Span
}

// first reports that c was not yet walked at site under the span being checked, and marks it walked.
func (c *safeInts) first(v value.Value, site intSite) bool {
	k := intWalk{c: v, site: site, span: c.span}
	if c.walked[k] {
		return false
	}
	c.walked[k] = true
	return true
}

// intSite is what holds an integer: a field, or, at a fn result's own positions, the fn, each with its @ts(bigint).
type intSite struct {
	field, fn string
	big       bool
}

// check reports at span each unsafe integer of v held at site.
func (c *safeInts) check(v value.Value, site intSite, span source.Span) {
	c.span = span
	c.walk(v, site)
}

// results reports the unsafe integers of a stored fn result and of its lookup cells, none at the fn's own positions when it has @ts(bigint); a record's fields keep their own flags (DECISIONS 540 (D-TSBIGFN), 581).
func (c *safeInts) results(fn *ExportFn, result value.Value, table *LookupTable) {
	site := intSite{fn: c.fnLabel(fn), big: fn.BigInt}
	if result != nil {
		c.walk(result, site)
	}
	c.each(cellsOf(table), site)
}

// walk reports each integer of v outside ±(2^53 - 1), a ref's integer key included unless its key field is @ts(bigint) (DECISIONS 278); an element or map entry belongs to the site holding its collection, a record's field to the field.
func (c *safeInts) walk(v value.Value, site intSite) {
	switch x := v.(type) {
	case *value.Int:
		if !site.big && outsideSafe(x.V) {
			c.report(x, site)
		}
	case *value.Ref:
		if key, ok := c.unsafeRefKey(x); ok {
			c.report(&value.Int{V: x.Key.I}, intSite{field: key})
		}
	case *value.Record:
		c.record(x)
	default:
		c.container(v, site)
	}
}

// container walks a list, map or table once per site and span (ADR-0027 §17.3).
func (c *safeInts) container(v value.Value, site intSite) {
	switch x := v.(type) {
	case *value.List:
		if c.first(v, site) {
			c.each(x.Elems, site)
		}
	case *value.Map:
		if c.first(v, site) {
			c.each(x.Keys, site)
			c.each(x.Vals, site)
		}
	case *value.Table:
		if c.first(v, site) {
			for _, e := range x.Entries {
				c.record(e)
			}
		}
	}
}

func (c *safeInts) each(vs []value.Value, site intSite) {
	for _, v := range vs {
		c.walk(v, site)
	}
}

// record checks each field under its own name and @ts(bigint) flag, then the results its precomputed and finite-parameter fns store for it (CODEGEN.md §5.10, DECISIONS 279(d)).
func (c *safeInts) record(x *value.Record) {
	if c.seen[x] {
		return
	}
	c.seen[x] = true
	fields, fns := c.s.classOf(x.T)
	for i, fv := range x.Fields {
		if i < len(fields) {
			c.walk(fv, intSite{field: c.fieldLabel(x.T, fields[i].Name), big: fields[i].BigInt})
		}
	}
	for _, fn := range fns {
		if in := c.instance(fn, x); in != nil && fn.Kind != FnTranslated && (c.mode != ModeData || !refKeyedLookup(fn)) {
			c.results(fn, in.Result, in.Table)
		}
	}
}

// instance is fn's stored result for the receiver recv, nil when none.
func (c *safeInts) instance(fn *ExportFn, recv *value.Record) *Instance {
	idx, ok := c.byRecv[fn]
	if !ok {
		idx = map[*value.Record]*Instance{}
		for _, in := range fn.Instances {
			idx[in.Recv] = in
		}
		c.byRecv[fn] = idx
	}
	return idx[recv]
}

// fnLabel is a fn as E8101 names it: `per` or `K.per`, qualified when another package declares it.
func (c *safeInts) fnLabel(fn *ExportFn) string {
	site := c.s.fnObjs[fn]
	if site == nil {
		return fn.Name
	}
	if site.pkg != c.u.p.Name {
		return site.pkg + qnameSep + site.label
	}
	return site.label
}

func (c *safeInts) report(n *value.Int, site intSite) {
	if site.fn != "" {
		c.u.report(diag.E8101.AtResult(c.span, n, site.fn))
		return
	}
	c.u.report(diag.E8101.AtField(c.span, n, site.field))
}

// classOf is the IR fields and export fns of the declaration a record value's type names.
func (s *stage) classOf(t types.Type) ([]*Field, []*ExportFn) {
	switch d := t.Base().(type) {
	case *types.RecordType:
		if r, ok := s.named[d].(*Record); ok {
			return r.Fields, r.Methods
		}
	case *types.AppliedRecord:
		return s.classOf(d.Rec)
	case *types.CaseType:
		if v, ok := s.named[d.Variant].(*Variant); ok && d.Index < len(v.Cases) {
			return classBody(v.Cases[d.Index])
		}
	}
	return nil, nil
}

// unsafeRefKey reports a ref whose integer key is outside ±(2^53 - 1) and whose key field at its chain's leaf (types.CollChain: the last key field met), named for the fix as `Record.field`, qualified when another package declares the record (ERRORS.md §1.3), has no @ts(bigint) (DECISIONS 278, 456).
func (c *safeInts) unsafeRefKey(x *value.Ref) (string, bool) {
	r, ok := x.T.Base().(*types.RefType)
	if !ok || r.Target == nil || r.Target.KeyedBy == nil || !x.Key.IsInt {
		return "", false
	}
	leaf := types.CollChain(r.Target, types.Resolved).Field
	if bigField(leaf) {
		return "", false
	}
	return c.leafLabel(r.Target, leaf), outsideSafe(x.Key.I)
}

// leafLabel is the key field leaf, the last of coll's chain of ref keys, as fieldLabel names it in the record the last collection holds; the bare field when no record holds it.
func (c *safeInts) leafLabel(coll *types.Collection, leaf *types.Field) string {
	seen := []*types.Collection{coll}
	for {
		next, ok := coll.KeyedBy.Type.Base().(*types.RefType)
		if !ok || next.Target == nil || next.Target.KeyedBy == nil || slices.Contains(seen, next.Target) {
			break
		}
		coll = next.Target
		seen = append(seen, coll)
	}
	return c.fieldLabel(coll.Elem, leaf.Name)
}

// fieldLabel is the field name of a record of type t as E8101 names it: bare when the finding's package declares the record, `pkg.Record.field` when another does (ERRORS.md §1.3); a case of a variant is `pkg.Variant.Case.field`; bare when t is no record.
func (c *safeInts) fieldLabel(t types.Type, name string) string {
	var pkg, owner string
	switch e := t.Base().(type) {
	case *types.RecordType:
		pkg, owner = e.Pkg, e.Name
	case *types.AppliedRecord:
		pkg, owner = e.Rec.Pkg, e.Rec.Name
	case *types.CaseType:
		pkg, owner = e.Variant.Pkg, e.Variant.Name+qnameSep+e.Name
	}
	if pkg == "" || pkg == c.u.p.Name {
		return name
	}
	return pkg + qnameSep + owner + qnameSep + name
}

// refKeyedLookup reports a finite-parameter fn with a ref parameter: data files hold no table of one (E8013, CODEGEN.md §5.10).
func refKeyedLookup(fn *ExportFn) bool {
	return fn.Kind == FnLookup && slices.ContainsFunc(fn.Params, func(p *Param) bool { return p.Type.Kind == types.Ref })
}
