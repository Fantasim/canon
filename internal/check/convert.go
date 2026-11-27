package check

import (
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// accept is `e ⇐ want` once e is typed s (TYPES.md §6.2).
func (c *checker) accept(env *env, e syntax.Expr, s, want types.Type) {
	s = c.adoptLiteral(e, s, want)
	want = operandWant(env, e, s, want)
	e = inner(e)
	if s.Kind() == types.Error || want.Kind() == types.Error || c.refusedNow(want) || c.dependentLiteral(env, e, s, want) {
		return
	}
	conv, ok := c.convert(s, want)
	if !ok && isIntLiteral(e) && floatTarget(want) {
		conv, ok = intToFloat(s, want), true
	}
	if !ok {
		if !c.someCaseFits(e, want) { // TYPES.md §6.6, DECISIONS 555
			c.mismatch(env, e, s, want)
		}
		return
	}
	if conv != nil {
		c.info.Conv[e] = conv
	}
	if !c.deferLiteral(env, e, want) {
		c.checkLiteral(env, e, want)
	}
}

// mismatch reports why s is not assignable to want: E3403 for an optional (or none) where its
// present form would do, E3311 for an Int where a float is expected, else E3002.
func (c *checker) mismatch(env *env, e syntax.Expr, s, want types.Type) {
	sb := s.Base()
	switch {
	case sb.Kind() == types.DepUnion || sb.Kind() == types.TypeApp:
		c.report(env, diag.E3804.At(env.span(e), want.String(), depName(s)))
	case sb.Kind() == types.None:
		c.report(env, diag.E3403.At(env.span(e), want, foundOptional(s, want)))
	case sb.Kind() == types.Optional && c.assignable(sb.(*types.OptionalType).Elem, want):
		c.report(env, diag.E3403.At(env.span(e), want, foundOptional(s, want)))
	case sb.Kind() == types.Int && isFloat32(want):
		c.report(env, diag.E3311.AtFloat32(env.span(e), env.span(e)))
	case sb.Kind() == types.Int && want.Base().Kind() == types.Float:
		c.report(env, diag.E3311.AtFloat(env.span(e), env.span(e)))
	default:
		c.report(env, diag.E3002.At(env.span(e), want, s))
	}
}

// foundOptional is E3403's found type: s when optional, else (none) want made optional (TYPES.md §6.5).
func foundOptional(s, want types.Type) types.Type {
	if s.Base().Kind() == types.Optional {
		return s
	}
	return opt(want)
}

// unbroken is t with each ref to no collection the error type it stands for (TYPES.md §1).
func (c *checker) unbroken(t types.Type) types.Type {
	u, _ := c.unbreak(t)
	return u
}

// unbreak is unbroken, and whether anything changed; t itself when nothing did.
func (c *checker) unbreak(t types.Type) (types.Type, bool) {
	switch x := t.Base().(type) {
	case *types.RefType:
		if c.noTarget(c.coll(x)) {
			return types.ErrorType, true
		}
	case *types.OptionalType:
		if e, ch := c.unbreak(x.Elem); ch {
			return &types.OptionalType{Elem: e}, true
		}
	case *types.LitUnionType:
		return c.unbreakUnion(x)
	case *types.ListType:
		if e, ch := c.unbreak(x.Elem); ch {
			return &types.ListType{Elem: e, KeyedBy: x.KeyedBy}, true
		}
	case *types.MapType:
		k, kc := c.unbreak(x.Key)
		v, vc := c.unbreak(x.Value)
		if kc || vc {
			return &types.MapType{Key: k, Value: v}, true
		}
	case *types.PairType:
		a, ac := c.unbreak(x.A)
		b, bc := c.unbreak(x.B)
		if ac || bc {
			return &types.PairType{A: a, B: b}, true
		}
	case *types.FuncType:
		return c.unbreakFunc(x)
	}
	return t, false
}

// unbreakUnion is `A | "lit"` with A unbroken: the error type when A is (TYPES.md §1, §13.2).
func (c *checker) unbreakUnion(u *types.LitUnionType) (types.Type, bool) {
	of, ch := c.unbreak(u.Of)
	switch {
	case !ch:
		return u, false
	case of.Kind() == types.Error:
		return types.ErrorType, true
	}
	return &types.LitUnionType{Of: of, Literals: u.Literals}, true
}

// inError reports a type that stands for the error type once its refs in error are (TYPES.md §1).
func (c *checker) inError(t types.Type) bool {
	return c.unbroken(t).Kind() == types.Error
}

func (c *checker) unbreakFunc(f *types.FuncType) (types.Type, bool) {
	out := &types.FuncType{Params: make([]types.Type, len(f.Params))}
	changed := false
	for i, p := range f.Params {
		q, ch := c.unbreak(p)
		out.Params[i], changed = q, changed || ch
	}
	r, ch := c.unbreak(f.Result)
	out.Result = r
	if !changed && !ch {
		return f, false
	}
	return out, true
}

// alike is static identity, key fields included, the error type its only wildcard (TYPES.md §6.1, §1).
func alike(a, b types.Type) bool {
	a, b = a.Base(), b.Base()
	switch {
	case a.Kind() == types.Error || b.Kind() == types.Error:
		return true
	case a.Kind() != b.Kind():
		return false
	}
	switch x := a.(type) {
	case *types.ListType:
		y := b.(*types.ListType)
		return x.KeyedBy == y.KeyedBy && alike(x.Elem, y.Elem)
	case *types.OptionalType:
		return alike(x.Elem, b.(*types.OptionalType).Elem)
	case *types.MapType:
		y := b.(*types.MapType)
		return alike(x.Key, y.Key) && alike(x.Value, y.Value)
	case *types.PairType:
		y := b.(*types.PairType)
		return alike(x.A, y.A) && alike(x.B, y.B)
	case *types.FuncType:
		y := b.(*types.FuncType)
		return slices.EqualFunc(x.Params, y.Params, alike) && alike(x.Result, y.Result)
	}
	return types.Identical(a, b)
}

// assignable is S ≤ E for the checker, refs resolved.
func (c *checker) assignable(s, want types.Type) bool {
	_, ok := c.convert(s, want)
	return ok
}

// isIntLiteral reports an integer literal token, parenthesized or not (TYP-10).
func isIntLiteral(e syntax.Expr) bool {
	for {
		switch x := e.(type) {
		case *syntax.IntLit:
			return true
		case *syntax.ParenExpr:
			e = x.X
		default:
			return false
		}
	}
}

// floatTarget reports a float of either width, optional or not, as an expected type.
func floatTarget(want types.Type) bool {
	return unwrap(want).Kind() == types.Float
}

// intToFloat is the conversion of an integer literal to the float want expects, at its width, wrapped when want is optional (TYPES.md §5.3).
func intToFloat(s, want types.Type) *Conversion {
	f := &Conversion{Kind: ConvIntLitToFloat, From: s, To: unwrap(want)}
	if want.Base().Kind() == types.Optional {
		return &Conversion{Kind: ConvWrap, From: s, To: want, Inner: f}
	}
	return f
}

// convert is S ≤ E with its conversion (TYPES.md §6.2).
func (c *checker) convert(s, want types.Type) (*Conversion, bool) {
	s, want = c.unbroken(s), c.unbroken(want)
	sb, wb := s.Base(), want.Base()
	switch {
	case sb.Kind() == types.Error || wb.Kind() == types.Error || sb.Kind() == types.Never:
		return nil, true
	case c.brokenRef(sb) || c.brokenRef(wb):
		return nil, true
	case sb.Kind() == types.DepUnion || sb.Kind() == types.TypeApp:
		return nil, types.Assignable(sb, wb)
	case wb.Kind() == types.Any || wb.Kind() == types.DepUnion || wb.Kind() == types.TypeApp:
		return nil, true
	case sb.Kind() == types.DepMap && wb.Kind() != types.DepMap:
		return c.convert(erasedView(sb), want)
	case types.Identical(sb, wb):
		return c.identicalConv(s, sb, want, wb)
	case wb.Kind() == types.Optional:
		return c.convertOptional(s, sb, want, wb.(*types.OptionalType))
	case sb.Kind() == types.Optional || sb.Kind() == types.None:
		return nil, false
	case sb.Kind() == types.Ref && wb.Kind() != types.Ref && types.Identical(c.coll(sb.(*types.RefType)).Elem, wb):
		return &Conversion{Kind: ConvDeref, From: s, To: want}, true
	}
	return c.convertComposite(s, sb, want, wb)
}

// convertOptional is None ≤ T?, S? ≤ T? (on a present value) and S ≤ T? (wraps).
func (c *checker) convertOptional(s, sb, want types.Type, wo *types.OptionalType) (*Conversion, bool) {
	switch x := sb.(type) {
	case *types.OptionalType:
		inner, ok := c.convert(x.Elem, wo.Elem)
		if !ok || inner == nil {
			return nil, ok
		}
		return &Conversion{Kind: ConvPresent, From: s, To: want, Inner: inner}, true
	}
	if sb.Kind() == types.None {
		return nil, true
	}
	inner, ok := c.convert(s, wo.Elem)
	if !ok {
		return nil, false
	}
	return &Conversion{Kind: ConvWrap, From: s, To: want, Inner: inner}, true
}

// convertComposite is the rows of §6.2 for refs, variants, lists, maps, pairs and unions.
func (c *checker) convertComposite(s, sb, want, wb types.Type) (*Conversion, bool) {
	switch w := wb.(type) {
	case *types.RefType:
		if sb.Kind() != types.Ref && types.Identical(sb, c.coll(w).Elem) {
			return &Conversion{Kind: ConvEntryToRef, From: s, To: want}, true
		}
	case *types.VariantType:
		if ct, ok := sb.(*types.CaseType); ok && ct.Variant == w {
			return &Conversion{Kind: ConvCaseToVariant, From: s, To: want}, true
		}
	case *types.ListType:
		return c.convertList(s, sb, want, w)
	case *types.MapType:
		return c.convertMap(s, sb, want, w)
	case *types.DepMapType:
		return c.convertDepMap(s, sb, want, w)
	case *types.PairType:
		return c.convertPair(s, sb, want, w)
	case *types.LitUnionType:
		return c.convert(s, w.Of)
	case *types.FuncType:
		f, ok := sb.(*types.FuncType)
		return nil, ok && slices.EqualFunc(f.Params, w.Params, alike) && c.assignable(f.Result, w.Result) && widthsAgree(f, w)
	}
	return nil, false
}

// convertList is `[S] ≤ [T]` element-wise, a keyed list or a table to a plain list keeping
// identities, and a list to a keyed list (its keys checked at evaluation, E3102).
func (c *checker) convertList(s, sb, want types.Type, w *types.ListType) (*Conversion, bool) {
	switch from := sb.(type) {
	case *types.TableType:
		if w.KeyedBy == nil && types.Identical(from.Elem, w.Elem) {
			return &Conversion{Kind: ConvToList, From: s, To: want}, true
		}
	case *types.ListType:
		inner, ok := c.convert(from.Elem, w.Elem)
		switch {
		case !ok:
			return nil, false
		case inner != nil || (w.KeyedBy != nil && from.KeyedBy != w.KeyedBy):
			return &Conversion{Kind: ConvElements, From: s, To: want, Inner: inner}, true
		case from.KeyedBy != nil && w.KeyedBy == nil:
			return &Conversion{Kind: ConvToList, From: s, To: want}, true
		}
		return nil, true
	}
	return nil, false
}

func (c *checker) convertMap(s, sb, want types.Type, w *types.MapType) (*Conversion, bool) {
	from, ok := sb.(*types.MapType)
	if !ok {
		return nil, false
	}
	key, okK := c.convert(from.Key, w.Key)
	val, okV := c.convert(from.Value, w.Value)
	if !okK || !okV {
		return nil, false
	}
	if key == nil && val == nil {
		return nil, true
	}
	return &Conversion{Kind: ConvElements, From: s, To: want, Key: key, Inner: val}, true
}

// convertDepMap is `{K: V} ≤` a dependent map over `ref C` when `K ≤ ref C`; each value is
// checked at evaluation against its computed type (E3802); another dependent map converts as
// its erased view (DECISIONS 408).
func (c *checker) convertDepMap(s, sb, want types.Type, w *types.DepMapType) (*Conversion, bool) {
	from, ok := erasedView(sb).(*types.MapType)
	if !ok {
		return nil, false
	}
	key, okK := c.convert(from.Key, &types.RefType{Target: w.Coll})
	if !okK {
		return nil, false
	}
	return &Conversion{Kind: ConvElements, From: s, To: want, Key: key}, true
}

func (c *checker) convertPair(s, sb, want types.Type, w *types.PairType) (*Conversion, bool) {
	from, ok := sb.(*types.PairType)
	if !ok {
		return nil, false
	}
	a, okA := c.convert(from.A, w.A)
	b, okB := c.convert(from.B, w.B)
	if !okA || !okB {
		return nil, false
	}
	if a == nil && b == nil {
		return nil, true
	}
	return &Conversion{Kind: ConvElements, From: s, To: want, Key: a, Inner: b}, true
}
