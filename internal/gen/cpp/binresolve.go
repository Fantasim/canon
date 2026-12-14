package cppgen

import (
	_ "embed"
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The text of a data snapshot's loader and of the resolvers that set a value's refs once its rows are read (CODEGEN.md §5.8, §5.11; ADR-0028 §6.8, §6.14).
var (
	//go:embed text/bin/resolve_open.txt
	binResolveOpenText string
	//go:embed text/bin/resolve_list.txt
	binResolveListText string
	//go:embed text/bin/snapshot_open.txt
	binSnapshotOpenText string
	//go:embed text/bin/snapshot_close.txt
	binSnapshotCloseText string
	//go:embed text/bin/snapshot_rows_open.txt
	binSnapshotRowsOpenText string
	//go:embed text/bin/emplace_refs.txt
	binEmplaceRefsText string
	//go:embed text/bin/resolve_case.txt
	binResolveCaseText string
	//go:embed text/bin/resolve_opt.txt
	binResolveOptText string
	//go:embed text/bin/resolve_one.txt
	binResolveOneText string
	//go:embed text/bin/walk.txt
	binWalkText string
)

// binSnapshot writes the snapshot's loader: each @reload value's file read and its head checked in turn, in declaration order, stopping at the first failure; then each file's rows in that order, a ref into another value of the snapshot looked up in its head's key column as it is read; then the refs set, once no row moves (ADR-0028 §6.14; Go's order).
func (g *gen) binSnapshot() {
	snap := g.pl.SnapshotName()
	g.c.textf(1, binSnapshotOpenText, snap, g.pl.AccessSnapshotLoader())
	var sets, rows writer
	for i, v := range g.values {
		if !v.Reload {
			continue
		}
		want := fmt.Sprintf(binWantIndexFormat, i)
		g.binExpect(depthTwo, v, want)
		g.c.textf(depthTwo, binSnapshotFileText, i, quote(pathSep+v.Name+types.BinaryDataExt), want)
		m, err := g.member(v.Name)
		g.fail(err)
		rows.textf(depthTwo, binSnapshotRowsText, i, g.pl.OpenName(v), m)
		if slot := g.binSlotOf(v); slot != "" {
			sets.linef(depthTwo, binHeadSetFormat, slot, fmt.Sprint(i))
		}
	}
	g.c.textAt(depthTwo, binSnapshotRowsOpenText)
	if g.binHeads {
		g.c.textAt(depthTwo, binHeadsHoldText)
	}
	g.c.write(sets.String())
	g.c.write(rows.String())
	g.c.textAt(depthTwo, binSnapshotCloseText)
	walks := g.walks()
	for _, v := range g.values {
		m, err := g.member(v.Name)
		switch {
		case !v.Reload || err != nil || !g.rootWalks(v, walks):
		case v.Type.Kind == types.Record:
			g.c.textf(depthTwo, binResolveOneText, snapHolder+m, snapCtx)
		default:
			g.c.linef(depthTwo, binResolveRowsFormat, snapHolder+m+memberAccess, snapCtx)
		}
	}
	g.c.linef(depthTwo, returnSnap)
	g.c.linef(1, closeBrace)
	g.c.blank()
}

// binResolveValue is what sets the refs of a loaded value, once its rows are read: each row resolved in its own container (CODEGEN.md §5.8); "" when its rows hold no ref to set.
func (g *gen) binResolveValue(v *ir.Value) string {
	if v.Type.Kind == types.Record || !g.rootWalks(v, g.walks()) {
		return ""
	}
	return fmt.Sprintf(binResolveRowsFormat, binOutArrow, binOutObj) + newline
}

// binResolvers write one Resolve overload per class of walks, setting the pointers of each ref the class or the classes it holds resolve: every key was looked up when it was read, so none fails (CODEGEN.md §5.8, BINARY.md §6.3).
func (g *gen) binResolvers(walks []class) {
	for _, c := range walks {
		ctx, snapshot := g.ctxOf(c)
		g.c.textf(1, binResolveOpenText, g.className(c), ctx)
		if c.variant != nil && c.cs == nil {
			g.binResolveCases(c.variant)
		} else {
			g.binResolveBody(c, snapshot)
		}
		g.c.linef(1, closeBrace)
		g.c.blank()
	}
}

// binResolveCases resolves the case a variant holds, each case with a ref to set by its own overload.
func (g *gen) binResolveCases(v *ir.Variant) {
	for i, cs := range v.Cases {
		if len(cs.Fields) > 0 && g.needsWalk(cs) {
			g.c.textf(depthTwo, binResolveCaseText, i)
		}
	}
}

// binResolveBody sets each resolved slot of c, then resolves the classes its fields and stored results hold.
func (g *gen) binResolveBody(c class, snapshot bool) {
	g.walking, g.walkSnap = c, snapshot
	for _, r := range g.slots[c.key()] {
		g.binResolveSlot(r)
	}
	fields, fns := c.shape()
	for _, f := range fields {
		if m, err := g.member(f.Name); err == nil && g.binHolds(f.Type) {
			g.binWalk(depthTwo, f.Type, f.Optional, g.walkRead(f.Name, m, f.Type, g.optField(f)))
		}
	}
	for _, fn := range fns {
		t, optional := resultType(fn.Result)
		m, err := g.member(fn.Name)
		switch {
		case err != nil || fn.Kind == ir.FnTranslated || !g.binHolds(t) || fn.Kind == ir.FnLookup && cellCount(g.domains(fn)) == 0:
		case fn.Kind == ir.FnLookup:
			g.c.linef(depthTwo, countForFormat, cellLoopVar, cellLoopVar, cellCount(g.domains(fn)), cellLoopVar)
			g.binWalk(depthTwo+1, t, optional, fmt.Sprintf(indexFormat, xPrefix+m, cellLoopVar))
			g.c.linef(depthTwo, closeBrace)
		default:
			g.binWalk(depthTwo, t, optional, g.walkRead(fn.Name, m, t, optFn(fn)))
		}
	}
}

// binFind is the entry key names in target, found in the snapshot or the holder's own container: a coded table's through Get of its id, any other's through Find.
func (g *gen) binFind(target *ir.Value, key string) string {
	holder := binCtx
	if g.walkSnap {
		m, err := g.member(target.Name)
		g.fail(err)
		holder = ctxPrefix + m
	}
	if target.Type.Coded != nil {
		return fmt.Sprintf(binGetFormat, holder, key)
	}
	return fmt.Sprintf(binFindFormat, holder, key)
}

// binResolveSlot points a slot at its entries: a key, a present optional's, a list's one by one, each lookup cell's.
func (g *gen) binResolveSlot(r resolved) {
	key, ref, depth := xPrefix+r.read, xPrefix+r.ref, depthTwo
	if r.cells > 0 {
		g.c.linef(depth, countForFormat, cellLoopVar, cellLoopVar, r.cells, cellLoopVar)
		key, ref, depth = fmt.Sprintf(indexFormat, xPrefix+r.member, cellLoopVar), fmt.Sprintf(indexFormat, ref, cellLoopVar), depth+1
	}
	elem := binKeysVar
	switch {
	case r.list && r.optional:
		g.c.linef(depth, ifOpenFormat, key)
		g.c.textf(depth+1, binEmplaceRefsText, ref)
		g.c.textf(depth+1, binResolveListText, fmt.Sprintf(derefFormat, key), refsVar, g.binFind(r.target, elem))
		g.c.linef(depth, closeBrace)
	case r.list:
		g.c.textf(depth, binResolveListText, key, ref, g.binFind(r.target, elem))
	case r.optional:
		g.c.textf(depth, binResolveOptText, key, ref, g.binFind(r.target, fmt.Sprintf(derefFormat, key)))
	default:
		g.c.linef(depth, assignFormat, ref, g.binFind(r.target, key))
	}
	if r.cells > 0 {
		g.c.linef(depthTwo, closeBrace)
	}
}

// binHolds reports a type holding, by value, a class to resolve.
func (g *gen) binHolds(t ir.TypeRef) bool {
	switch {
	case t.Kind == types.Record, t.Kind == types.Variant:
		return g.needsWalk(t.Named)
	case (t.Kind == types.List || t.Kind == types.Table || t.Kind == types.Map || t.Kind == types.Optional) && t.Elem != nil:
		return g.binHolds(*t.Elem)
	}
	return false
}

// binWalk resolves the classes a value of type t holds: directly, through an optional, or through the elements of a list, a keyed list, a table or a map's values.
func (g *gen) binWalk(depth int, t ir.TypeRef, optional bool, expr string) {
	n := fmt.Sprintf(indexVarFormat, depth)
	switch {
	case optional:
		g.c.linef(depth, ifOpenFormat, expr)
		g.binWalk(depth+1, t, false, fmt.Sprintf(derefFormat, expr))
		g.c.linef(depth, closeBrace)
	case t.Kind == types.Optional:
		g.binWalk(depth, *t.Elem, true, expr)
	case t.Kind == types.Map:
		g.c.linef(depth, lenLoopFormat, n, n, expr, n)
		g.binWalk(depth+1, *t.Elem, false, fmt.Sprintf(mapElemFormat, g.storage(*t.Elem), expr, n))
		g.c.linef(depth, closeBrace)
	case t.Kind == types.Table || t.Kind == types.List && t.KeyedBy != nil:
		g.c.linef(depth, lenLoopFormat, n, n, expr, n)
		g.binWalk(depth+1, *t.Elem, false, fmt.Sprintf(keyedElemFormat, g.storage(*t.Elem), expr, n))
		g.c.linef(depth, closeBrace)
	case t.Kind == types.List:
		g.c.linef(depth, forFormat, n, n, expr, n)
		g.binWalk(depth+1, *t.Elem, false, fmt.Sprintf(indexFormat, expr, n))
		g.c.linef(depth, closeBrace)
	default:
		g.c.textf(depth, binWalkText, expr)
	}
}
