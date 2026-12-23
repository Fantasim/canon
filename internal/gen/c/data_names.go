package cgen

import (
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
)

// met are the static names of g's source that a plan holds: its own, or that of a package whose header it includes, directly or not (CODEGEN.md §3.5 CN-08, DECISIONS 781 (6)).
func (g *gen) met() []string {
	if len(g.statics) == 0 {
		return nil
	}
	out := heldOf(g.pl, g.p, g.statics)
	seen := map[string]bool{g.p.Name: true}
	var walk func(refs []*ir.PackageRef)
	walk = func(refs []*ir.PackageRef) {
		for _, ref := range refs {
			if seen[ref.Name] || ref.Package == nil {
				continue
			}
			seen[ref.Name] = true
			for _, e := range ref.Emits {
				if e.Target == ir.TargetC {
					out = append(out, heldOf(ir.PlanCNames(ref.Package, e), ref.Package, g.statics)...)
				}
			}
			walk(ref.Package.Imports) // one of its header's includes, or of none: a name more to leave alone
		}
	}
	walk(slices.DeleteFunc(slices.Clone(g.p.Imports), func(ref *ir.PackageRef) bool { return !g.includes[ref.Name] }))
	return out
}

// heldOf are those of names that pl, the C plan of an emit of p, holds, or that the defines header of p writes, whether or not stage E takes the define.
func heldOf(pl *ir.CNamePlan, p *ir.Package, names []string) []string {
	defines := map[string]bool{}
	for _, d := range ir.CppDefineLines(p) {
		defines[d.Name] = true
	}
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return !pl.Holds(name) && !defines[name] })
}
