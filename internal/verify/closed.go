package verify

import (
	"slices"

	"github.com/fantasim/canonlang/internal/types"
)

// closedCtx is what an application inside a type may read: the binders the type binds around it,
// and the parameters of the type function whose result holds it, nil outside one.
type closedCtx struct {
	binders []string
	fn      *types.TypeFunc
}

// closedness is what closedIn found of a type: closed, and applying a type function.
type closedness struct {
	closed, applies bool
}

// chargeable reports t closed and applying a type function, so a visit at t reads nothing of the
// env it starts in and a later place may reuse it by charging its steps (DECISIONS 654).
func (w *walker) chargeable(t types.Type) bool {
	c, ok := w.closedTypes[t]
	if !ok {
		if w.closedTypes == nil {
			w.closedTypes = map[types.Type]closedness{}
		}
		c = w.closedIn(t, closedCtx{})
		w.closedTypes[t] = c
	}
	return c.closed && c.applies
}

// closedIn is the closedness of t read in cx: scalars, enums and Never, through layers, lists,
// maps and dependent maps to closed applications; anything else, nil included, is not closed.
func (w *walker) closedIn(t types.Type, cx closedCtx) closedness {
	switch x := t.(type) {
	case types.Basic, *types.EnumType:
		return closedness{closed: true}
	case *types.Alias:
		return w.closedIn(x.Def, cx)
	case *types.Refined:
		return w.closedIn(x.Of, cx)
	case *types.OptionalType:
		return w.closedIn(x.Elem, cx)
	case *types.LitUnionType:
		return w.closedIn(x.Of, cx)
	case *types.ListType:
		if x.KeyedBy != nil {
			return closedness{}
		}
		return w.closedIn(x.Elem, cx)
	case *types.MapType:
		return both(w.closedIn(x.Key, cx), w.closedIn(x.Value, cx))
	case *types.PairType:
		return both(w.closedIn(x.A, cx), w.closedIn(x.B, cx))
	case *types.DepMapType:
		cx.binders = append(slices.Clip(cx.binders), x.Binder)
		return w.closedIn(x.Value, cx)
	case *types.TypeAppType:
		return closedness{closed: w.closedApp(x, cx), applies: true}
	}
	return closedness{closed: t == types.NeverType}
}

// both is the closedness of a type made of a and b.
func both(a, b closedness) closedness {
	return closedness{closed: a.closed && b.closed, applies: a.applies || b.applies}
}

// closedApp reports app under a binder of the type or in a type function's result, reading only
// those binders or that function's own parameters, of a function whose every result is closed.
func (w *walker) closedApp(app *types.TypeAppType, cx closedCtx) bool {
	if len(cx.binders) == 0 && cx.fn == nil {
		return false
	}
	for _, a := range app.Args {
		switch {
		case a.Source == types.ArgKey && slices.Contains(cx.binders, a.Binder):
		case a.Source == types.ArgParam && cx.fn != nil && slices.Contains(cx.fn.Params, a.Param):
		default:
			return false
		}
	}
	return w.closedFn(app.Fn)
}

// closedFn reports every result fn computes closed in fn's own parameters; a function met again
// while its results are read is not closed.
func (w *walker) closedFn(fn *types.TypeFunc) bool {
	if c, ok := w.closedFns[fn]; ok || fn == nil {
		return c
	}
	if w.closedFns == nil {
		w.closedFns = map[*types.TypeFunc]bool{}
	}
	w.closedFns[fn] = false
	c := true
	for _, r := range types.Branches(fn) {
		c = c && w.closedIn(r, closedCtx{fn: fn}).closed
	}
	w.closedFns[fn] = c
	return c
}
