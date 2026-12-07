package cppgen

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// walks are the classes holding a resolved ref: each gets a Resolve overload (§5.9, §5.11).
func (g *gen) walks() []class {
	var out []class
	for _, c := range g.classes {
		if g.needsWalk(c.key()) {
			out = append(out, c)
		}
	}
	return out
}

// needsWalk reports a class holding, itself or through the classes it holds, a resolved slot.
func (g *gen) needsWalk(key any) bool { return g.reachesSlot(key, map[any]bool{}) }

func (g *gen) reachesSlot(key any, seen map[any]bool) bool {
	c, ok := g.classNamed(key)
	if !ok || seen[key] {
		return false
	}
	seen[key] = true
	if len(g.slots[key]) > 0 || g.checksKeys(c) {
		return true
	}
	for _, to := range heldClasses(c) {
		if g.reachesSlot(to, seen) {
			return true
		}
	}
	return false
}

// heldClasses are the classes a class's fields (or a variant's cases) hold by value.
func heldClasses(c class) []any {
	var out []any
	if c.variant != nil && c.cs == nil {
		for _, cs := range c.variant.Cases {
			if len(cs.Fields) > 0 {
				out = append(out, cs)
			}
		}
		return out
	}
	fields, _ := c.shape()
	var deps []dep
	for _, f := range fields {
		deps = typeDeps(f.Type, true, deps)
	}
	for _, d := range deps {
		out = append(out, d.to)
	}
	return out
}

func (g *gen) classNamed(key any) (class, bool) {
	for _, c := range g.classes {
		if c.key() == key {
			return c, true
		}
	}
	return class{}, false
}

// ctxOf is where Resolve finds targets: the snapshot, or the holder's own container (§5.8).
func (g *gen) ctxOf(c class) (typ string, snapshot bool) {
	holders := g.holders[c.key()]
	if len(holders) == 0 || holders[0].Reload {
		return g.pl.SnapshotName(), true
	}
	return g.pl.ContainerName(holders[0]), false
}

// resolvers writes one Resolve overload per class of walks; a key naming no entry fails the
// load with the row, the field and the key (log-2026-09-24, gen/cpp round 3).
func (g *gen) resolvers(walks []class) {
	for _, c := range walks {
		ctx, snapshot := g.ctxOf(c)
		g.c.blank()
		g.c.linef(1, resolveOpenFormat, g.className(c), ctx)
		if c.variant != nil && c.cs == nil {
			g.resolveCases(c.variant)
		} else {
			g.resolveBody(c, snapshot)
		}
		g.c.linef(depthTwo, returnTrue)
		g.c.linef(1, closeBrace)
	}
}

// resolveCases resolves the case a variant holds, when that case holds a resolved ref.
func (g *gen) resolveCases(v *ir.Variant) {
	for i, cs := range v.Cases {
		if len(cs.Fields) > 0 && g.needsWalk(cs) {
			g.c.linef(depthTwo, resolveCaseFormat, i)
		}
	}
}

// resolveBody sets each resolved slot, then walks each field holding a class to resolve.
func (g *gen) resolveBody(c class, snapshot bool) {
	g.walking, g.walkSnap = c, snapshot
	for _, r := range g.slots[c.key()] {
		g.resolveSlot(r, g.findFor(r.target))
	}
	fields, fns := c.shape()
	for _, fn := range fns {
		g.walkResult(c, fn)
	}
	for _, f := range fields {
		m, err := g.member(f.Name)
		g.fail(err)
		if !g.holdsWalk(f.Type) && !g.elemsChecked(f.Type, c) {
			continue
		}
		key := quote(wireName(f))
		if f.Inline {
			key = ""
		}
		g.walkValue(depthTwo, f.Type, f.Optional, g.walkRead(f.Name, m, f.Type, g.optField(f)), key)
	}
}

