package eval

import (
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// tsRep is how a TS-mode vector holds a frame's integers and Durations: natively, as numbers checked against ±(2^53 − 1), or as exact bigints (DECISIONS 540).
type tsRep uint8

// rootRep is the representation of a vector's root, the fn's own in TS mode (ADR-0027 §11.1).
func rootRep(ts bool, fn check.Object) tsRep {
	if !ts {
		return tsOff
	}
	return tsEdge(tsNumber, fn)
}

// tsEdge is how fn takes and returns its integers when code held as rep calls it: natively outside
// TS mode, as bigints for a fn with @ts(bigint), whatever its kind, else as numbers (DECISIONS 540).
func tsEdge(rep tsRep, fn check.Object) tsRep {
	switch {
	case rep == tsOff:
		return tsOff
	case bigintDecl(fn):
		return tsBigint
	}
	return tsNumber
}

// tsReturn is fr's result v as its caller takes it: E8303 when unsafe entering a number frame from another (DECISIONS 540).
func (r *run) tsReturn(fr *frame, v value.Value) value.Value {
	// A lookup's or precomputed result entering a bigint frame is not checked: under a ts emit an unsafe number cell or result is already E8101 `result`.
	if r.fr.ts == tsNumber && fr.ts != tsNumber {
		return r.tsRead(v)
	}
	return v
}

// tsArg is v, an argument a translated caller passes to fn: E8303 at its site, before the next argument, when it enters numbers unsafe (CONFORMANCE.md §2.3, §4).
func (r *run) tsArg(fn check.Object, v value.Value) value.Value {
	if v != nil && tsEdge(r.fr.ts, fn) == tsNumber {
		return r.tsRead(v)
	}
	return v
}

// tsEntryRead checks entry read v of p: a copy's number leaves, else v but a bigint frame's @ts(bigint) read (CONFORMANCE.md §2.6, §4).
func (r *run) tsEntryRead(p entryPath, v value.Value) bool {
	if rec, isRec := v.(*value.Record); isRec {
		if !p.presence && copiedType(rec.T) && unsafeHeld(rec) {
			r.tsFail()
			return false
		}
		return true
	}
	if r.fr.ts == tsBigint && bigintDecl(r.ev.leafObj(p.x)) {
		return true
	}
	return r.tsRead(v) != nil
}

// copiedType reports a record type a translated fn copies leaf by leaf, not a variant's case, read only as its kind.
func copiedType(t types.Type) bool {
	switch t.Base().(type) {
	case *types.RecordType, *types.AppliedRecord:
		return true
	}
	return false
}

// leafObj is the field or method path x ends on, nil for self.
func (e *Evaluator) leafObj(x syntax.Expr) check.Object {
	switch n := x.(type) {
	case *syntax.IdentExpr:
		return e.info.Uses[n]
	case *syntax.SelectorExpr:
		if s := e.info.Selections[n]; s != nil {
			return s.Obj
		}
	case *syntax.CallExpr:
		if c := e.info.Calls[n]; c != nil {
			return c.Obj
		}
	}
	return nil
}

// markPresence notes the operand of x, `e == none` or `e != none`: a record read there is its presence alone (CONFORMANCE.md §2.2).
func markPresence(x syntax.Expr, presence map[syntax.Expr]bool) {
	b, isBin := x.(*syntax.BinaryExpr)
	if !isBin || b.Op != syntax.TokEq && b.Op != syntax.TokNe {
		return
	}
	l, rt := syntax.Unparen(b.X), syntax.Unparen(b.Y)
	if _, none := rt.(*syntax.NoneLit); none {
		presence[l] = true
	}
	if _, none := l.(*syntax.NoneLit); none {
		presence[rt] = true
	}
}

// unsafeHeld reports a record v holding an integer past ±(2^53 − 1) in a field TypeScript holds as
// a number, its sub-records' fields included, each field under its own @ts(bigint) (DECISIONS 581).
func unsafeHeld(v value.Value) bool {
	rec, isRec := v.(*value.Record)
	if !isRec {
		return false
	}
	fields := fieldsOf(rec.T)
	for i, fv := range rec.Fields {
		if i < len(fields) && unsafeStored(fields[i], fv) {
			return true
		}
	}
	return false
}

// unsafeStored reports v, stored at field f by a bigint frame, past ±(2^53 − 1) where TypeScript
// holds it as a number: v itself unless f has @ts(bigint), a record by its own fields (DECISIONS 581).
func unsafeStored(f *types.Field, v value.Value) bool {
	if _, isRec := v.(*value.Record); isRec {
		return unsafeHeld(v)
	}
	return !bigintFlag(f.Annotations) && unsafeInt(v)
}

// bigintDecl reports @ts(bigint) on the declaration of obj, a fn or a field; false for nil (GRAMMAR.md §8.3).
func bigintDecl(obj check.Object) bool {
	if obj == nil {
		return false
	}
	switch d := obj.Decl().(type) {
	case *syntax.FnDecl:
		return bigintFlag(d.Annotations)
	case *syntax.FieldDecl:
		return bigintFlag(d.Annotations)
	}
	return false
}

// bigintFlag reports the positional flag `bigint` of an @ts annotation among anns (DECISIONS 278, 540).
func bigintFlag(anns []*syntax.Annotation) bool {
	for _, a := range anns {
		if a.Name == nil || a.Name.Name != syntax.AnnTS {
			continue
		}
		for _, x := range a.Args {
			if q, isName := x.Value.(*syntax.QualifiedName); isName && x.Name == nil && len(q.Parts) == 1 && q.Parts[0].Name == syntax.ArgBigint {
				return true
			}
		}
	}
	return false
}
