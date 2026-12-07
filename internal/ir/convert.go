package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// refOf converts a type by the kind of its base (DECISIONS 26); a nil entry keeps only the kind.
var refOf [types.Error + 1]func(*stage, types.Type) TypeRef

func init() {
	for _, k := range [...]types.Kind{types.Bool, types.Int, types.Float, types.String, types.Duration} {
		refOf[k] = (*stage).basicRef
	}
	refOf[types.Enum], refOf[types.Record], refOf[types.Variant] = (*stage).enumRef, (*stage).recordRef, (*stage).variantRef
	refOf[types.Case], refOf[types.Optional], refOf[types.List] = (*stage).caseRef, (*stage).optionalRef, (*stage).listRef
	refOf[types.Map], refOf[types.DepMap], refOf[types.Table] = (*stage).mapRef, (*stage).depMapRef, (*stage).tableRef
	refOf[types.Ref], refOf[types.LitUnion], refOf[types.TypeApp] = (*stage).refRef, (*stage).unionRef, (*stage).appRef
	refOf[types.VariantKind] = (*stage).kindRef
}

// ref is t as generators and the fingerprint see it (GEN-02): aliases expanded, refinements dropped (FINGERPRINT.md §4.4) but for the level's range, which only decoders and bound constants read (CODEGEN.md §5.15).
func (s *stage) ref(t types.Type) TypeRef {
	if t == nil {
		return TypeRef{Kind: types.Error}
	}
	b := t.Base()
	k := b.Kind()
	r := TypeRef{Kind: k}
	if int(k) < len(refOf) && refOf[k] != nil {
		r = refOf[k](s, b)
	}
	if rangeRefines(k) {
		r.Range, _ = ownRefinements(t)
	}
	return r
}

func (s *stage) refPtr(t types.Type) *TypeRef {
	r := s.ref(t)
	return &r
}

func (s *stage) basicRef(t types.Type) TypeRef {
	b, _ := t.(types.Basic)
	return TypeRef{Kind: b.K, Bits: b.Bits, Signed: b.Signed}
}

func (s *stage) enumRef(t types.Type) TypeRef {
	return TypeRef{Kind: types.Enum, Named: s.enum(t.(*types.EnumType))}
}

// recordRef is a record, or R(args) with its bindings (FINGERPRINT.md §4.4).
func (s *stage) recordRef(t types.Type) TypeRef {
	switch x := t.(type) {
	case *types.AppliedRecord:
		return TypeRef{Kind: types.Record, Named: s.record(x.Rec), Args: s.sources(x.Args)}
	case *types.RecordType:
		return TypeRef{Kind: types.Record, Named: s.record(x)}
	}
	return TypeRef{Kind: types.Error}
}

func (s *stage) variantRef(t types.Type) TypeRef {
	return TypeRef{Kind: types.Variant, Named: s.variant(t.(*types.VariantType))}
}

// kindRef is the kind enum of a variant (v.kind, TYPES.md §8.3): its variant, which a constant of that kind names (CODEGEN.md §4.4).
func (s *stage) kindRef(t types.Type) TypeRef {
	return TypeRef{Kind: types.VariantKind, Named: s.variant(t.(*types.VariantKindType).Variant)}
}

// caseRef is a type narrowed to one case: its variant, and the case.
func (s *stage) caseRef(t types.Type) TypeRef {
	c := t.(*types.CaseType)
	v := s.variant(c.Variant)
	return TypeRef{Kind: types.Case, Named: v, Case: v.Cases[c.Index]}
}

func (s *stage) optionalRef(t types.Type) TypeRef {
	return TypeRef{Kind: types.Optional, Elem: s.refPtr(t.(*types.OptionalType).Elem)}
}

// listRef is [T], or [T] keyed by f with f's wire path (FINGERPRINT.md §4.4).
func (s *stage) listRef(t types.Type) TypeRef {
	l := t.(*types.ListType)
	r := TypeRef{Kind: types.List, Elem: s.refPtr(l.Elem)}
	if l.KeyedBy != nil {
		r.KeyedBy = &KeyField{Name: l.KeyedBy.Name, WirePath: l.KeyedBy.WirePath}
	}
	return r
}

func (s *stage) mapRef(t types.Type) TypeRef {
	m := t.(*types.MapType)
	return TypeRef{Kind: types.Map, Key: s.refPtr(m.Key), Elem: s.refPtr(m.Value)}
}

// depMapRef is {e in c: T(e)}: its key a ref into c (decision 118), its value converted with e the innermost binder in scope (FINGERPRINT.md §4.4).
func (s *stage) depMapRef(t types.Type) TypeRef {
	d := t.(*types.DepMapType)
	key := s.collRef(d.Coll)
	s.binders = append(s.binders, d.Binder)
	elem := s.refPtr(d.Value)
	s.binders = s.binders[:len(s.binders)-1]
	return TypeRef{Kind: types.DepMap, Key: &key, Elem: elem}
}

