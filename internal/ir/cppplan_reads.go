package ir

import "slices"

// cppReads are the classes data emit e of p reads (CODEGEN.md §7.2: a Read<T> per class the package reads): the walk ForeignUses makes from the selected values, this package's classes kept as well; none in another mode.
func cppReads(p *Package, e *Emit) map[any]bool {
	if e.Mode != ModeData {
		return nil
	}
	w := newForeignWalk(p.Name, &ForeignUse{variantOf: map[*Case]*Variant{}})
	for _, r := range foreignRoots(p, e) {
		if r.read {
			w.root(r)
		}
	}
	return w.seen
}

// Reads reports a class of this package that the data emit reads, which therefore has a Read<T> (CODEGEN.md §7.2).
func (pl *CppNamePlan) Reads(class any) bool { return pl.reads[class] }

// readOwn are this package's classes the data emit reads, in declaration order.
func (pl *CppNamePlan) readOwn() []any {
	return slices.DeleteFunc(pl.classes(), func(c any) bool { return !pl.reads[c] })
}
