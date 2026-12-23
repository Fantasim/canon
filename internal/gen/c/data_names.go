package cgen

import (
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// met are the static names of g's source that a plan holds: its own, or that of a package whose header it includes, directly or not (CODEGEN.md §3.5 CN-08, DECISIONS 781 (6)).
func (g *gen) met() []string {
	if len(g.statics) == 0 {
		return nil
	}
	out := heldOf(g.p, g.e, g.statics)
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
					out = append(out, heldOf(ref.Package, e, g.statics)...)
				}
			}
			walk(ref.Package.Imports) // one of its header's includes, or of none: a name more to leave alone
		}
	}
	walk(slices.DeleteFunc(slices.Clone(g.p.Imports), func(ref *ir.PackageRef) bool { return !g.includes[ref.Name] }))
	return out
}

// heldOf are those of names the C plan of p's emit e holds: a define of p, whose name may start as it likes, and what a constant of that name, added to p, meets.
func heldOf(p *ir.Package, e *ir.Emit, names []string) []string {
	var out []string
	for _, d := range ir.CppDefineLines(p) {
		if slices.Contains(names, d.Name) {
			out = append(out, d.Name)
		}
	}
	view, asked := *p, slices.Clone(p.Consts)
	for _, name := range names {
		if word, ok := strings.CutPrefix(name, e.CPrefix+underscore); ok {
			asked = append(asked, &ir.Const{Name: qnameSep + name, C: ir.NameOptions{Name: word}}) // no Canon name
		}
	}
	if len(asked) == len(p.Consts) {
		return out
	}
	view.Consts = asked
	for _, pr := range ir.PlanCNames(&view, e).Problems() {
		if pr.Kind == ir.GoCollision && slices.Contains(names, pr.Name) {
			out = append(out, pr.Name)
		}
	}
	return out
}
