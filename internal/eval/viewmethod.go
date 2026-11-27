package eval

import (
	"context"
	"errors"
	"maps"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// ViewMethod is View for the parameterless method a view's member item names, on self (VIEWMODEL.md §3.3, L21).
func (e *Evaluator) ViewMethod(ctx context.Context, name *syntax.Ident, self *value.Record) (value.Value, bool) {
	if e.info == nil || name == nil {
		return nil, false
	}
	v, _, err := e.Method(ctx, e.info.NameUses[name], self)
	return v, err == nil && v != nil
}

// Method is fn() run free on self: its value, its first finding's code or "", and why it gave
// no value; the caller refuses the run on err != nil || code != "" (API.md N2, X2).
func (e *Evaluator) Method(ctx context.Context, fn check.Object, self *value.Record) (value.Value, string, error) {
	if err := e.runnable(ctx, fn, self); err != nil {
		return nil, "", err
	}
	defer e.phase8(check.Bags{})()
	e.flush(context.WithoutCancel(ctx)) // what an earlier call left unverified, its findings not this run's
	capture, bugs := diag.NewBag(e.files(), fn.Pkg()), len(e.bugs)
	e.aside = e.captureAll(capture)
	r := e.newRun(ctx, charge{pkg: fn.Pkg()}, fn.File())
	r.free, r.fr.self = true, self
	v := r.invokeFn(fnCall{obj: fn, self: self, args: []value.Value{}})
	if err := e.methodErr(r, v, bugs); err != nil {
		return nil, firstCode(capture), err
	}
	return v, firstCode(capture), nil
}

// runnable is nil for a sound method without parameters, on a record, under a live context; a broken one never runs.
func (e *Evaluator) runnable(ctx context.Context, fn check.Object, self *value.Record) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if e.prog == nil || e.info == nil || fn == nil || self == nil || fn.Kind() != check.ObjMethod {
		return ErrNotRunnable
	}
	if d, ok := fn.Decl().(*syntax.FnDecl); !ok || len(d.Params) != 0 {
		return ErrNotRunnable
	}
	if e.broken(fn) { // EVALUATION.md §1; log-2026-09-29 M4 U9b-r
		return ErrNotRunnable
	}
	return nil
}

// methodErr is why run r gave no value v: an internal error met past the first bugs, the
// context's error, the free count reached, else a finding or a poisoned read; nil for a value.
func (e *Evaluator) methodErr(r *run, v value.Value, bugs int) error {
	switch {
	case len(e.bugs) > bugs:
		return errors.Join(append([]error{ErrMethodInternal}, e.bugs[bugs:]...)...)
	case v != nil && !r.failed:
		return nil
	case r.ctx.Err() != nil:
		return r.ctx.Err()
	case r.freeSteps >= e.budget:
		return ErrMethodBudget
	}
	return ErrMethodFailed
}

// captureAll sends every package's findings to bag.
func (e *Evaluator) captureAll(bag *diag.Bag) check.Bags {
	out := make(check.Bags, len(e.prog.Packages))
	for _, p := range e.prog.Packages {
		out[p.Path] = bag
	}
	return out
}

// firstCode is the code of bag's first finding, "" for none.
func firstCode(bag *diag.Bag) string {
	if fs := bag.Findings(); len(fs) > 0 {
		return string(fs[0].Code)
	}
	return ""
}

// BoundParams is a copy of the arguments bound to rec, nil for none (TYPES.md §11.1).
func (e *Evaluator) BoundParams(rec *value.Record) map[*types.Param]value.Value {
	return maps.Clone(e.boundParams(rec))
}
