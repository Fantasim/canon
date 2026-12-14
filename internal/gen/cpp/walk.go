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

// needsWalk reports a class a selected value holds that holds, itself or through the classes it holds, a resolved slot: a class no value holds is never read, so it has no Resolve (CODEGEN.md §5.9 R3, §7.6: Open reads, then sets the value's refs; ADR-0028 §6).
func (g *gen) needsWalk(key any) bool { return g.reachesSlot(key, map[any]bool{}) }

func (g *gen) reachesSlot(key any, seen map[any]bool) bool {
	c, ok := g.classNamed(key)
	if !ok || seen[key] || len(g.holders[key]) == 0 {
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

// wireName is the key path a load error names for a field: its wire path, else its name.
func wireName(f *ir.Field) string {
	if len(f.WirePath) == 0 {
		return f.Name
	}
	return strings.Join(f.WirePath, qnameSep)
}

// The text of a resolve of each key of a list into its refs, of a record value, and of the rows of a loaded value (CODEGEN.md §5.8, §5.9, §5.11).
var ()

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
