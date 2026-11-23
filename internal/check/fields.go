package check

import (
	"regexp"
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// declareFields makes the fields of a record or case body, their names only: E2106 for a
// field declared twice.
func (c *checker) declareFields(env *env, owner types.Type, body *recordCtx, items []syntax.RecordItem) []*types.Field {
	var out []*types.Field
	for _, it := range items {
		fd, ok := it.(*syntax.FieldDecl)
		if !ok {
			continue
		}
		name := fd.Name.Name
		f := &types.Field{Name: name, Index: len(out), Wire: name, WirePath: []string{name}, Doc: docText(fd.Doc), Default: fd.Default, Annotations: fd.Annotations}
		fo := c.newObject(ObjField, name, env.pkg, fd, env.file)
		fo.field, fo.owner = f, owner
		c.info.Defs[fd.Name] = fo
		if first, dup := body.fields[name]; dup {
			c.report(env, diag.E2106.At(env.span(fd.Name), name, declSpan(first)))
			continue
		}
		body.fields[name] = fo
		body.order = append(body.order, fo)
		c.fieldObjects[f] = fo
		out = append(out, f)
	}
	return out
}

// resolveFields types the fields in order, only earlier ones as type-argument roots (TYPES.md §11.1).
func (c *checker) resolveFields(tc *typeCtx, body *recordCtx, wireCase string) {
	later := map[string]bool{}
	for _, fo := range body.order {
		later[fo.name] = true
		c.fieldJobs[fo.field] = func() {
			ftc := *tc
			ftc.later = later
			c.resolveField(&ftc, fo, wireCase)
			delete(later, fo.name)
		}
	}
	for _, fo := range body.order {
		c.fieldType(fo.field)
	}
}

// fieldType resolves a field's type now if it is still to be resolved: a key field named by a
// keyed list of its own record is needed before its turn.
func (c *checker) fieldType(f *types.Field) types.Type {
	if job, ok := c.fieldJobs[f]; ok {
		delete(c.fieldJobs, f)
		job()
	}
	if f.Type == nil {
		return types.ErrorType
	}
	return f.Type
}

// resolveField types one field, then its wire mapping and input, unjudged when its type is in error (TYPES.md §1).
func (c *checker) resolveField(tc *typeCtx, fo *object, wireCase string) {
	fd := fo.decl.(*syntax.FieldDecl)
	f := fo.field
	f.Type = c.resolveType(tc, fd.Type)
	fo.typ = f.Type
	f.DependsOn = dependsOn(f.Type)
	typeErr := c.typeInError(fd.Type, f.Type)
	c.fieldAnnotations(tc.env, f, fd, wireCase, typeErr)
	c.tsBigint(tc.env, f, fd, typeErr)
	c.fieldInput(tc.env, f, fd)
	tc.scope[fo.name] = typeArgRoot{field: f, obj: fo}
}

// tsBigint is `@ts(bigint)`'s site: a field with an integer position outside a ref (holdsInt); on any other field it is E1118, never judged after a type error (GRAMMAR.md §8.3, DECISIONS 279(a)).
func (c *checker) tsBigint(env *env, f *types.Field, fd *syntax.FieldDecl, typeErr bool) {
	a := annotation(fd.Annotations, syntax.AnnTS)
	if a == nil || typeErr || f.Type.Base().Kind() == types.Error {
		return
	}
	if arg := flagArg(a, syntax.ArgBigint); arg != nil && !holdsInt(f.Type) {
		c.report(env, diag.E1118.At(env.span(arg), syntax.AnnTS, diag.KindField))
	}
}

// checkBigintFns judges `@ts(bigint)` on the package's fns and methods once every type is complete (CODEGEN.md §4.1).
func (c *checker) checkBigintFns(p *pkgState) {
	for _, o := range p.all {
		fn, isFn := o.decl.(*syntax.FnDecl)
		ft, typed := o.typ.(*types.FuncType)
		if isFn && typed && (o.kind == ObjFn || o.kind == ObjMethod) {
			c.fnBigint(c.declEnv(o), o, fn, ft)
		}
	}
}

// fnBigint is `@ts(bigint)` on a fn: an export method, or an export fn holding an integer or Duration position (bigintPosition), else E1118 (CODEGEN.md §4.1, DECISIONS 540, 581).
func (c *checker) fnBigint(env *env, o *object, fn *syntax.FnDecl, ft *types.FuncType) {
	arg := flagArg(annotation(fn.Annotations, syntax.AnnTS), syntax.ArgBigint)
	if arg == nil {
		return
	}
	method := o.kind == ObjMethod
	seen := map[types.Type]bool{}
	held := func(t types.Type) bool { return c.bigintPosition(t, seen) }
	if fn.Mods != nil && fn.Mods.Export.Valid() && (method || held(ft.Result) || slices.ContainsFunc(ft.Params, held)) {
		return
	}
	kind := diag.KindTopLevelDeclaration
	if method {
		kind = diag.KindMethodOrCheck
	}
	c.report(env, diag.E1118.At(env.span(arg), syntax.AnnTS, kind))
}

// holdsInt reports an integer position of t outside a ref and a named type (DECISIONS 279(a)).
func holdsInt(t types.Type) bool {
	return holdsKind(t, func(u types.Type) bool { return u.Base().Kind() == types.Int })
}

// bigintPosition reports an integer or Duration position of t, through its records' and variants' fields and dependent types' branches at any depth, a ref aside; one in error is not judged (CODEGEN.md §4.1, DECISIONS 581).
func (c *checker) bigintPosition(t types.Type, seen map[types.Type]bool) bool {
	return holdsKind(t, func(u types.Type) bool {
		if k := u.Base().Kind(); k == types.Int || k == types.Duration || k == types.Error {
			return true
		}
		if fn := depFunc(u); fn != nil && !seen[u.Base()] {
			seen[u.Base()] = true
			return slices.ContainsFunc(branches(fn), func(b types.Type) bool { return c.bigintPosition(b, seen) })
		}
		return slices.ContainsFunc(c.structFields(u, seen), func(f *types.Field) bool { return c.bigintPosition(c.fieldType(f), seen) })
	})
}

// structFields are the fields of a record, an applied record, a variant's cases or a case, each type once, completed first.
func (c *checker) structFields(t types.Type, seen map[types.Type]bool) []*types.Field {
	b := t.Base()
	if a, applied := b.(*types.AppliedRecord); applied {
		b = a.Rec
	}
	if seen[b] {
		return nil
	}
	seen[b] = true
	switch x := b.(type) {
	case *types.RecordType:
		c.completeRecord(x)
		return x.Fields
	case *types.CaseType:
		c.completeCaseType(x)
		return x.Fields
	case *types.VariantType:
		c.completeVariant(x)
		var out []*types.Field
		for _, ct := range x.Cases {
			out = append(out, c.structFields(ct, seen)...)
		}
		return out
	}
	return nil
}

// holdsKind reports a position of t, outside a ref and a named type, whose type satisfies is: t itself, an optional's content,
// a list's elements, a map's keys and values, a dependent map's values.
func holdsKind(t types.Type, is func(types.Type) bool) bool {
	switch x := t.Base().(type) {
	case *types.OptionalType:
		return holdsKind(x.Elem, is)
	case *types.ListType:
		return holdsKind(x.Elem, is)
	case *types.MapType:
		return holdsKind(x.Key, is) || holdsKind(x.Value, is)
	case *types.DepMapType:
		return holdsKind(x.Value, is)
	}
	return is(t)
}

// dependsOn lists the earlier fields a field type's arguments read (TYPES.md §11).
func dependsOn(t types.Type) []int {
	var out []int
	walkArgs(t, func(a *types.Arg) {
		if a.Source == types.ArgField && len(a.Path) > 0 {
			out = append(out, a.Path[0].Index)
		}
	})
	return out
}

// walkArgs calls f on every type argument of t, through lists, maps, dependent maps and optionals.
func walkArgs(t types.Type, f func(*types.Arg)) {
	switch x := t.Base().(type) {
	case *types.TypeAppType:
		for _, a := range x.Args {
			f(a)
		}
	case *types.AppliedRecord:
		for _, a := range x.Args {
			f(a)
		}
	case *types.OptionalType:
		walkArgs(x.Elem, f)
	case *types.ListType:
		walkArgs(x.Elem, f)
	case *types.MapType:
		walkArgs(x.Key, f)
		walkArgs(x.Value, f)
	case *types.LitUnionType:
		walkArgs(x.Of, f)
	case *types.DepMapType:
		walkArgs(x.Value, f)
	}
}

// fieldInput is `input T from env "NAME"` (EVALUATION.md §11.1).
func (c *checker) fieldInput(env *env, f *types.Field, fd *syntax.FieldDecl) {
	if !fd.Input.Valid() {
		return
	}
	name := ""
	if fd.Env != nil {
		name = constText(fd.Env)
		c.info.Types[fd.Env] = types.StringType
	}
	f.Input = &types.Input{Env: name}
	if fd.Default != nil {
		c.report(env, diag.E1907.At(env.span(fd.Default), f.Name))
	}
	if fd.Env != nil && !envName.MatchString(name) {
		c.report(env, diag.E1911.At(env.span(fd.Env), name))
	}
	if !inputType(f.Type) {
		c.report(env, diag.E1910.At(env.span(fd.Type), f.Name, f.Type))
	}
	c.portable(env, f, fd.Type)
}

var envName = regexp.MustCompile(envNamePattern)

// inputType reports a type an input may have: a scalar or an enum, optional or not, refined
// by ranges, lengths and patterns only; a type in error anywhere is not judged again.
func inputType(t types.Type) bool {
	for {
		if t.Kind() == types.Error {
			return true
		}
		switch x := t.(type) {
		case *types.Alias:
			t = x.Def
		case *types.OptionalType:
			t = x.Elem
		case *types.Refined:
			if x.Where != nil || x.Asset != nil {
				return false
			}
			t = x.Of
		case types.Basic:
			return true
		case *types.EnumType:
			return true
		default:
			return false
		}
	}
}

// typeInError reports a field's own type holding the error type, a dropped refinement or a lexer error (TYPES.md §1).
func (c *checker) typeInError(expr syntax.Type, t types.Type) bool {
	if holds(t, types.Error) {
		return true
	}
	bad := false
	syntax.Inspect(expr, func(n syntax.Node) bool {
		bad = bad || c.unrefined[n] || c.lexError(n)
		return !bad
	})
	return bad
}