// keyDepth is how many dependent maps lie between a key argument and the one binding binder, 0 the innermost (FINGERPRINT.md §4.4): the innermost of that name, as verification binds it (TYPES.md §11.5); 0 for a binder none binds, which check refuses (E3803).
func (s *stage) keyDepth(binder string) int {
	for i, b := range slices.Backward(s.binders) {
		if b == binder {
			return len(s.binders) - 1 - i
		}
	}
	return 0
}

// outside clears the binders and the expansions in scope for a named type's body, which reads none of them (TYPES.md §11.1); calling what it returns restores them.
func (s *stage) outside() func() {
	binders, expansions := s.binders, s.expansions
	s.binders, s.expansions = nil, nil
	return func() { s.binders, s.expansions = binders, expansions }
}

func (s *stage) tableRef(t types.Type) TypeRef {
	return TypeRef{Kind: types.Table, Elem: s.refPtr(t.(*types.TableType).Elem)}
}

func (s *stage) refRef(t types.Type) TypeRef {
	return s.collRef(t.(*types.RefType).Target)
}

// collRef is `ref c`: its key type and its target (FINGERPRINT.md §4.4, CODEGEN.md §5.8).
func (s *stage) collRef(c *types.Collection) TypeRef {
	if c == nil {
		return TypeRef{Kind: types.Ref, Key: &TypeRef{Kind: types.Error}}
	}
	key := TypeRef{Kind: types.String}
	if c.KeyedBy != nil {
		key = s.ref(c.KeyedBy.Type)
		key.Range = nil // a ref's key is never checked (CODEGEN.md §5.15)
	}
	target := &RefTarget{Coll: c.Kind, Pkg: c.Pkg, Path: c.FieldPath, Keyed: c.KeyedBy != nil, Local: c.Local, BigInt: bigKey(c)}
	if rec := s.fieldOwner(c); rec != nil {
		target.FieldPkg = rec.Pkg
		s.fieldOwners[target] = rec.Pkg + qnameSep + rec.Name
	}
	if c.Kind != types.CollField {
		target.Value = c.Name
		overrides := s.letNames(c.Pkg, c.Name)
		target.Cpp, target.Go = overrides.cpp, overrides.goName
	}
	if e := s.ref(c.Elem); e.Named != nil {
		target.Elem = e.Named
	}
	r := TypeRef{Kind: types.Ref, Key: &key, Ref: target}
	if c.Kind == types.CollLet && len(c.FieldPath) == 0 {
		r.Coded = s.codedSet(c.Pkg, c.Name) // a ref into a public coded table, at any depth: a dependent map's domain too (DECISIONS 619)
	}
	return r
}

func (s *stage) unionRef(t types.Type) TypeRef {
	u := t.(*types.LitUnionType)
	return TypeRef{Kind: types.LitUnion, Elem: s.refPtr(u.Of), Literals: u.Literals}
}

// appRef is a dependent type F(args); a type function without a match is its body with the application's arguments in place of its parameters (expand).
func (s *stage) appRef(t types.Type) TypeRef {
	a := t.(*types.TypeAppType)
	if a.Fn.Scrutinee == nil {
		return s.expand(a)
	}
	return TypeRef{Kind: types.TypeApp, Named: s.dependent(a.Fn), Args: s.sources(a.Args)}
}

// expansion is an application of a type function without a match whose body is being converted (stage.expansions, innermost last): the function's parameters, and where the application reads each.
type expansion struct {
	params []*types.Param
	args   []*Source
}

// expand is a's expansion, like an alias's (TYPES.md §11.4): a source in it that reads one of the function's parameters reads the application's argument instead (substituted), as verification binds it; the body's own binders are the only ones in scope there, as for a named type's body (outside). The arguments that can read none mark it, before those of the application its body is (TYPES.md §11.6, DECISIONS 685).
func (s *stage) expand(a *types.TypeAppType) TypeRef {
	x, binders := expansion{params: a.Fn.Params, args: s.sources(a.Args)}, s.binders
	s.binders, s.expansions = nil, append(s.expansions, x)
	defer func() { s.binders, s.expansions = binders, s.expansions[:len(s.expansions)-1] }()
	r := s.ref(a.Fn.Body)
	if own := noneable(a.Args, x.args); len(own) > 0 {
		r.NoneArgs = slices.Concat(own, r.NoneArgs)
	}
	return r
}

// noneable are the sources of the arguments that can read none: a path ending on an optional field, which TYPES.md §11.1 lets a type function take (DECISIONS 307).
func noneable(args []*types.Arg, srcs []*Source) []*Source {
	var out []*Source
	for i, a := range args {
		if n := len(a.Path); n > 0 && i < len(srcs) {
			if _, opt := unwrapOptional(a.Path[n-1].Type); opt {
				out = append(out, srcs[i])
			}
		}
	}
	return out
}

