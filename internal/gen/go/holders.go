package gogen

import (
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// isData reports a data- or types-mode emit: classes decoded from JSON, table ids strings, refs keys unless a load resolves them (CODEGEN.md §2.2, §5.3, §5.13).
func (g *gen) isData() bool { return g.e.Mode == ir.ModeData || g.isTypes() }

// stringIDRef reports a table ref whose id is a string type, whatever this emit's mode: a table that is not coded of a package whose go emit is in data or types mode, or an opened coded id (CODEGEN.md §5.3, §5.8); never a closed coded id.
func (g *gen) stringIDRef(t ir.TypeRef) bool { return ir.IsTableRef(t.Ref) && !g.idRef(t) }

// idRef reports a table ref held as an id that enumerates its table's entries: a coded table's closed id in every mode (CODEGEN.md §5.3, DECISIONS 619), or any table of a package whose go emit is baked or embedded.
func (g *gen) idRef(t ir.TypeRef) bool {
	return ir.IsTableRef(t.Ref) && (t.Coded != nil && !g.openedID(t.Ref) || g.enumIDs(t.Ref.Pkg))
}

// openedID reports a ref into a coded table whose owner's go emit opens its let: a types emit naming it in `open`, this one or the imported package's (CODEGEN.md §5.3, DECISIONS 619).
func (g *gen) openedID(r *ir.RefTarget) bool {
	owner := g.e
	if r.Pkg != g.p.Name {
		owner = g.goEmitOf(r.Pkg)
	}
	return owner != nil && owner.Mode == ir.ModeTypes && slices.Contains(owner.Open, r.Value)
}

// isTypes reports a types-mode emit: public decoders of the source wire, no value (CODEGEN.md §5.13).
func (g *gen) isTypes() bool { return g.e.Mode == ir.ModeTypes }

// indexVariants maps each case with fields to its variant (WIRE.md §5.6, CODEGEN.md §5.5).
func (g *gen) indexVariants() {
	g.variantOf = map[*ir.Case]*ir.Variant{}
	for _, t := range g.p.Types {
		if v, ok := t.(*ir.Variant); ok {
			for _, c := range v.Cases {
				g.variantOf[c] = v
			}
		}
	}
	u := g.names.Foreign()
	for _, class := range u.Built() {
		if c, ok := class.(*ir.Case); ok && u.VariantOf(c) != nil {
			g.variantOf[c] = u.VariantOf(c)
		}
	}
}

// slotTarget is the value a resolved slot's ref points into, by the ref's own value name (CODEGEN.md §5.8).
func (g *gen) slotTarget(s *slot) *ir.Value {
	if s.Ref == nil || !s.Resolved {
		return nil
	}
	return g.byValue[s.Ref.Value].v
}

// typeWalks reports a type holding, by value, a class the plan resolves at load (CODEGEN.md §5.8).
func (g *gen) typeWalks(t ir.TypeRef) bool {
	switch {
	case t.Kind == types.Record, t.Kind == types.Variant:
		return g.names.NeedsWalk(t.Named)
	case (t.Kind == types.List || t.Kind == types.Table || t.Kind == types.Map || t.Kind == types.Optional) && t.Elem != nil:
		return g.typeWalks(*t.Elem)
	}
	return false
}

// valueWalks reports a type a resolver walks: one holding, by value, a class it resolves, or a map whose ref keys it checks (WIRE.md §5.8); the unions and optional refs of a field's top are walkChecked's.
func (g *gen) valueWalks(t ir.TypeRef) bool {
	switch {
	case t.Kind == types.Record, t.Kind == types.Variant:
		return g.names.NeedsWalk(t.Named)
	case t.Kind == types.Map && g.names.MapKeyTarget(t, g.walkClass) != nil:
		return true
	case (t.Kind == types.List || t.Kind == types.Table || t.Kind == types.Map || t.Kind == types.Optional) && t.Elem != nil:
		return g.valueWalks(*t.Elem)
	}
	return false
}
