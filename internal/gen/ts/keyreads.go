package tsgen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// keyHelpers writes, before the fn bodies that call them, the private helper of each distinct key read of the translated fns: one per value, path and form (CODEGEN.md §5.10; DECISIONS 531 (D-KEYREAD)).
func (g *gen) keyHelpers() {
	for _, k := range ir.KeyHelpers(g.p) {
		g.keyHelper(k)
	}
}

// keyHelper is `function keyAt_<value>(k: K): T`: the element at k, E4002 through canonKeyNotFound when none, then the fields of the path; keyGet_ gives null for an absent key or step; keyHas_ tells whether the key is there.
func (g *gen) keyHelper(k *ir.KeyRead) {
	name := ir.KeyHelperName(k)
	defer g.enter(name)()
	g.declare(name, k.Value.Name)
	if g.keyUnsupported(k) {
		g.failf(errUnsupported, unsupportedKeyRead, g.at)
		return
	}
	src := escape(effective(k.Value.TS, k.Value.Name))
	kt, cast := g.pureType(k.Key.Type()), ""
	if ck := g.collectionKey(k.Value); ck != kt {
		cast = fmt.Sprintf(keyCastFormat, ck)
	}
	g.add(fmt.Sprintf(keyFnFormat, name, kt, g.pureType(k.T), g.keyBody(k, src, cast)))
}

// keyBody is the statements of a key helper's body: a map is read through get (undefined when absent) and has, a table or keyed list through find (null).
func (g *gen) keyBody(k *ir.KeyRead, src, cast string) string {
	mapped := k.Value.Type.Kind == types.Map || k.Value.Type.Kind == types.DepMap
	find, miss := fmt.Sprintf(keyFindFormat, src, cast), tsNull
	if mapped {
		find, miss = fmt.Sprintf(keyGetFormat, src), tsUndefined
	}
	steps, chained := g.keySteps(k.Path)
	switch {
	case k.Form == ir.KeyHas && mapped:
		return fmt.Sprintf(keyReturnFormat, fmt.Sprintf(keyHasFormat, src))
	case k.Form == ir.KeyHas:
		return fmt.Sprintf(keyReturnFormat, find+notNullOp)
	case k.Form == ir.KeyGet:
		read := keyElem + steps
		if chained {
			read += coalesceOp + tsNull
		}
		return fmt.Sprintf(keyBindFormat, find) + fmt.Sprintf(keyReturnFormat, fmt.Sprintf(keyMissFormat, miss, read))
	}
	guard := fmt.Sprintf(keyGuardFormat, miss, g.helper(canonKeyNotFoundName))
	return fmt.Sprintf(keyBindFormat, find) + guard + fmt.Sprintf(keyReturnFormat, keyElem+steps)
}

// keySteps are the property reads of a path from the element: `?.` after an optional field, whose absence makes the whole read undefined (chained).
func (g *gen) keySteps(path []*ir.Field) (steps string, chained bool) {
	var b strings.Builder
	optional := false
	for _, f := range path {
		if optional {
			b.WriteString(optChain + fieldProp(f))
			chained = true
		} else {
			b.WriteString(dot + fieldProp(f))
		}
		optional = f.Optional
	}
	return b.String(), chained
}

// collectionKey is the key type of a value's own declaration: a table's id type, a keyed list's key field, a map's key.
func (g *gen) collectionKey(v *ir.Value) string {
	switch {
	case v.Type.Kind == types.Table:
		return idName(g.tableElem(v))
	case v.Type.Kind == types.List && v.Type.KeyedBy != nil:
		key := g.keyField(v.Type, g.recordOf(g.elem(v.Type).Named))
		return g.tsType(key.Type, false)
	}
	if v.Type.Key == nil {
		g.failf(ErrMalformed, malformedNoKey, g.at)
		return tsUnknown
	}
	return g.keyType(*v.Type.Key, false)
}

// keyUnsupported reports a read this generator cannot write: a @ts(bigint) key or field on its path.
func (g *gen) keyUnsupported(k *ir.KeyRead) bool {
	if k.Value.Type.Kind == types.List && k.Value.Type.KeyedBy != nil {
		if g.keyField(k.Value.Type, g.recordOf(g.elem(k.Value.Type).Named)).BigInt {
			return true
		}
	}
	for _, f := range k.Path {
		if f.BigInt {
			return true
		}
	}
	return false
}