// walkResult checks the ref keys of the maps a stored fn's result holds (CODEGEN.md §5.8, DECISIONS 312), and a union result's keys (DECISIONS 387), on its `$name` path, or each cell of a lookup's table on its domain keys' path.
func (g *gen) walkResult(c class, fn *ir.ExportFn) {
	t, optional := resultType(fn.Result)
	if fn.Kind == ir.FnTranslated || !g.keyChecked(fn.Result, c) && !g.elemsChecked(t, c) {
		return
	}
	m, err := g.member(fn.Name)
	g.fail(err)
	if fn.Kind != ir.FnLookup {
		g.walkValue(depthTwo, t, optional, g.walkRead(fn.Name, m, t, optFn(fn)), quote(dollar+fn.Name))
		return
	}
	doms := g.domains(fn)
	paths := cellPaths(fn.Name, doms)
	for i, p := range paths {
		paths[i] = quote(p)
	}
	g.c.linef(depthTwo, countForFormat, cellLoopVar, cellLoopVar, cellCount(doms), cellLoopVar)
	g.c.linef(depthTwo+1, cellsArrayFormat, strings.Join(paths, listSep))
	g.walkValue(depthTwo+1, t, optional, fmt.Sprintf(indexFormat, xPrefix+m, cellLoopVar), cellsKey)
	g.c.linef(depthTwo, closeBrace)
}

// findFor is the call opening a lookup of the key in target's rows: in the snapshot or in the holder's own container.
func (g *gen) findFor(target *ir.Value) string {
	if !g.walkSnap {
		return findPrefix
	}
	m, err := g.member(target.Name)
	g.fail(err)
	return ctxPrefix + m + rowsFind
}

// wireName is the key path a load error names for a field: its wire path, else its name.
func wireName(f *ir.Field) string {
	if len(f.WirePath) == 0 {
		return f.Name
	}
	return strings.Join(f.WirePath, qnameSep)
}

// resolveSlot points a slot at its entries, a list's one by one, through a present optional.
func (g *gen) resolveSlot(r resolved, find string) {
	key, ref, depth, wire := xPrefix+r.read, xPrefix+r.ref, depthTwo, quote(r.wire)
	if r.cells > 0 {
		quoted := make([]string, len(r.paths))
		for i, p := range r.paths {
			quoted[i] = quote(p)
		}
		g.c.linef(depth, countForFormat, cellLoopVar, cellLoopVar, r.cells, cellLoopVar)
		key, ref, depth, wire = fmt.Sprintf(indexFormat, key, cellLoopVar), fmt.Sprintf(indexFormat, ref, cellLoopVar), depth+1, cellsKey
		g.c.linef(depth, cellsArrayFormat, strings.Join(quoted, listSep))
	}
	text := g.refText(r.slot.target())
	switch {
	case r.list && r.optional:
		g.c.linef(depth, ifOpenFormat, key)
		g.c.linef(depth+1, emplaceFormat, refsVar, ref, "")
		g.resolveList(depth+1, fmt.Sprintf(derefFormat, key), refsVar, find, r)
		g.c.linef(depth, closeBrace)
	case r.list:
		g.resolveList(depth, key, ref, find, r)
	case r.optional:
		g.c.linef(depth, resolveOptionalFormat, key, ref, find, derefStar+key, wire, fmt.Sprintf(text, derefStar+key))
	default:
		g.c.linef(depth, resolveFormat, ref, find, key, wire, fmt.Sprintf(text, key))
	}
	if r.cells > 0 {
		g.c.linef(depthTwo, closeBrace)
	}
}

// The text of a resolve of each key of a list into its refs, of a record value, and of the rows of a loaded value (CODEGEN.md §5.8, §5.9, §5.11).
var (
	//go:embed text/resolve_list.txt
	resolveListText string
	//go:embed text/resolve_value.txt
	resolveValueText string
	//go:embed text/resolve_rows.txt
	resolveRowsText string
)

// resolveList resolves each key of keys into refs, a missing one named with its index (after
// its cell's key path in a lookup table).
func (g *gen) resolveList(depth int, keys, refs, find string, r resolved) {
	wire, text := quote(r.wire), g.refText(r.slot.target())
	if r.cells > 0 {
		wire = cellsKey
	}
	k := fmt.Sprintf(indexFormat, keys, indexLocal)
	g.c.textf(depth, resolveListText, indexLocal, keys, find, k, elemKey(wire, indexLocal), fmt.Sprintf(text, k), refs)
}

