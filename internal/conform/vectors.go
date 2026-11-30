package conform

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// filler fills the translated fns of one package from its test calls; ts asks for TS expectations (CONFORMANCE.md §4).
type filler struct {
	ev      Evaluator
	bag     *diag.Bag
	ts      bool
	calls   []Call
	unknown bool     // a test of the package has an error: its calls cannot be known, so no E9008
	stopped []string // the tests of the package that stopped, in declaration order: a call may lie past the stop
	errored bool     // the bags held an error before Fill: an evaluation with no outcome read a poisoned value
	methods *methodTable
}

// input is one vector before evaluation: the receiver and the structured arguments held whole, their projection, the other arguments (DECISIONS 528).
type input struct {
	full value.Value
	held []value.Value
	recv []value.Value
	args []value.Value
}

// tuple is a distinct projection of the structured inputs with the whole values of the first call that had it (CONFORMANCE.md §6.1).
type tuple struct {
	full  value.Value
	held  []value.Value
	reads []value.Value
}

// fill selects s's vectors and computes their results; structured inputs no test calls are E9008 (CONFORMANCE.md §6).
func (f *filler) fill(ctx context.Context, s *site) error {
	if !supported(s.sig) {
		return nil // ir reports E9006
	}
	calls := ownCalls(f.calls, s.obj)
	tests, tuples, err := s.tuples(calls, f.selfFn(ctx, s))
	if err != nil {
		return err
	}
	// every call counts, one that gives no tuple or vector included (CONFORMANCE.md §6.1, DECISIONS 587)
	if s.hasInputs() && len(calls) == 0 {
		f.unpassed(s)
		return nil
	}
	if !s.hasInputs() {
		tuples = []tuple{{}}
	}
	if len(tuples) == 0 {
		return nil // every call skipped (meta/decisions/log-2026-09-24.md, conform N1)
	}
	inputs, err := s.selectVectors(tests, tuples, calls)
	if err != nil {
		return err
	}
	s.fn.Vectors, err = f.expect(ctx, s, inputs)
	return err
}

// unpassed reports E9008 for s, called by no test: `stopped`, else `receiver`, else `param`; none after a broken test (CONFORMANCE.md §6.1).
func (f *filler) unpassed(s *site) {
	switch {
	case f.unknown:
	case len(f.stopped) > 0:
		diag.E9008.AtStopped(s.span(), s.label, testName(f.stopped[0]), s.pkg).Report(f.bag)
	case s.method:
		diag.E9008.AtReceiver(s.span(), s.owner, s.fn.Name, s.pkg).Report(f.bag)
	default:
		i := slices.Index(s.structured, true)
		diag.E9008.AtParam(s.span(), s.label, s.fn.Params[i].Name, s.sig.Params[i], s.pkg).Report(f.bag)
	}
}

// testName is a test's name as a String value: quoted (ERRORS.md §1.3).
type testName string

func (n testName) CanonText() string { return types.QuoteString(string(n)) }

// supported reports a signature whose every parameter is structured or has candidates (CONFORMANCE.md §6.1, §6.2).
func supported(sig *types.FuncType) bool {
	return !slices.ContainsFunc(sig.Params, func(p types.Type) bool { return !structuredType(p) && !hasCandidates(p) })
}

// ownCalls is the calls of fn, in order.
func ownCalls(calls []Call, fn check.Object) []Call {
	var out []Call
	for _, c := range calls {
		if c.Fn == fn {
			out = append(out, c)
		}
	}
	return out
}

// tuples is each test call as a vector and the distinct tuples, first seen first; a failed read or a leaf past binary32 gives neither (DECISIONS 587).
func (s *site) tuples(calls []Call, method selfFn) ([]input, []tuple, error) {
	tests := make([]input, 0, len(calls))
	var out []tuple
	seen := map[string]bool{}
	for _, c := range calls {
		reads, key, err := project(roots{recv: c.Recv, args: c.Args, types: s.sig.Params}, s.fn.Reads, method)
		if errors.Is(err, errFailedRead) || err == nil && !readsAtWidth(reads, s.fn.Reads) {
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf(fmtNamed, err, s.label)
		}
		in := s.split(c, reads)
		if argsAtWidth(c.Args, s.sig.Params) {
			tests = append(tests, in)
		}
		if s.hasInputs() && !seen[key] {
			seen[key] = true
			out = append(out, tuple{full: in.full, held: in.held, reads: reads})
		}
	}
	return tests, out, nil
}

// split is call c as an input projected to reads: its structured arguments held whole, the others its vector's.
func (s *site) split(c Call, reads []value.Value) input {
	in := input{full: c.Recv, held: make([]value.Value, len(c.Args)), recv: reads, args: slices.Clone(c.Args)}
	for i := range c.Args {
		if i < len(s.structured) && s.structured[i] {
			in.held[i], in.args[i] = c.Args[i], nil
		}
	}
	return in
}

// selectVectors is the test vectors, then each tuple's, then the fusion vectors, without repeats, the generated ones stopping at maxGenerated (CONFORMANCE.md §6.3, §6.3.1, §6.4).
func (s *site) selectVectors(tests []input, tuples []tuple, calls []Call) ([]input, error) {
	var out []input
	seen := map[string]bool{}
	keep := func(in input) (bool, error) {
		key, ok := keysOf(in.all())
		if !ok { // DECISIONS 204: ir admits no such read or parameter
			return false, fmt.Errorf(fmtNamed, ErrUnsupported, s.label)
		}
		if seen[key] {
			return false, nil
		}
		seen[key] = true
		out = append(out, in)
		return true, nil
	}
	for _, in := range tests {
		if _, err := keep(in); err != nil {
			return nil, err
		}
	}
	// kept: not dropped by §6.4 rule 3 (CONFORMANCE.md §6.3, DECISIONS 542)
	room := &capRoom{left: maxGenerated}
	for _, t := range tuples {
		if room.full() {
			break
		}
		if err := room.fill(s.generated(t, calls), keep); err != nil {
			return nil, err
		}
	}
	for _, in := range s.fusionVectors(tests, tuples, calls) { // CONFORMANCE.md §6.4 rule 4: not counted, rule 3 applies
		if _, err := keep(in); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// generated is tuple t's vectors: its non-structured parameters' candidates combined, the tuple alone when there are none (CONFORMANCE.md §6.3).
func (s *site) generated(t tuple, calls []Call) []input {
	var at []int
	var lists [][]value.Value
	var sizes []int
	for i := range s.sig.Params {
		if s.structured[i] {
			continue
		}
		l := s.candidates(i, t.reads, calls)
		at, lists, sizes = append(at, i), append(lists, l), append(sizes, len(l))
	}
	combos := combine(sizes)
	out := make([]input, len(combos))
	for n, combo := range combos {
		args := make([]value.Value, len(s.sig.Params))
		for k, idx := range combo {
			args[at[k]] = lists[k][idx]
		}
		out[n] = input{full: t.full, held: t.held, recv: t.reads, args: args}
	}
	return out
}

// call is the arguments the evaluator takes: the structured ones whole.
func (in input) call() []value.Value {
	out := slices.Clone(in.args)
	for i, h := range in.held {
		if h != nil && i < len(out) {
			out[i] = h
		}
	}
	return out
}
