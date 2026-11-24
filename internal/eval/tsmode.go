package eval

import (
	"cmp"
	"math"
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval/std"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// translated reports fn translated, read from its signature as ir reads it, a method's when method is set (SPEC §9.4, DECISIONS 529).
func translated(fn check.Object, method bool) bool {
	ft, ok := fn.Type().(*types.FuncType)
	return ok && !types.FnStored(ft, method)
}

// tsEntry checks each integer read of self and of structured parameters is safe, E8303 (DECISIONS 524).
// The arguments follow in storeArgs.
func (r *run) tsEntry(fr *frame, d *syntax.FnDecl, args []value.Value) bool {
	saved := r.fr
	r.fr = fr
	r.ev.depth++
	r.bindStructured(d, args)
	ok := r.tsReads(d, args)
	r.fr = saved
	r.ev.depth--
	return ok
}

// bindStructured binds each structured parameter to its argument before the reads of it: storing
// a record, a variant or none checks nothing (walk), so the value is the one params binds again.
func (r *run) bindStructured(d *syntax.FnDecl, args []value.Value) {
	for i, p := range d.Params {
		if obj := r.ev.info.Defs[p.Name]; obj != nil && args[i] != nil && structured(obj.Type()) {
			r.fr.set(obj, args[i])
		}
	}
}

// tsReads reads each path d's body reads once, on entry, paying there what it costs, checked as tsEntryRead says; the body reuses
// it for free. A structured parameter given no argument is left to the body, which no vector
// reaches: record keeps no call with a nil argument, a translated call passes all.
func (r *run) tsReads(d *syntax.FnDecl, args []value.Value) bool {
	r.fr.reads = map[syntax.Expr]entryRead{}
	for _, p := range r.ev.readsOf(d) {
		if p.root > 0 && args[p.root-1] == nil {
			continue
		}
		read, ok := r.readEntry(p.x)
		if !ok {
			return false
		}
		r.fr.reads[p.x] = read
		if !read.none && !r.tsEntryRead(p, read.v) {
			return false
		}
	}
	return true
}

// entryRead is a path read on entry: its value, or none; unreached when only a narrowed use reads it
// and this value gives it nothing.
type entryRead struct {
	v         value.Value
	none      bool
	unreached bool
}

// readEntry reads path x, its receiver first, each node paying its step as a native read does (DECISIONS 524).
// A none through `?.` goes on link by link, as native does; a link only a narrowed use takes stops there.
func (r *run) readEntry(x syntax.Expr) (entryRead, bool) {
	if rx := receiverOf(x); rx != nil {
		pre, ok := r.readEntry(rx)
		if !ok || pre.unreached {
			return pre, ok
		}
		if !pre.none && r.pastFact(pre.v, rx, optionalLink(x)) {
			return entryRead{none: true, unreached: true}, true
		}
		r.fr.reads[rx] = pre
	}
	v := r.node(x, nil)
	read := entryRead{v: v, none: r.chainNone}
	r.chainNone = false
	return read, !r.failed && (v != nil || read.none)
}

// receiverOf is the path x selects a field of or calls a method on; nil for a root.
func receiverOf(x syntax.Expr) syntax.Expr {
	switch n := x.(type) {
	case *syntax.SelectorExpr:
		return syntax.Unparen(n.X)
	case *syntax.CallExpr:
		if f, ok := n.Fun.(*syntax.SelectorExpr); ok {
			return syntax.Unparen(f.X)
		}
	}
	return nil
}

// optionalLink reports a `?.` link, which meets none itself; a `.` link past none is a narrowed use.
func optionalLink(x syntax.Expr) bool {
	switch n := x.(type) {
	case *syntax.SelectorExpr:
		return n.Optional
	case *syntax.CallExpr:
		f, ok := n.Fun.(*syntax.SelectorExpr)
		return ok && f.Optional
	}
	return false
}

// pastFact reports a link past v that native code takes only under a fact v does not satisfy: a
// `.` link past none, or a case other than the one the checker narrowed rx to.
func (r *run) pastFact(v value.Value, rx syntax.Expr, optional bool) bool {
	if isNone(v) {
		return !optional
	}
	want, narrowed := r.typeOf(rx).Base().(*types.CaseType)
	rec, isRec := v.(*value.Record)
	if !narrowed || !isRec {
		return false
	}
	got, isCase := rec.T.Base().(*types.CaseType)
	return isCase && got.Index != want.Index
}

// tsRead is v, an integer crossing TS-mode code: E8303 unless it is safe (CONFORMANCE.md §4).
func (r *run) tsRead(v value.Value) value.Value {
	if unsafeInt(v) {
		r.tsFail()
		return nil
	}
	return v
}

// tsFail stops the vector with E8303, unless an error came first.
func (r *run) tsFail() {
	if s := r.ev.vec; s != nil && s.first == "" && s.limit == NoLimit {
		s.first = diag.E8303.Def().Code
	}
	r.ev.exhausted, r.failed = true, true
}

// unsafeInt reports an Int or Duration outside ±(2^53 − 1), or a list holding one (DECISIONS 526).
func unsafeInt(v value.Value) bool {
	if l, isList := v.(*value.List); isList {
		return slices.ContainsFunc(l.Elems, unsafeInt)
	}
	n, ok := intLike(v)
	return ok && (n > maxSafeInt || n < -maxSafeInt)
}

// intLike is the int64 an Int or a Duration (in milliseconds) holds.
func intLike(v value.Value) (int64, bool) {
	switch x := v.(type) {
	case *value.Int:
		return x.V, true
	case *value.Dur:
		return x.Ms, true
	}
	return 0, false
}

// overflows reports Int or Duration `a op b` beyond int64: E8303, not E4101, in TS mode (CONFORMANCE.md §4).
func overflows(op std.Op, a, b value.Value) bool {
	x, okA := intLike(a)
	y, okB := intLike(b)
	if !okA || !okB {
		return false
	}
	switch op {
	case std.OpAdd:
		s := x + y
		return (x^s)&(y^s) < 0
	case std.OpSub:
		d := x - y
		return (x^y)&(x^d) < 0
	case std.OpMul:
		p := x * y
		return x != 0 && (p/x != y || x == -1 && y == math.MinInt64)
	default:
	}
	return false
}

// entryPath is a maximal path a body reads on entry, its root (0 for self, i+1 for parameter i), and
// whether only its presence is read: an operand of `== none` or `!= none`.
type entryPath struct {
	x        syntax.Expr
	root     int
	presence bool
}

// readsOf is each maximal path d's body reads, self's then each structured parameter's, in source order (CONFORMANCE.md §2.3).
func (e *Evaluator) readsOf(d *syntax.FnDecl) []entryPath {
	if ps, ok := e.entryReads[d]; ok {
		return ps
	}
	roots := e.structuredParams(d)
	var ps []entryPath
	presence := map[syntax.Expr]bool{}
	if d.Body != nil {
		syntax.Inspect(d.Body, func(n syntax.Node) bool {
			x, isExpr := n.(syntax.Expr)
			if !isExpr {
				return true
			}
			markPresence(x, presence)
			root, isPath := e.pathRoot(x, roots)
			if isPath {
				ps = append(ps, entryPath{x: syntax.Unparen(x), root: root, presence: presence[syntax.Unparen(x)]})
			}
			return !isPath
		})
	}
	// Self's first, then each parameter's: it shows only when a method read fails other than E8303.
	slices.SortStableFunc(ps, func(a, b entryPath) int { return cmp.Compare(a.root, b.root) })
	e.entryReads[d] = ps
	return ps
}

// structuredParams is each structured parameter of d and its root, i+1 for parameter i.
func (e *Evaluator) structuredParams(d *syntax.FnDecl) map[check.Object]int {
	roots := map[check.Object]int{}
	for i, p := range d.Params {
		if obj := e.info.Defs[p.Name]; obj != nil && structured(obj.Type()) {
			roots[obj] = i + 1
		}
	}
	return roots
}

// structured reports a record (an applied one too), an optional record or a variant, read through
// its paths (DECISIONS 524); also a case type and `V?`, which the IR refuses (E9006 param).
func structured(t types.Type) bool {
	if o, ok := t.Base().(*types.OptionalType); ok {
		t = o.Elem
	}
	switch t.Base().(type) {
	case *types.RecordType, *types.AppliedRecord, *types.VariantType, *types.CaseType:
		return true
	}
	return false
}

// pathRoot is the root of x, a path of self or a structured parameter read on entry (CONFORMANCE.md §2.2).
func (e *Evaluator) pathRoot(x syntax.Expr, roots map[check.Object]int) (int, bool) {
	switch n := syntax.Unparen(x).(type) {
	case *syntax.SelfExpr:
		return 0, true
	case *syntax.IdentExpr:
		obj := e.info.Uses[n]
		root, isParam := roots[obj]
		return root, isParam || obj != nil && obj.Kind() == check.ObjField
	case *syntax.SelectorExpr:
		sel := e.info.Selections[n]
		if sel == nil || sel.Kind != check.SelField || sel.Deref || n.X == nil {
			return 0, false
		}
		return e.pathRoot(n.X, roots)
	case *syntax.CallExpr:
		return e.methodRoot(n, roots)
	}
	return 0, false
}

// methodRoot is the root of a call of a parameterless method on self or on a path.
func (e *Evaluator) methodRoot(n *syntax.CallExpr, roots map[check.Object]int) (int, bool) {
	callee := e.info.Calls[n]
	if len(n.Args) != 0 || callee == nil || callee.Kind != check.CalleeMethod || callee.Obj == nil {
		return 0, false
	}
	if ft, ok := callee.Obj.Type().(*types.FuncType); !ok || len(ft.Params) != 0 {
		return 0, false
	}
	switch f := n.Fun.(type) {
	case *syntax.IdentExpr:
		return 0, true
	case *syntax.SelectorExpr:
		sel := e.info.Selections[f]
		if f.X == nil || sel != nil && sel.Deref {
			return 0, false
		}
		return e.pathRoot(f.X, roots)
	}
	return 0, false
}
