package check

import (
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// filesMethod judges `{m}` naming a method of elem, recorded in Uses (GRAMMAR.md §8.4).
func (c *checker) filesMethod(env *env, x syntax.Expr, elem types.Type) bool {
	id, isIdent := x.(*syntax.IdentExpr)
	if !isIdent {
		return false
	}
	m := c.templateMethod(elem, id.Name)
	if m == nil {
		return false
	}
	c.info.Uses[id] = m
	if c.info.Broken[m] {
		return true // its own finding already fails the check
	}
	if b := c.methodVerdict(env.span(id), m); b != nil {
		c.report(env, b)
	}
	return true
}

// templateMethod is the method of elem's record a template name names, when no field has it.
func (c *checker) templateMethod(elem types.Type, name string) *object {
	if name == idMember || len(pathFields([]types.Type{elem}, name, fieldSets)) > 0 {
		return nil
	}
	return c.elemMethods(unwrapOptional(elem))[name]
}

// elemMethods are the methods of t's record by name; a `@files` element is a record (E3013).
func (c *checker) elemMethods(t types.Type) map[string]*object {
	r, isRecord := t.Base().(*types.RecordType)
	if !isRecord || c.bodyOf(r) == nil {
		return nil
	}
	return c.bodyOf(r).methods
}

// methodVerdict is m's E1119 at span: filesParams, filesResult, then filesRead; nil when a
// template may name it.
func (c *checker) methodVerdict(span source.Span, m *object) *diag.Builder {
	ft, isFn := m.typ.(*types.FuncType)
	switch {
	case !isFn || holdsError(ft.Result):
		return nil
	case len(ft.Params) > 0:
		return diag.E1119.AtFilesParams(span, m.name)
	case !placeable(ft.Result):
		return diag.E1119.AtFilesResult(span, m.name, ft.Result)
	}
	if at, found := c.placeReads(m, map[*object]bool{}); found {
		return diag.E1119.AtFilesRead(span, m.name, at, at)
	}
	return nil
}

// placeable reports a type API.md N2 writes in a path: an enum, a ref, a variant or one of its
// cases, an integer, a Bool, a String or a string-literal union, aliases and refinements
// followed; never an optional.
func placeable(t types.Type) bool {
	switch t.Base().Kind() {
	case types.Enum, types.Ref, types.Variant, types.Case, types.Int, types.Bool, types.String, types.LitUnion:
		return true
	default:
		return false
	}
}

// segmentPlaceable is placeable for a field segment: an optional of one, or a dependent type
// each of whose branches but Never (it holds no value) is one, each type function read once.
func segmentPlaceable(t types.Type, seen map[*types.TypeFunc]bool) bool {
	t = unwrapOptional(t)
	fn := typeFunc(t)
	if fn == nil {
		return holdsError(t) || placeable(t)
	}
	if seen[fn] {
		return true
	}
	seen[fn] = true
	for _, r := range branchResults(fn) {
		if r != nil && unwrapOptional(r).Base().Kind() != types.Never && !segmentPlaceable(r, seen) {
			return false
		}
	}
	return true
}

// readWalk looks for the first read of a method's body outside its entry, in source order.
type readWalk struct {
	c     *checker
	file  *syntax.File
	seen  map[*object]bool // the methods entered, each once
	named map[any]bool     // the named types and type functions walked for their predicates, once
	at    source.Span
	found bool
}

// placeReads is the first read beyond the entry of m and its callees (GRAMMAR.md §8.4).
func (c *checker) placeReads(m *object, seen map[*object]bool) (source.Span, bool) {
	d, isFn := m.decl.(*syntax.FnDecl)
	if seen[m] || !isFn || d.Body == nil {
		return source.Span{}, false
	}
	seen[m] = true
	w := &readWalk{c: c, file: m.file, seen: seen, named: map[any]bool{}}
	for _, p := range d.Params {
		syntax.Inspect(p.Type, w.visit)
	}
	syntax.Inspect(d.Result, w.visit)
	syntax.Inspect(d.Body, w.visit)
	return w.at, w.found
}

// visit judges each written type by its predicates and each expression: an implicit
// dereference is refused, and so is an entry value converted to a ref unless an entry is named
// there (its key is written, none of its value read).
func (w *readWalk) visit(n syntax.Node) bool {
	if st, isType := n.(syntax.Type); isType && !w.found {
		w.typeReads(w.c.info.TypeExprs[st], w.file)
		return false
	}
	x, isExpr := n.(syntax.Expr)
	if w.found || !isExpr {
		return !w.found
	}
	conv := w.c.info.Conv[x]
	if convHolds(conv, ConvDeref) || convHolds(conv, ConvEntryToRef) && !w.c.entryName(x) {
		w.refuse(x)
		return false
	}
	if convHolds(conv, ConvEntryToRef) {
		return false
	}
	switch x := x.(type) {
	case *syntax.TypedLit, *syntax.BraceLit, *syntax.ListLit, *syntax.ListComp:
		w.typeReads(w.c.info.Types[x], w.file) // TYPES.md §6.2: a literal's fields and elements are stored
	case *syntax.LoadExpr:
		w.refuse(x)
	case *syntax.IdentExpr:
		w.identRead(x)
	case *syntax.SelectorExpr:
		w.selectorRead(x)
	}
	return !w.found
}

func (w *readWalk) refuse(n syntax.Node) {
	w.at, w.found = w.file.Span(n), true
}

// enter walks the body of a user method x calls.
func (w *readWalk) enter(m *object) {
	if at, found := w.c.placeReads(m, w.seen); found {
		w.at, w.found = at, true
	}
}

// identRead refuses a let, a function and an entry's value; a method is entered.
func (w *readWalk) identRead(x *syntax.IdentExpr) {
	o, _ := w.c.info.Uses[x].(*object)
	if o == nil {
		return
	}
	switch {
	case o.kind == ObjMethod:
		w.enter(o)
	case w.valueRead(x, o):
		w.refuse(x)
	}
}

// selectorRead refuses a read through a ref, the built-in `id` or `retired`, and a name of a
// let, a function or an entry's value; a user method is entered on any receiver.
func (w *readWalk) selectorRead(x *syntax.SelectorExpr) {
	if sel := w.c.info.Selections[x]; sel != nil {
		if sel.Deref || sel.Kind == SelBuiltinMember && (x.Name.Name == idMember || x.Name.Name == retiredMember) {
			w.refuse(x)
			return
		}
		if m, isUser := sel.Obj.(*object); isUser && sel.Kind == SelMethod && m.kind == ObjMethod {
			w.enter(m)
			return
		}
	}
	if o, _ := w.c.info.NameUses[x.Name].(*object); o != nil && w.valueRead(x, o) {
		w.refuse(x)
	}
}

// valueRead reports x, naming o, a read of a let, a function or an entry's value; an entry
// typed as a ref writes its key.
func (w *readWalk) valueRead(x syntax.Expr, o *object) bool {
	switch o.kind {
	case ObjLet, ObjFn:
		return true
	case ObjEntry:
		t := w.c.info.Types[x]
		return t == nil || unwrapOptional(t).Base().Kind() != types.Ref
	default:
		return false
	}
}

// convHolds reports a conversion of kind k in cv, its elements' and keys' included.
func convHolds(cv *Conversion, k ConvKind) bool {
	if cv == nil {
		return false
	}
	return cv.Kind == k || convHolds(cv.Inner, k) || convHolds(cv.Key, k)
}

// entryName reports x an entry named where a ref is expected: an identifier, or a selector path
// with no call, index or operator, whose last name is an entry.
func (c *checker) entryName(x syntax.Expr) bool {
	switch e := syntax.Unparen(x).(type) {
	case *syntax.IdentExpr:
		return isEntryObj(c.info.Uses[e])
	case *syntax.SelectorExpr:
		return isEntryObj(c.info.NameUses[e.Name]) && namePathOnly(e)
	}
	return false
}

func isEntryObj(o Object) bool {
	return o != nil && o.Kind() == ObjEntry
}

// namePathOnly reports x made of identifiers and plain selectors alone.
func namePathOnly(x syntax.Expr) bool {
	switch e := syntax.Unparen(x).(type) {
	case *syntax.IdentExpr:
		return true
	case *syntax.SelectorExpr:
		return !e.Optional && namePathOnly(e.X)
	}
	return false
}
