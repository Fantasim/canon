package conform

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// expect evaluates each vector, in TS mode too when asked; each cut vector is one E9009 and leaves s none (CONFORMANCE.md §6.5; meta/decisions/log-2026-09-24.md).
func (f *filler) expect(ctx context.Context, s *site, inputs []input) ([]*ir.Vector, error) {
	out := make([]*ir.Vector, 0, len(inputs))
	cut := false
	for n, in := range inputs {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf(fmtCanceled, err)
		}
		v, ok, err := f.vector(ctx, s, in, n+1)
		if errors.Is(err, errPoisonedRead) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !ok {
			cut = true
			continue
		}
		out = append(out, v)
	}
	if cut {
		return nil, nil
	}
	return out, nil
}

// vector is vector number n's expectations; false when an evaluation of it was cut.
func (f *filler) vector(ctx context.Context, s *site, in input, n int) (*ir.Vector, bool, error) {
	c := Call{Fn: s.obj, Recv: in.full, Args: in.call()}
	v := &ir.Vector{Recv: in.recv, Args: in.args}
	native, err := f.outcome(ctx, s, c, Mode{Steps: stepCap})
	if err != nil || f.cut(s, native, n, in) {
		return nil, false, err
	}
	if v.Want, v.Code, err = f.settle(native, s); err != nil || !f.ts {
		return v, true, err
	}
	ts, err := f.outcome(ctx, s, c, Mode{Steps: stepCap, TS: true})
	if err != nil || f.cut(s, ts, n, in) {
		return nil, false, err
	}
	v.TSWant, v.TSCode, err = f.settle(ts, s)
	return v, true, err
}

// outcome is call c's outcome in mode m: a lookup's stage-E cell when every argument lies in its domain (in TypeScript mode, and is a safe integer), else the evaluator's, which a lookup gives as its entry check's code (CONFORMANCE.md §6, DECISIONS 530 (D-INTLOOKUP)).
func (f *filler) outcome(ctx context.Context, s *site, c Call, m Mode) (Outcome, error) {
	if cell, ok := cellAt(s.table, c.Args); ok && (!m.TS || !slices.ContainsFunc(c.Args, tsUnsafe)) {
		return Outcome{Value: cell}, nil
	}
	return f.evaluate(ctx, c, m)
}

// evaluate is c's outcome in mode m, or the context's error when it ended during the evaluation.
func (f *filler) evaluate(ctx context.Context, c Call, m Mode) (Outcome, error) {
	o := f.ev.Evaluate(ctx, c, m)
	if err := ctx.Err(); err != nil {
		return Outcome{}, fmt.Errorf(fmtCanceled, err)
	}
	return o, nil
}

// cut reports E9009 at vector n, whose inputs are in, for an evaluation a limit cut short, and whether it was.
func (f *filler) cut(s *site, o Outcome, n int, in input) bool {
	switch o.Exceeded {
	case StepLimit:
		diag.E9009.AtSteps(s.span(), int64(n), s.label, in.list(), stepCap).Report(f.bag)
		return true
	case DepthLimit:
		diag.E9009.AtDepth(s.span(), int64(n), s.label, in.list()).Report(f.bag)
		return true
	case NoLimit:
	}
	return false
}

// all is the vector's inputs in order: the projected structured inputs, then the other arguments.
func (in input) all() []value.Value {
	out := append([]value.Value(nil), in.recv...)
	for _, a := range in.args {
		if a != nil {
			out = append(out, a)
		}
	}
	return out
}

// list is all as a list value, which E9009 shows as its `inputs` (CONFORMANCE.md §6.5, ERRORS.md E9009).
func (in input) list() *value.List {
	return &value.List{T: &types.ListType{}, Elems: in.all()}
}

// settle is an outcome as a vector holds it: the code of its first error, else its value.
func (f *filler) settle(o Outcome, s *site) (value.Value, diag.Code, error) {
	switch {
	case o.Code != "":
		return nil, o.Code, nil
	case o.Value == nil:
		return nil, "", f.noOutcome(s.label)
	}
	return o.Value, "", nil
}

// noOutcome is an evaluation of what label names with no outcome: a poisoned read once an error is reported, else internal (meta/decisions/log-2026-09-24.md, build wiring review).
func (f *filler) noOutcome(label string) error {
	if f.errored {
		return errPoisonedRead
	}
	return fmt.Errorf(fmtNamed, ErrNoOutcome, label)
}

// selfFn reads a precomputed method of self's or a structured parameter's record or case on its own cap: a code or a limit skips the call (meta/decisions/log-2026-09-24.md, conform N1; DECISIONS 528 (D-STRUCTVEC)), no outcome is internal (DECISIONS 204).
func (f *filler) selfFn(ctx context.Context, s *site) selfFn {
	return func(root value.Value, name string) (value.Value, error) {
		obj := f.methods.of(root, name)
		if obj == nil {
			return nil, nil
		}
		o, err := f.evaluate(ctx, Call{Fn: obj, Recv: root}, Mode{Steps: stepCap})
		if err != nil {
			return nil, err
		}
		switch {
		case o.Code != "" || o.Exceeded != NoLimit:
			return nil, errFailedRead
		case o.Value == nil && f.errored:
			return nil, errFailedRead // skipped as a failed read: no vector, still a call (build wiring review)
		case o.Value == nil:
			return nil, f.noOutcome(s.label + ownerSep + name)
		}
		return o.Value, nil
	}
}
