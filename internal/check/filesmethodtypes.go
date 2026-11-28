package check

import (
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// typeReads walks the `where` predicates a value stored at t runs (TYPES.md §7.4); a ref none.
func (w *readWalk) typeReads(t types.Type, file *syntax.File) {
	if t == nil || w.found || w.named[t] {
		return
	}
	switch x := t.(type) {
	case *types.Refined:
		w.predReads(x.Where, file)
		w.typeReads(x.Of, file)
	case *types.Alias:
		w.named[t] = true
		w.typeReads(x.Def, w.c.typeDeclFile(x.Decl, file))
	case *types.TypeAppType:
		w.funcReads(x.Fn, file)
	case *types.DepUnionType:
		w.funcReads(x.Fn, file)
	case *types.RecordType:
		w.named[t] = true
		w.fieldReads(x.Fields, objFile(w.c.typeObjects[x], file))
	case *types.AppliedRecord:
		w.typeReads(x.Rec, file)
	case *types.VariantType:
		w.named[t] = true
		w.caseReads(x.Cases, objFile(w.c.typeObjects[x], file))
	case *types.CaseType:
		w.typeReads(x.Variant, file)
	default:
		w.partReads(t, file)
	}
}

// partReads walks the parts a value of t holds: an optional's, a list's, a map's, a pair's.
func (w *readWalk) partReads(t types.Type, file *syntax.File) {
	if _, isRef := t.(*types.RefType); isRef {
		return
	}
	if _, isFn := t.(*types.FuncType); isFn {
		return
	}
	for _, p := range typeParts(t) {
		w.typeReads(p, file)
	}
}

// predReads walks a predicate written in file.
func (w *readWalk) predReads(p *types.Predicate, file *syntax.File) {
	if p == nil {
		return
	}
	at := w.file
	w.file = file
	syntax.Inspect(p.Expr, w.visit)
	w.file = at
}

// funcReads walks a type function's body and arms, once.
func (w *readWalk) funcReads(f *types.TypeFunc, file *syntax.File) {
	if f == nil || w.named[f] {
		return
	}
	w.named[f] = true
	file = w.c.typeDeclFile(f.Decl, file)
	w.typeReads(f.Body, file)
	for _, a := range f.Arms {
		w.typeReads(a.Result, file)
	}
}

func (w *readWalk) fieldReads(fields []*types.Field, file *syntax.File) {
	for _, f := range fields {
		w.typeReads(f.Type, file)
	}
}

func (w *readWalk) caseReads(cases []*types.CaseType, file *syntax.File) {
	for _, cs := range cases {
		w.fieldReads(cs.Fields, file)
	}
}

// typeDeclFile is the file declaring d, else at.
func (c *checker) typeDeclFile(d *syntax.TypeDecl, at *syntax.File) *syntax.File {
	if d == nil {
		return at
	}
	o, _ := c.info.Defs[d.Name].(*object)
	return objFile(o, at)
}

// objFile is o's file, else at.
func objFile(o *object, at *syntax.File) *syntax.File {
	if o == nil || o.file == nil {
		return at
	}
	return o.file
}