// sources is where each type argument is read from (FINGERPRINT.md §4.4): its wire path, and a key's dependent map by its depth.
func (s *stage) sources(args []*types.Arg) []*Source {
	out := make([]*Source, len(args))
	for i, a := range args {
		if out[i] = s.substituted(a); out[i] != nil {
			continue
		}
		src := &Source{From: a.Source, WirePath: wirePath(a.Path)}
		if a.Param != nil {
			src.Param = a.Param.Index
		}
		if a.Source == types.ArgKey {
			src.KeyDepth = s.keyDepth(a.Binder)
		}
		out[i] = src
	}
	return out
}

// substituted is where a reads when it reads a parameter of the innermost expansion (TYPES.md §11.4, DECISIONS 606, 682): that application's argument, read down the argument's wire path then a's, a key one dependent map further out for each map of the body holding a (the body's binders, the only ones in scope there); nil for any other argument. Only the innermost is searched: a body reads only its own function's parameters (TYPES.md §11.1), and an inner application's arguments were substituted when it was met.
func (s *stage) substituted(a *types.Arg) *Source {
	if a.Source != types.ArgParam || a.Param == nil || len(s.expansions) == 0 {
		return nil
	}
	x := s.expansions[len(s.expansions)-1]
	i := slices.Index(x.params, a.Param)
	if i < 0 || i >= len(x.args) {
		return nil
	}
	arg := x.args[i]
	out := &Source{From: arg.From, Param: arg.Param, WirePath: slices.Concat(arg.WirePath, wirePath(a.Path)), KeyDepth: arg.KeyDepth}
	if out.From == types.ArgKey {
		out.KeyDepth += len(s.binders)
	}
	return out
}

// wirePath joins the wire paths of a field path.
func wirePath(fields []*types.Field) []string {
	var out []string
	for _, f := range fields {
		out = append(out, f.WirePath...)
	}
	return out
}

// bigKey reports a keyed list whose key field at its chain's leaf (types.CollChain) is @ts(bigint): a ref into it is a bigint in TypeScript, at every level of a chain (DECISIONS 278, 456).
func bigKey(c *types.Collection) bool {
	return c != nil && c.KeyedBy != nil && bigField(types.CollChain(c, types.Resolved).Field)
}

// bigField reports a field marked @ts(bigint) (DECISIONS 278).
func bigField(f *types.Field) bool {
	return hasFlag(annotation(f.Annotations, syntax.AnnTS), syntax.ArgBigint)
}

// letNames are the @go, @cpp and @ts name: overrides of let name of package pkg, as its own plan reads them (letDecl): a ref of another package names that value's accessor with them.
func (s *stage) letNames(pkg, name string) names {
	if obj := s.letObj(pkg, name); obj != nil {
		return nameOverrides(obj.Decl().(*syntax.LetDecl).Annotations)
	}
	return names{}
}

// letObj is the top-level let name of package pkg, nil when none.
func (s *stage) letObj(pkg, name string) check.Object {
	u := s.units[pkg]
	if u == nil {
		return nil
	}
	for _, obj := range u.cp.Decls {
		if _, ok := obj.Decl().(*syntax.LetDecl); ok && obj.Name() == name {
			return obj
		}
	}
	return nil
}

// fieldOwner is the record declaring the field a let path ends on, whose package's `<id type>` the ref's key has (CODEGEN.md §4.2, §5.8): the path walked from the let's type through record fields, plain or applied, an alias or a type function standing for its expansion (TYPES.md §10.2); nil for any other collection.
func (s *stage) fieldOwner(c *types.Collection) *types.RecordType {
	if c.Kind == types.CollField || len(c.FieldPath) == 0 {
		return nil
	}
	obj := s.letObj(c.Pkg, c.Name)
	if obj == nil {
		return nil
	}
	t := obj.Type()
	for _, name := range c.FieldPath[:len(c.FieldPath)-1] {
		if t = pathFieldType(t, name); t == nil {
			return nil
		}
	}
	return pathRecord(t)
}

// pathRecord is the record declaration a let path step holds, applied or not, read through aliases and a type function's expansion when it is no `match` (TYPES.md §10.2, §11.4), as the checker's static view reads it.
func pathRecord(t types.Type) *types.RecordType {
	seen := map[*types.TypeFunc]bool{}
	for t != nil {
		switch x := t.Base().(type) {
		case *types.RecordType:
			return x
		case *types.AppliedRecord:
			return x.Rec
		case *types.TypeAppType:
			if x.Fn.Body == nil || seen[x.Fn] {
				return nil
			}
			seen[x.Fn] = true
			t = x.Fn.Body
		default:
			return nil
		}
	}
	return nil
}

// pathFieldType is the type of field name of the record t holds, nil when none.
func pathFieldType(t types.Type, name string) types.Type {
	rec := pathRecord(t)
	if rec == nil {
		return nil
	}
	for _, f := range rec.Fields {
		if f.Name == name {
			return f.Type
		}
	}
	return nil
}
