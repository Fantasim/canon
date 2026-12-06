package ir

import (
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// readCtx is where a path is read: as a value, or left of `is` (a variant's case kind).
type readCtx uint8

// pendingRead is a read before its index is known: key orders it, its root (0 self, else the parameter's position from 1), then the indexes of its fields and cases in declaration order, a precomputed method after every field; field is the field it ends on (nil for a method or a root), at where it is first read, shown the dotted path a finding names, through the records a copy is inside.
type pendingRead struct {
	read    *Read
	key     []int
	elem    types.Type
	field   *types.Field
	at      syntax.Expr
	shown   string
	through []*types.RecordType
}

// readUse is a ReadRef waiting for its read's index.
type readUse struct {
	ref  *ReadRef
	read *pendingRead
}

// rootPath is a chain of `.f` and `?.f` from its root: self (0), a field named bare in a method (0), or a structured parameter (its position from 1); steps are the field names, bases the expression each is selected on (nil for a bare field).
type rootPath struct {
	root  int
	steps []string
	bases []syntax.Expr
}

// rootRead is e as a read of self or of a structured parameter: fields through records, optional records and cases, or a precomputed method of the root read like a field (CONFORMANCE.md §2.2, §2.3; DECISIONS 524 (D-STRUCTPARAM)); isRead is false for anything else.
func (t *translator) rootRead(e syntax.Expr, ctx readCtx) (PExpr, bool) {
	var pr *pendingRead
	switch x := e.(type) {
	case *syntax.IdentExpr, *syntax.SelectorExpr:
		rp, ok := t.pathOf(x)
		if !ok || len(rp.steps) == 0 && rp.root == 0 {
			return nil, false
		}
		pr = t.fieldRead(e, rp)
	case *syntax.CallExpr:
		root, site, ok := t.rootMethod(x)
		if !ok {
			return nil, false
		}
		pr = t.methodRead(root, site)
	default:
		return nil, false
	}
	if pr == nil {
		return nil, true
	}
	return t.use(e, pr, ctx), true
}

// pathOf is e as a chain rooted at self, a bare field or a structured parameter; false for any other chain (a ref dereferenced, a lambda's root, a local).
func (t *translator) pathOf(e syntax.Expr) (rootPath, bool) {
	var rp rootPath
	for {
		switch x := e.(type) {
		case *syntax.SelfExpr:
			return rp.reversed(0), t.site.recv != nil
		case *syntax.IdentExpr:
			return t.identRoot(x, rp)
		case *syntax.SelectorExpr:
			sel := t.s.info.Selections[x]
			if x.X == nil || x.Name == nil || sel == nil || sel.Kind != check.SelField || sel.Deref {
				return rp, false
			}
			e = syntax.Unparen(x.X)
			rp.steps, rp.bases = append(rp.steps, x.Name.Name), append(rp.bases, e)
		default:
			return rp, false
		}
	}
}

// identRoot ends a chain at a name: a field named bare in a method, read of self, or a structured parameter.
func (t *translator) identRoot(x *syntax.IdentExpr, rp rootPath) (rootPath, bool) {
	o := t.s.info.Uses[x]
	switch {
	case o == nil:
		return rp, false
	case o.Kind() == check.ObjField:
		rp.steps, rp.bases = append(rp.steps, x.Name), append(rp.bases, nil)
		return rp.reversed(0), t.site.recv != nil
	case o.Kind() == check.ObjParam:
		i := t.paramIndex(o)
		if i < 0 || !Structured(t.site.fn.Params[i].Type) {
			return rp, false
		}
		return rp.reversed(i + 1), true
	}
	return rp, false
}

// reversed is rp from its root, which it takes.
func (rp rootPath) reversed(root int) rootPath {
	slices.Reverse(rp.steps)
	slices.Reverse(rp.bases)
	rp.root = root
	return rp
}

// paramIndex is the position of the parameter o declares, -1 when it is none of the fn's.
func (t *translator) paramIndex(o check.Object) int {
	for i, p := range t.site.decl.Params {
		if p.Name != nil && t.s.info.Defs[p.Name] == o && i < len(t.site.fn.Params) && i < len(t.site.sig.Params) {
			return i
		}
	}
	return -1
}

// rootType is the type a path starts from: self's record or case, or the structured parameter's declared type.
func (t *translator) rootType(root int) types.Type {
	if root == 0 {
		return t.site.recv
	}
	return t.site.sig.Params[root-1]
}

// fieldRead resolves a path from its root's type: every step but the last holds a record, an optional record (the read is then optional) or a variant narrowed to one of its cases (the case is a step, and the read optional, present iff the case holds); nil when refused or broken.
func (t *translator) fieldRead(e syntax.Expr, rp rootPath) *pendingRead {
	pr := &pendingRead{read: &Read{Param: rp.root}, key: []int{rp.root}, shown: t.shownRoot(rp.root)}
	ty, optional := unwrapOptional(t.rootType(rp.root))
	var f *types.Field
	for i, name := range rp.steps {
		fields, ok := t.stepFields(pr, ty, rp.bases[i], rp.root == 0 && i == 0)
		if f = fieldNamed(fields, name); !ok || f == nil {
			t.refuse(e)
			return nil
		}
		pr.key, pr.read.Path = append(pr.key, f.Index), append(pr.read.Path, name)
		pr.shown += qnameSep + name
		var opt bool
		ty, opt = unwrapOptional(f.Type)
		optional = optional || opt
	}
	pr.elem, pr.read.Optional, pr.field = ty, optional || pr.read.Optional, f
	if f != nil && f.Input != nil {
		t.broken = true // E3313
		return nil
	}
	return pr
}

// stepFields are the fields a step selects from ty: a self receiver's own (a record's or a case's), a record's, or the case a variant is narrowed to at base, which pr then reads through as a step.
func (t *translator) stepFields(pr *pendingRead, ty types.Type, base syntax.Expr, receiver bool) ([]*types.Field, bool) {
	if receiver {
		return ownFields(ty), true
	}
	v, isVariant := ty.Base().(*types.VariantType)
	if !isVariant {
		return recordFields(ty), true
	}
	var c *types.CaseType
	if narrowed := t.s.info.Types[base]; base != nil && narrowed != nil {
		c, _ = narrowed.Base().(*types.CaseType)
	}
	if c == nil || c.Variant != v {
		return nil, false
	}
	pr.key, pr.read.Path, pr.read.Optional = append(pr.key, c.Index), append(pr.read.Path, c.Name), true
	return c.Fields, true
}

// shownRoot is how a finding names a path's root: self, or the parameter.
func (t *translator) shownRoot(root int) string {
	if root == 0 {
		return canonSelf
	}
	return t.site.fn.Params[root-1].Name
}

// FieldValue is the value of field name in the record or case value r, false when its type has no such field: what a baked generator writes for the field (CODEGEN.md §5.9).
func FieldValue(r *value.Record, name string) (value.Value, bool) {
	if r == nil || r.T == nil {
		return nil, false
	}
	i := slices.IndexFunc(ownFields(r.T), func(f *types.Field) bool { return f.Name == name })
	if i < 0 || i >= len(r.Fields) {
		return nil, false
	}
	return r.Fields[i], true
}

// ownFields are the fields of a record or case type, nil for any other.
func ownFields(ty types.Type) []*types.Field {
	switch x := ty.Base().(type) {
	case *types.CaseType:
		return x.Fields
	default:
		return recordFields(ty)
	}
}

// recordFields are the fields of a record type, nil for any other (a path goes through a case only where it is narrowed to it).
func recordFields(ty types.Type) []*types.Field {
	switch x := ty.Base().(type) {
	case *types.RecordType:
		return x.Fields
	case *types.AppliedRecord:
		return x.Rec.Fields
	}
	return nil
}

func fieldNamed(fields []*types.Field, name string) *types.Field {
	for _, f := range fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// rootMethod is the export method a call names on self (`m()`, `self.m()`) or on a structured record parameter (`p.m()`), when it is precomputed and takes no argument; any other call is not a read.
func (t *translator) rootMethod(x *syntax.CallExpr) (int, *fnSite, bool) {
	c := t.s.info.Calls[x]
	if c == nil || c.Kind != check.CalleeMethod || len(x.Args) != 0 {
		return 0, nil, false
	}
	root, ok := t.methodRoot(x)
	site := t.s.fnByObj[c.Obj]
	if !ok || site == nil || site.fn.Kind != FnPrecomputed || len(site.fn.Params) != 0 {
		return 0, nil, false
	}
	if recv, _ := unwrapOptional(t.rootType(root)); site.recv != recv.Base() {
		return 0, nil, false
	}
	return root, site, true
}

// methodRoot is the root a method call is made on: self for bare `m()` or `self.m()`, a structured parameter for `p.m()`.
func (t *translator) methodRoot(x *syntax.CallExpr) (int, bool) {
	if onSelf(x) {
		return 0, t.site.recv != nil
	}
	if f, isSel := x.Fun.(*syntax.SelectorExpr); isSel {
		if r, isName := syntax.Unparen(f.X).(*syntax.IdentExpr); isName {
			rp, ok := t.identRoot(r, rootPath{})
			return rp.root, ok && rp.root > 0 && len(rp.steps) == 0
		}
	}
	return 0, false
}

// onSelf reports a method call on self: bare `m()` in a body, or `self.m()`.
func onSelf(x *syntax.CallExpr) bool {
	switch f := x.Fun.(type) {
	case *syntax.IdentExpr:
		return true
	case *syntax.SelectorExpr:
		_, self := syntax.Unparen(f.X).(*syntax.SelfExpr)
		return self
	}
	return false
}

// methodRead is the read of a precomputed method of the root, keyed after every field; through an optional parameter it is optional.
func (t *translator) methodRead(root int, site *fnSite) *pendingRead {
	pr := &pendingRead{read: &Read{Path: []string{site.fn.Name}, Param: root}, elem: site.sig.Result}
	pr.shown = t.shownRoot(root) + qnameSep + site.fn.Name
	rt, optional := unwrapOptional(t.rootType(root))
	if o, ok := pr.elem.Base().(*types.OptionalType); ok {
		pr.elem, optional = o.Elem, true
	}
	pr.read.Optional = optional
	pr.key = []int{root, len(ownFields(rt)) + methodIndex(rt, site.fn.Name)}
	return pr
}

// methodIndex is the index of the method name among a record's or case's methods.
func methodIndex(ty types.Type, name string) int {
	var ms []*types.Method
	switch x := ty.Base().(type) {
	case *types.RecordType:
		ms = x.Methods
	case *types.CaseType:
		ms = x.Methods
	}
	return slices.IndexFunc(ms, func(m *types.Method) bool { return m.Name == name })
}

// use records a read where CONFORMANCE.md §2.2 allows it: a variant only left of `is` (its case kind), a list of scalars with no optional step, else a scalar, optional or not, an Optional read the checker narrowed present unwrapped (DECISIONS 524-526); a ref, a map, a list of anything else, a list through an optional step or a case, narrowed or not (named by its optional type, DECISIONS 526, 590), are E9006 `read`, a `@ts(bigint)` field outside a fn with @ts(bigint) E9006 `bigintRead` (DECISIONS 540 (D-TSBIGFN)), a record or variant value E9001 `record`.
func (t *translator) use(e syntax.Expr, pr *pendingRead, ctx readCtx) PExpr {
	switch k := pr.elem.Base().Kind(); {
	case t.unreadable(pr):
		t.badRead(e, pr.shown, pr.elem)
		return nil
	case k == types.Record || (k == types.Variant) != (ctx == ctxIs):
		t.refuseAs(e, diag.E9001.AtRecord)
		return nil
	case k == types.List && pr.read.Optional:
		t.badRead(e, pr.shown, &types.OptionalType{Elem: pr.elem})
		return nil
	case k == types.Variant && pr.read.Optional:
		t.refuse(e)
		return nil
	case k != types.Variant && k != types.List && !scalarKinds[k]:
		t.refuse(e)
		return nil
	case pr.field != nil && t.bigintUse(e, bigField(pr.field), pr.shown):
		return nil
	}
	known := t.register(pr, e) // the path's first read: pr itself is typed only when it is that read
	ref := t.readRef(known)
	if known.read.Optional && !optionalType(t.s.info.Types[e]) {
		return &Unwrap{T: known.read.Type, X: ref} // narrowed present (TYPES.md §6.6)
	}
	return ref
}

// bigintUse is E9006 `bigintRead` at e when big, the field used being @ts(bigint), and the fn has no @ts(bigint), naming the field as shown; false when the use is allowed (DECISIONS 540 (D-TSBIGFN), 595).
func (t *translator) bigintUse(e syntax.Node, big bool, shown string) bool {
	if !big || t.site.fn.BigInt {
		return false
	}
	t.report(t.file.Span(e), func(sp source.Span) *diag.Builder { return diag.E9006.AtBigintRead(sp, shown, t.site.label) })
	return true
}

// readRef refers to the registered read pr, of its type made optional when the read is: an optional value (a Coalesce's X included; optionalOperand gives a read changing width under its Convert the read's own type).
func (t *translator) readRef(pr *pendingRead) *ReadRef {
	ref := &ReadRef{T: pr.read.Type, Index: -1}
	if pr.read.Optional {
		elem := pr.read.Type
		ref.T = TypeRef{Kind: types.Optional, Elem: &elem}
	}
	t.uses = append(t.uses, readUse{ref: ref, read: pr})
	if t.refReads == nil {
		t.refReads = map[*ReadRef]*pendingRead{}
	}
	t.refReads[ref] = pr
	return ref
}

// unreadable reports a read no pure function takes: a ref, a map, a list but of scalars (CONFORMANCE.md §2.3).
func (t *translator) unreadable(pr *pendingRead) bool {
	switch x := pr.elem.Base().(type) {
	case *types.RefType, *types.MapType, *types.DepMapType, *types.TableType:
		return true
	case *types.ListType:
		return !portableScalar(x.Elem)
	}
	return false
}

// optionalType reports an optional type, nil being none.
func optionalType(ty types.Type) bool {
	return ty != nil && ty.Base().Kind() == types.Optional
}

// badRead is E9006 `read` on a read of type ty the pure function cannot take as a parameter, named by its dotted path (`self.balance`, `w.balance`).
func (t *translator) badRead(e syntax.Expr, name string, ty types.Type) {
	t.report(t.file.Span(e), func(sp source.Span) *diag.Builder { return diag.E9006.AtRead(sp, name, t.site.label, ty) })
}

// readKey identifies a read: its root, its path, and whether it is a presence read.
func readKey(r *Read) string {
	id := strconv.Itoa(r.Param) + qnameSep + strings.Join(r.Path, qnameSep)
	if r.Presence {
		id = presenceMark + id
	}
	return id
}

// register is the one pending read of a path, the first met kept with where it was met.
func (t *translator) register(pr *pendingRead, at syntax.Expr) *pendingRead {
	id := readKey(pr.read)
	if known := t.reads[id]; known != nil {
		return known
	}
	if pr.read.Presence {
		pr.read.Type = t.s.ref(types.BoolType)
	} else {
		pr.read.Type = t.s.ref(pr.elem)
	}
	pr.at = at
	t.reads[id] = pr
	t.order = append(t.order, pr)
	return pr
}

// nameReads orders the reads, self's first, then each structured parameter's in parameter order, each by declaration, depth first, and names them (CONFORMANCE.md §2.3): `<path>` for self, `<param>_<path>` (the parameter itself `<param>`); a self read named like a declared parameter or a structured read takes `self_`; a name a parameter or a local already holds is E9001 `name`, one another read holds E9001 `readName` (DECISIONS 645); false then.
func (t *translator) nameReads() bool {
	slices.SortStableFunc(t.order, func(a, b *pendingRead) int { return slices.Compare(a.key, b.key) })
	params, taken := map[string]bool{}, t.locals()
	for _, p := range t.site.fn.Params {
		params[p.Name], taken[p.Name] = true, true
	}
	for _, pr := range t.order {
		pr.read.Name = t.readName(pr.read)
		if pr.read.Param > 0 {
			params[pr.read.Name] = true
		}
	}
	byRead := map[string]*pendingRead{}
	for _, pr := range t.order {
		if pr.read.Param == 0 && params[pr.read.Name] {
			pr.read.Name = selfPrefix + pr.read.Name // a self read named like a parameter or a structured read (CONFORMANCE.md §2.3)
		}
		t.clash(pr, taken[pr.read.Name], byRead[pr.read.Name])
		if byRead[pr.read.Name] == nil {
			byRead[pr.read.Name] = pr
		}
	}
	return !t.refused
}

// clash is E9001 `name` on pr when a parameter or a local of the body holds its name (local), `readName` when the read other does, naming both; a structured parameter's own read takes that parameter's name (DECISIONS 645).
func (t *translator) clash(pr *pendingRead, local bool, other *pendingRead) {
	name := pr.read.Name
	switch {
	case pr.read.Param > 0 && name == t.site.fn.Params[pr.read.Param-1].Name:
	case local:
		t.report(t.headSpan(pr.at), func(sp source.Span) *diag.Builder { return diag.E9001.AtName(sp, sp, name, t.site.label) })
	case other != nil:
		t.report(t.headSpan(pr.at), func(sp source.Span) *diag.Builder {
			return diag.E9001.AtReadName(sp, sp, t.headSpan(other.at), name, t.site.label)
		})
	}
}

// readName is a read's path joined with `_`, prefixed by its structured parameter's name.
func (t *translator) readName(r *Read) string {
	if r.Param == 0 {
		return strings.Join(r.Path, underscore)
	}
	return strings.Join(append([]string{t.site.fn.Params[r.Param-1].Name}, r.Path...), underscore)
}

// locals are the names the body's `let` and `var` statements and its loops bind: a read named
// like one would be shadowed in the loop's body.
func (t *translator) locals() map[string]bool {
	out := map[string]bool{}
	syntax.Inspect(t.site.decl.Body, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.LetStmt:
			addName(out, x.Name)
		case *syntax.VarStmt:
			addName(out, x.Name)
		case *syntax.ForStmt:
			for _, v := range x.Vars {
				addName(out, v)
			}
		}
		return true
	})
	return out
}

// addName adds a declaration's name to names, unless it has none.
func addName(names map[string]bool, id *syntax.Ident) {
	if id != nil {
		names[id.Name] = true
	}
}

// finishReads gives every ReadRef its read's index, the reads named and ordered.
func (t *translator) finishReads() []*Read {
	out := make([]*Read, len(t.order))
	index := map[*pendingRead]int{}
	for i, pr := range t.order {
		out[i] = pr.read
		index[pr] = i
	}
	for _, u := range t.uses {
		u.ref.Index = index[u.read]
	}
	return out
}
