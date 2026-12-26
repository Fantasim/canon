package check

import (
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// ident is a bare name in value position (TYPES.md §3.3).
func (c *checker) ident(env *env, e *syntax.IdentExpr, want types.Type) types.Type {
	if !c.predicateIt(env, e.Name) {
		if t, ok := c.stepOne(env, e, want); ok {
			return t
		}
	}
	o := c.lookup(env, e.Name)
	if o == nil {
		return c.unresolved(env, e, want)
	}
	if c.keyMismatch(o, want) {
		return c.notAKey(env, e, o, want)
	}
	return c.use(env, e, o)
}

// keyMismatch reports a name in scope, where a ref is expected, that is no value of it nor of it made optional: a name that is not a value, or a value that is no ref, with dynamic keys and with static keys once step 1 found no entry; a ref, optional or not, into another collection stays a wrong type (TYPES.md §4.1, §6.2, §7.5, DECISIONS 318, 493).
func (c *checker) keyMismatch(o *object, want types.Type) bool {
	if c.keyTarget(want) == nil || c.valueOf(o, want) || c.optionalOf(o, want) {
		return false
	}
	if !isValue(o.kind) {
		return true
	}
	t, silent := c.scopedType(o)
	return !silent && optElem(t).Base().Kind() != types.Ref
}

// stepOne is step 1 of the lookup: a name of the expected type, or one against a dependent type (TYPES.md §4.1, §11.4).
func (c *checker) stepOne(env *env, e *syntax.IdentExpr, want types.Type) (types.Type, bool) {
	if want != nil {
		if t, ok := c.contextual(env, e, want); ok {
			return t, true
		}
	}
	if fn := depFunc(unwrapUnion(want)); fn != nil {
		return c.dependentIdent(env, e, want, fn), true
	}
	return nil, false
}

// notAKey is E3027: a name in scope is never a symbolic key. Where the ref's key, read at its leaf, is an integer, a name that is not a value gets the typed form, and a value the literal form: only a literal is a key there. An operand checked against the other's type is no key position: the name, its mismatch judged by the comparison (TYPES.md §4.1, §7.5, DECISIONS 318, 493).
func (c *checker) notAKey(env *env, e *syntax.IdentExpr, o *object, want types.Type) types.Type {
	if env.mode&modeCompared != 0 {
		return c.use(env, e, o)
	}
	integer := c.intKey(refTo(want))
	if !isValue(o.kind) {
		c.info.Uses[e] = o
		c.dependsOn(env, o)
		if integer != nil {
			c.report(env, diag.E3027.AtNotValueTyped(env.span(e), o.name, notValueKind(o), integer))
		} else {
			c.notValueKey(env, e, o)
		}
		return types.ErrorType
	}
	found := c.use(env, e, o)
	if found.Kind() == types.Error {
		return types.ErrorType
	}
	if integer != nil {
		c.report(env, diag.E3027.AtValueRefLiteral(env.span(e), e.Name, want, found, integer))
	} else {
		c.report(env, diag.E3027.AtValue(env.span(e), e.Name, want, found))
	}
	return types.ErrorType
}

// isValue reports an object a name in value position reads (TYPES.md §3.3).
func isValue(k ObjKind) bool {
	switch k {
	case ObjLocal, ObjParam, ObjField, ObjConst, ObjLet:
		return true
	default:
		return false
	}
}

// The kind E3027 `notValue` names per object kind; a type name's is its declaration's (TYPES.md §4.1).
var notValueKinds = map[ObjKind]diag.Kind{
	ObjPackage: diag.KindPackage, ObjBuiltin: diag.KindBuiltin, ObjFn: diag.KindFunction,
	ObjMethod: diag.KindMethod, ObjWidget: diag.KindWidget,
}

// notValueKey is E3027 `notValue` for a name in scope that is not a value, named by its kind.
func (c *checker) notValueKey(env *env, n syntax.Node, o *object) {
	c.report(env, diag.E3027.AtNotValue(env.span(n), o.name, notValueKind(o)))
}

// notValueKind is the kind of a name that is not a value: its declaration's, a built-in's, a package's.
func notValueKind(o *object) diag.Kind {
	if k, ok := notValueKinds[o.kind]; ok {
		return k
	}
	switch o.decl.(type) {
	case *syntax.RecordDecl:
		return diag.KindRecord
	case *syntax.EnumDecl:
		return diag.KindEnum
	case *syntax.VariantDecl:
		return diag.KindVariant
	default:
		return diag.KindTypeAlias
	}
}

// unresolved is a name no scope has: a dynamic key (§4.1, §11.4), silent against an error type (TYPES.md §1).
func (c *checker) unresolved(env *env, e *syntax.IdentExpr, want types.Type) types.Type {
	if c.strayIt(env, e, e.Name) {
		return types.ErrorType
	}
	if coll := c.dynamicKeys(want); coll != nil {
		c.info.Keys[e] = coll
		return refTo(want)
	}
	if want == nil || want.Base().Kind() != types.Error {
		c.unknownName(env, e, e.Name)
	}
	return types.ErrorType
}

// predicateIt reports a name that is a predicate's `it`, unhidden: never a member or key of §4.1 step 1 (TYPES.md §3.4).
func (c *checker) predicateIt(env *env, name string) bool {
	return name == itName && env.it != nil && c.lookupSteps(env, name) == nil
}

// strayIt is E2109 for an `it` found nowhere, in every position, never a key (TYPES.md §3.4, DECISIONS 334).
func (c *checker) strayIt(env *env, n syntax.Node, name string) bool {
	if name != itName || c.lookup(env, name) != nil {
		return false
	}
	c.report(env, diag.E2109.At(env.span(n)))
	return true
}

// strayDependentIt is strayIt where no branch of fn offers a member, case or key named it (§4.1 step 1).
func (c *checker) strayDependentIt(env *env, n syntax.Node, name string, fn *types.TypeFunc) bool {
	return name == itName && !c.offered(fn, name, func(*object, types.Type) bool { return true }) && c.strayIt(env, n, name)
}

// mayKey reports a bare name that may be a key of coll: `it` only as a static key of it (TYPES.md §4.1 step 1, DECISIONS 334).
func (c *checker) mayKey(coll *types.Collection, name string) bool {
	if name != itName {
		return true
	}
	if coll == nil {
		return false
	}
	keys := c.staticKeys(coll)
	return keys != nil && keys.byName[name] != nil
}

// dynamicKeys is the collection of an expected ref whose keys are not known statically.
func (c *checker) dynamicKeys(want types.Type) *types.Collection {
	coll := c.keyTarget(want)
	if coll == nil || c.staticKeys(coll) != nil {
		return nil
	}
	return coll
}

// valueOf reports that o is a value assignable to want (a ref with dynamic keys, §4.1).
func (c *checker) valueOf(o *object, want types.Type) bool {
	switch o.kind {
	case ObjLocal, ObjParam, ObjField, ObjConst, ObjLet:
		t := o.typ
		if o.kind == ObjLet {
			t = c.letType(o)
		}
		return t != nil && c.assignable(t, want)
	default:
		return false
	}
}

// optionalOf reports that o is a value of the expected ref made optional: the name, E3403 where it is accepted (DECISIONS 303).
func (c *checker) optionalOf(o *object, want types.Type) bool {
	if _, opt := want.Base().(*types.OptionalType); opt {
		return false
	}
	return c.valueOf(o, &types.OptionalType{Elem: refTo(want)})
}

// staticKeys are the keys of a collection known statically (TYPES.md §4.1).
func (c *checker) staticKeys(coll *types.Collection) *entryKeys {
	if coll.Kind != types.CollLet || len(coll.FieldPath) > 0 {
		return nil
	}
	p := c.pkgs[coll.Pkg]
	if p == nil {
		return nil
	}
	if o := p.names[coll.Name]; o != nil && o.kind == ObjLet {
		return o.keys
	}
	return nil
}

// contextual is step 1 (TYPES.md §4.1).
func (c *checker) contextual(env *env, e *syntax.IdentExpr, want types.Type) (types.Type, bool) {
	o, t := c.inExpected(unwrapUnion(want), e.Name)
	if o == nil {
		return nil, false
	}
	c.ambiguity(env, e, e.Name, o, t)
	c.info.Uses[e] = o
	c.deprecatedUse(env, e, o)
	if o.kind == ObjCase && t.Kind() == types.Case {
		c.bareCase(env, e, o)
	}
	return t, true
}

// unwrapUnion is unwrap, then a literal union's alternative A.
func unwrapUnion(t types.Type) types.Type {
	u := unwrap(t)
	if l, ok := u.(*types.LitUnionType); ok {
		return unwrap(l.Of)
	}
	return u
}

// inExpected is the member, case or static entry named name in the expected type t.
func (c *checker) inExpected(t types.Type, name string) (*object, types.Type) {
	switch x := t.(type) {
	case *types.EnumType:
		if m := c.memberObject(x, name); m != nil {
			return m, x
		}
	case *types.VariantKindType:
		if cs := c.caseObject(x.Variant, name); cs != nil {
			return cs, x
		}
	case *types.VariantType:
		if cs := c.caseObject(x, name); cs != nil {
			return cs, cs.typ
		}
	case *types.CaseType:
		if cs := c.caseObject(x.Variant, name); cs != nil {
			return cs, cs.typ
		}
	case *types.RefType:
		if keys := c.staticKeys(c.coll(x)); keys != nil && keys.byName[name] != nil {
			return keys.byName[name], x
		}
	}
	return nil, nil
}

// ambiguity is E2101 (TYPES.md §4.2); it reports whether it fired.
func (c *checker) ambiguity(env *env, n syntax.Node, name string, o *object, t types.Type) bool {
	return c.ambiguous(env, n, name, o, func(x types.Type) bool { return c.assignable(x, t) })
}

// ambiguous is E2101 for a local, parameter or in-scope field named name whose type fits, beside o, the step-1 match (TYPES.md §4.2); it reports whether it fired.
func (c *checker) ambiguous(env *env, n syntax.Node, name string, o *object, fits func(types.Type) bool) bool {
	other := env.lookupLocal(name)
	if other == nil {
		other = env.lookupRecord(name)
	}
	if other == nil || other.typ == nil || other.kind == ObjMethod || !fits(other.typ) {
		return false
	}
	kind := diag.KindLocal
	switch other.kind {
	case ObjParam:
		kind = diag.KindParameter
	case ObjField:
		kind = diag.KindField
	default:
	}
	c.report(env, diag.E2101.At(env.span(n), name, qualifiedMember(o), kind))
	c.info.Ambiguous[n] = true
	return true
}

// dropAmbiguous forgets the words of let o held as ambiguous: their findings are dropped (settle).
func (c *checker) dropAmbiguous(o *object) {
	syntax.Inspect(o.decl, func(n syntax.Node) bool {
		if n != nil {
			delete(c.info.Ambiguous, n)
		}
		return true
	})
}

// qualifiedMember is the qualified form of a contextual name: `Icon.columns`, `statuses.open`.
func qualifiedMember(o *object) string {
	switch t := o.owner.(type) {
	case *types.EnumType:
		return t.Name + dot + o.name
	case *types.VariantType:
		return t.Name + dot + o.name
	}
	if o.kind == ObjEntry && o.parent != nil {
		return o.parent.name + dot + o.name
	}
	return o.name
}

// bareCase is a case written without fields: E3302 when a field is required (TYPES.md §8.2, §5.2).
func (c *checker) bareCase(env *env, e syntax.Node, o *object) {
	ct := o.typ.(*types.CaseType)
	for _, f := range ct.Fields {
		if required(f) {
			c.report(env, diag.E3302.At(env.span(e), ct, f.Name))
			return
		}
	}
}

// use is the type of a name found by steps 2 to 6, per the kind of what it names.
func (c *checker) use(env *env, e *syntax.IdentExpr, o *object) types.Type {
	c.info.Uses[e] = o
	c.dependsOn(env, o)
	if !c.allowedIn(env, e, o) {
		return types.ErrorType
	}
	switch o.kind {
	case ObjLocal, ObjParam:
		return c.narrowed(env, e, c.staticView(o.typ))
	case ObjField:
		return c.fieldRead(env, e, o)
	case ObjConst:
		return c.constType(o)
	case ObjLet:
		return c.narrowed(env, e, c.staticView(c.letType(o)))
	case ObjFn:
		c.textUse(env, e, o, false)
		return o.typ
	case ObjMethod:
		c.report(env, diag.E3016.At(env.span(e), diag.KindMethod, o.name))
	case ObjBuiltin:
		if o.typ != nil {
			c.report(env, diag.E2110.AtType(env.span(e), o.name))
		} else {
			c.report(env, diag.E3016.At(env.span(e), diag.KindBuiltin, o.name))
		}
	default:
		c.report(env, diag.E2110.AtType(env.span(e), o.name))
	}
	return types.ErrorType
}

// fieldRead is a field named in its record body, `self.f`: E3313 for an input (TYPES.md §14).
func (c *checker) fieldRead(env *env, e syntax.Expr, o *object) types.Type {
	if o.field.Input != nil {
		c.report(env, diag.E3313.At(env.span(e), o.name))
		return types.ErrorType
	}
	c.deprecatedUse(env, e, o)
	return c.narrowed(env, e, c.staticView(o.field.Type))
}

// deprecatedUse is W3301 for a deprecated field, member or entry named in Canon source.
func (c *checker) deprecatedUse(env *env, n syntax.Node, o *object) {
	var d *types.Deprecation
	switch o.kind {
	case ObjField:
		d = o.field.Deprecated
	case ObjMember:
		d = o.member.Deprecated
	case ObjCase:
		d = o.typ.(*types.CaseType).Deprecated
	case ObjEntry:
		d = c.entryDeprecation(o)
	default:
	}
	if d == nil {
		return
	}
	if d.Why == "" {
		c.warn(env, diag.W3301.AtPlain(env.span(n), o.name))
		return
	}
	c.warn(env, diag.W3301.AtReason(env.span(n), o.name, d.Why))
}

// entryDeprecation is the `@deprecated` of a table entry or an `entry` declaration.
func (c *checker) entryDeprecation(o *object) *types.Deprecation {
	var anns []*syntax.Annotation
	switch d := o.decl.(type) {
	case *syntax.EntryItem:
		anns = d.Annotations
	case *syntax.EntryDecl:
		anns = d.Annotations
	}
	if why, ok := c.deprecation(anns); ok {
		return &types.Deprecation{Why: why}
	}
	return nil
}

// allowedIn is E3015 in a constant expression and E3010 in a field default (TYPES.md §15): what each may name.
func (c *checker) allowedIn(env *env, e syntax.Node, o *object) bool {
	switch {
	case env.what != noConstant && !constName(env, o):
		c.report(env, diag.E3015.AtNotConstant(env.span(e), env.what))
		return false
	case env.fields >= 0 && !defaultName(env, o):
		c.report(env, defaultRefusal(env, o)(env.span(e)))
		return false
	}
	return true
}

// defaultRefusal is E3010's variant for a name a default may not use: notEarlier for a field of its own record, declared at or after it (DECISIONS 465).
func defaultRefusal(env *env, o *object) func(source.Span) *diag.Builder {
	if o.kind == ObjField && env.rec.fields[o.name] == o {
		return diag.E3010.AtNotEarlier
	}
	return diag.E3010.AtOther
}

// constName reports a name a constant expression may use: a constant, a built-in, or a
// binder of the expression itself (a lambda parameter, a comprehension variable).
func constName(env *env, o *object) bool {
	switch o.kind {
	case ObjConst, ObjBuiltin:
		return true
	case ObjLocal, ObjParam:
		return env.inner(o)
	default:
	}
	return false
}

// defaultName reports a name a field default may use: a constant, an earlier field, a record
// parameter, a built-in, or a binder of the default itself.
func defaultName(env *env, o *object) bool {
	switch o.kind {
	case ObjConst, ObjBuiltin:
		return true
	case ObjField:
		return o.field.Index < env.fields && env.rec.fields[o.name] == o
	case ObjParam:
		return env.params[o.name] == o || env.inner(o)
	case ObjLocal:
		return env.inner(o)
	default:
	}
	return false
}

// inner reports a local declared inside the expression env.base began: it is found before
// the scope that was innermost there.
func (env *env) inner(o *object) bool {
	for s := env.scope; s != nil && s != env.base; s = s.parent {
		if s.names[o.name] == o {
			return true
		}
	}
	return false
}

// constant is env checking a constant expression of what (E3015).
func (env *env) constant(what diag.Kind) *env {
	e := env.with()
	e.what = what
	e.base = env.scope
	return e
}