// keyText is the format turning a key of type t into the text of a load error.
func (g *gen) keyText(k *ir.TypeRef) string {
	t := k
	if k != nil {
		_, open := g.openIDRef(ir.RefLeaf(*k))
		if _, held := g.idEnum(ir.RefLeaf(*k)); held || open {
			return wireTextFormat // a chain of refs ending in a table held as its id enum or an opened coded id (CODEGEN.md §5.3, §5.9)
		}
		base := keyBase(*k)
		t = &base
	}
	switch {
	case t == nil || t.Kind == types.String || t.Kind == types.LitUnion:
		return stringOfFormat
	case ir.NumericMapKey(*t) && t.Kind == types.Enum:
		return fmt.Sprintf(castKeyFormat, keyPlaceholder)
	case t.Kind == types.Enum:
		return wireTextFormat
	default:
		return toStringFormat
	}
}

// wireTextFormat is the format turning an enum, or a table id enum, into the text of its wire.
var wireTextFormat = fmt.Sprintf(stringOfFormat, fmt.Sprintf(helperFormat, ir.CppToWire, keyPlaceholder))

// holdsWalk reports a type holding, by value, a class to resolve.
func (g *gen) holdsWalk(t ir.TypeRef) bool {
	switch {
	case t.Kind == types.Record, t.Kind == types.Variant:
		return g.needsWalk(t.Named)
	case t.Kind == types.Map && g.keyTarget(t, g.walking) != nil:
		return true
	case (t.Kind == types.List || t.Kind == types.Table || t.Kind == types.Map || t.Kind == types.Optional) && t.Elem != nil:
		return g.holdsWalk(*t.Elem)
	default:
		return false
	}
}

// walkValue resolves the classes a value of type t holds (directly, through an optional, or
// through the elements of a list or keyed list), with its key on the decoder's path.
func (g *gen) walkValue(depth int, t ir.TypeRef, optional bool, expr, key string) {
	switch {
	case optional:
		g.c.linef(depth, ifOpenFormat, expr)
		g.walkValue(depth+1, t, false, fmt.Sprintf(derefFormat, expr), key)
		g.c.linef(depth, closeBrace)
	case t.Kind == types.Optional && t.Elem != nil: // an optional element or map value (DECISIONS 385)
		g.walkValue(depth, *t.Elem, true, expr, key)
	case t.Kind == types.Table:
		g.walkTable(depth, t, expr, key)
	case t.Kind == types.Map:
		g.walkMap(depth, t, expr, key)
	case t.Kind == types.List:
		n := fmt.Sprintf(indexVarFormat, depth)
		elem, loop := fmt.Sprintf(indexFormat, expr, n), forFormat
		if t.KeyedBy != nil {
			elem, loop = fmt.Sprintf(keyedElemFormat, g.storage(*t.Elem), expr, n), lenLoopFormat
		}
		g.c.linef(depth, loop, n, n, expr, n)
		g.walkValue(depth+1, *t.Elem, false, elem, elemKey(key, n))
		g.c.linef(depth, closeBrace)
	case ir.UnionRef(t) != nil || t.Kind == types.Ref: // a key no slot resolves, reached by elemsChecked only (DECISIONS 387)
		if target := g.leafTarget(t, g.walking); target != nil {
			g.leafCheck(depth, t, target, expr, key)
		}
	case key == "":
		g.c.linef(depth, walkFormat, expr)
	default:
		g.c.linef(depth, pushFormat, key)
		g.c.linef(depth, walkFormat, expr)
		g.c.linef(depth, popLine)
	}
}

// resolveRows resolves a loaded value holding refs, rows[i] or value on the decoder's path.
func (g *gen) resolveRows(depth int, v *ir.Value, holder, ctx, fail string) {
	if v.Type.Kind == types.Record {
		g.c.textf(depth, resolveValueText, ir.CppResolve, holder, ctx, fail)
		return
	}
	g.c.textf(depth, resolveRowsText, indexLocal, holder, elemKey(quote(rowsKey), indexLocal), ir.CppResolve, g.storage(*v.Type.Elem), ctx, fail)
}

// rootWalks reports a value whose root class holds a ref to resolve.
func (g *gen) rootWalks(v *ir.Value, walks []class) bool {
	root := v.Type
	if root.Kind != types.Record {
		root = *root.Elem
	}
	for _, c := range walks {
		if c.key() == any(root.Named) {
			return true
		}
	}
	return false
}
