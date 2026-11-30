package edit_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// errTrialRefused is a refusal the stub Recheck gives the no-layer trial.
var errTrialRefused = errors.New("refused after Apply")

// recheckStub is a Recheck that passes for a nil err, refuses for errTrialRefused, else fails with err,
// keeping each plan it is asked about.
type recheckStub struct {
	err   error
	plans []*edit.Plan
}

func (r *recheckStub) recheck(_ context.Context, p *edit.Plan) (bool, error) {
	r.plans = append(r.plans, p)
	switch {
	case r.err == nil:
		return true, nil
	case errors.Is(r.err, errTrialRefused):
		return false, nil
	}
	return false, r.err
}

// changeNames name the change kinds the trial plans hold.
var changeNames = map[edit.ChangeKind]string{edit.ChangeModified: "modified", edit.ChangeCreated: "created", edit.ChangeDeleted: "deleted"}

// changed is each change of p as its kind and path, in p's order.
func changed(p *edit.Plan) []string {
	var out []string
	for _, c := range p.Changes {
		out = append(out, changeNames[c.Kind]+" "+c.Path)
	}
	return out
}

// API.md W5, E21 (DECISIONS 474, 591): under inactive zz, Remove a:tb[one]'s `layer` gets the no-layer way
// out once the op passes Apply and Env.Recheck, AllowErrors or not; never when Recheck refuses; without
// Recheck, only with AllowErrors; a cancellation Recheck meets is Apply's error.
func TestWayOutRecheckHook(t *testing.T) {
	op := wayOp(edit.OpRemove, "a:tb[one]")
	cases := []struct {
		name    string
		hook    bool
		answer  error
		allow   bool
		way     string
		cancels bool
	}{
		{"no Recheck, AllowErrors off", false, nil, false, "", false},
		{"no Recheck, AllowErrors on", false, nil, true, edit.WayNoLayer, false},
		{"Recheck passes, AllowErrors off", true, nil, false, edit.WayNoLayer, false},
		{"Recheck passes, AllowErrors on", true, nil, true, edit.WayNoLayer, false},
		{"Recheck refuses, AllowErrors off", true, errTrialRefused, false, "", false},
		{"Recheck refuses, AllowErrors on", true, errTrialRefused, true, "", false},
		{"Recheck cancelled", true, context.Canceled, false, "", true},
	}
	for _, c := range cases {
		s := open(t, wayLaw, nil, "zz", "a")
		stub := &recheckStub{err: c.answer}
		if c.hook {
			s.env.Recheck = stub.recheck
		}
		_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}, AllowErrors: c.allow})
		if c.cancels {
			if !errors.Is(err, context.Canceled) {
				t.Errorf("%s: %v, want the cancellation", c.name, err)
			}
			continue
		}
		var ne *edit.NotEditableError
		if !errors.As(err, &ne) || ne.Reason != edit.ReasonLayer || ne.Detail != c.way {
			t.Errorf("API.md W5, %s: %v, want layer with way out %q", c.name, err, c.way)
		}
		if c.hook && (len(stub.plans) != 1 || !slices.Equal(changed(stub.plans[0]), []string{"modified a/a.canon"})) {
			t.Errorf("API.md E21, %s: Recheck asked about %d plans, want the Remove's in a/a.canon alone", c.name, len(stub.plans))
		}
	}
}

// API.md W5, E17, E18 (DECISIONS 591): the plan Recheck judges for an op refused after others is the
// whole request's with that op made without the edit layer: the layer file the Set before it created
// and the base file it changes, against the state the request started from, both packages' owner.
func TestWayOutRecheckReached(t *testing.T) {
	ops := []edit.Operation{wayOp(edit.OpSet, "a:tb[one].v"), wayOp(edit.OpRemove, "a:tb[one]")}
	s := open(t, wayLaw, nil, "zz", "a")
	stub := &recheckStub{}
	s.env.Recheck = stub.recheck
	_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: ops})
	var oe *edit.OpError
	if !errors.As(err, &oe) || oe.Index != 1 {
		t.Fatalf("Set then Remove under zz: %v, want op 1 refused", err)
	}
	want := []string{"modified a/a.canon", "created a/zz.layer.canon"}
	if len(stub.plans) != 1 || !slices.Equal(changed(stub.plans[0]), want) || !slices.Equal(stub.plans[0].Touched, []string{"a"}) {
		t.Fatalf("API.md E17: Recheck asked about %d plans, want one changing %v, touching a", len(stub.plans), want)
	}
	if got := string(stub.plans[0].Changes[1].After); got != "package a\nlayer zz\n\namend tb { one.v: 7 }\n" {
		t.Errorf("API.md E18: the layer file the trial is judged with: %q", got)
	}
}

// memberLaw is an enum with codes whose red a let holds.
var memberLaw = mapFS{
	"law/project.canon": file(projectCanon),
	"law/m/m.canon":     file("package m\n\n/// A colour.\nenum Color @codes(UInt8) {\n  red = 1\n  green = 2\n}\n\n/// The pick.\nlet pick: Color = red\n"),
}

// API.md W5, W11 (DECISIONS 591): an enum member's Retire under the edit layer zz is `layer`; Editable,
// which judges a path, gives it no way out; Apply gives "make the edit without an edit layer" only
// through the trial every op has: without Recheck only with AllowErrors, else when Recheck passes it.
func TestWayOutMemberRetire(t *testing.T) {
	op := edit.Operation{Kind: edit.OpRetire, Path: "m:Color.green"}
	s := open(t, memberLaw, nil, "zz", "m")
	e, err := s.snap.Editable(resolve(t, fixture{Snapshot: s.snap, files: s.a.Files()}, op.Path), op.Kind, "zz")
	if err != nil || e.Reason != edit.ReasonLayer || e.Way() != "" {
		t.Errorf("API.md W5: Editable of the Retire under zz: %+v (way %q), %v, want layer with no way out", e, e.Way(), err)
	}
	cases := []struct {
		name   string
		hook   bool
		answer error
		allow  bool
		way    string
	}{
		{"no Recheck, AllowErrors off", false, nil, false, ""},
		{"no Recheck, AllowErrors on", false, nil, true, edit.WayNoLayer},
		{"Recheck passes", true, nil, false, edit.WayNoLayer},
		{"Recheck refuses", true, errTrialRefused, true, ""},
	}
	for _, c := range cases {
		s := open(t, memberLaw, nil, "zz", "m")
		stub := &recheckStub{err: c.answer}
		if c.hook {
			s.env.Recheck = stub.recheck
		}
		_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}, AllowErrors: c.allow})
		var ne *edit.NotEditableError
		if !errors.As(err, &ne) || ne.Reason != edit.ReasonLayer || ne.Detail != c.way || c.hook && len(stub.plans) != 1 {
			t.Errorf("API.md W5, %s: %v (Recheck asked %d times), want layer with way out %q", c.name, err, len(stub.plans), c.way)
		}
	}
}

// errClosedStub stands for a failure of the caller's own, a closed project.
var errClosedStub = errors.New("project is closed")

// API.md W5 (DECISIONS 591): a failure Env.Recheck meets in the trial (the file system's, a closed
// project, an internal one, a cancellation) is Apply's error, as it is and named by no operation; never a
// plain `layer` refusal.
func TestWayOutRecheckFailure(t *testing.T) {
	op := wayOp(edit.OpRemove, "a:tb[one]")
	for _, fail := range []error{
		&fs.PathError{Op: "open", Path: "/law/b/b.canon", Err: fs.ErrPermission}, errClosedStub,
		fmt.Errorf("%w: no package owns it", edit.ErrInternal), context.Canceled,
	} {
		s := open(t, wayLaw, nil, "zz", "a")
		stub := &recheckStub{err: fail}
		s.env.Recheck = stub.recheck
		_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}})
		var oe *edit.OpError
		if err != fail || errors.As(err, &oe) {
			t.Errorf("API.md W5, Recheck failing with %v: Apply %v, want that failure as it is", fail, err)
		}
	}
}

// trialFault is a host whose @files method run fails with err, or, for context.Canceled, cancels the edit's
// context first, as a run the caller cancels does.
func trialFault(err error, cancel context.CancelFunc) func(*build.Analysis) wire.Host {
	return func(a *build.Analysis) wire.Host {
		return methodStub{newEvalHost(a), func(ctx context.Context) (value.Value, string, error) {
			if errors.Is(err, context.Canceled) {
				cancel()
				return nil, "", ctx.Err()
			}
			return nil, "", err
		}}
	}
}

// failedAs reports err, Apply's, the failure want as Edit returns it: one *OpError naming op i, want under it
// with no second operation named, and no `layer` refusal (API.md W5).
func failedAs(err, want error, i int) bool {
	var oe *edit.OpError
	var ne *edit.NotEditableError
	return errors.As(err, &oe) && oe.Index == i && errors.Is(oe.Err, want) && !errors.As(oe.Err, new(*edit.OpError)) && !errors.As(err, &ne)
}

// API.md W5 (DECISIONS 591): a failure the trial's own Apply meets, internal (the @files method faults) or a
// cancellation, is the request's error as Edit returns it, never a withheld way out, the operation it names
// being the one refused (Set then AddEntry under the inactive zz: op 1), named once; Recheck is not asked.
func TestWayOutTrialApplyFailure(t *testing.T) {
	set := edit.Operation{Kind: edit.OpSet, Path: "d:items[one].tag", Value: edit.Str("sea")}
	for _, c := range []struct {
		name  string
		fault error
		ops   []edit.Operation
		hook  bool
		allow bool
	}{
		{"internal, alone, no Recheck, AllowErrors on", eval.ErrMethodInternal, []edit.Operation{addTwo}, false, true},
		{"internal, after a Set, no Recheck, AllowErrors on", eval.ErrMethodInternal, []edit.Operation{set, addTwo}, false, true},
		{"internal, after a Set, Recheck, AllowErrors off", eval.ErrMethodInternal, []edit.Operation{set, addTwo}, true, false},
		{"cancelled, alone, AllowErrors on", context.Canceled, []edit.Operation{addTwo}, false, true},
		{"cancelled, after a Set, AllowErrors on", context.Canceled, []edit.Operation{set, addTwo}, false, true},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		s := open(t, methodLaw("group", "String", "tag", 0), nil, "zz", "d")
		s.env.Host = trialFault(c.fault, cancel)
		stub := &recheckStub{}
		if c.hook {
			s.env.Recheck = stub.recheck
		}
		_, err := edit.Apply(ctx, s.env, s.snap, edit.Request{Ops: c.ops, AllowErrors: c.allow})
		cancel()
		want, last := edit.ErrInternal, len(c.ops)-1
		if errors.Is(c.fault, context.Canceled) {
			want = context.Canceled
		}
		if !failedAs(err, want, last) || want != edit.ErrInternal && errors.Is(err, edit.ErrInternal) || len(stub.plans) != 0 {
			t.Errorf("API.md W5, %s: %v (Recheck asked %d times), want OpError{%d, %v}", c.name, err, len(stub.plans), last, want)
		}
	}
}

// API.md W5 (DECISIONS 591): a file system failure the trial's own Apply meets, reading the file its AddEntry
// would create, which the edit under zz never reads, is the request's error as Edit returns it, OpError{i, err};
// with no trial (no Recheck, AllowErrors off), the plain `layer` refusal.
func TestWayOutTrialApplyIO(t *testing.T) {
	set := edit.Operation{Kind: edit.OpSet, Path: "d:items[one].tag", Value: edit.Str("sea")}
	denied := &fs.PathError{Op: "read", Path: "/law/d/items/ab/two.canon", Err: fs.ErrPermission}
	for _, c := range []struct {
		name  string
		ops   []edit.Operation
		allow bool
	}{
		{"alone", []edit.Operation{addTwo}, true},
		{"after a Set", []edit.Operation{set, addTwo}, true},
		{"no trial", []edit.Operation{set, addTwo}, false},
	} {
		fsys := &failFS{mapFS: methodLaw("group", "String", "tag", 0), file: denied.Path}
		p, err := build.Open(fsys, "/law", build.Options{})
		if err != nil {
			t.Fatal(err)
		}
		a, err := p.Analyze(context.Background(), []string{"d"})
		if err != nil {
			t.Fatal(err)
		}
		fsys.err = denied
		env := edit.Env{Project: p, EditLayer: "zz", Host: hostOf}
		_, err = edit.Apply(context.Background(), env, edit.NewSnapshot(a), edit.Request{Ops: c.ops, AllowErrors: c.allow})
		last := len(c.ops) - 1
		var ne *edit.NotEditableError
		switch {
		case !c.allow && (!errors.As(err, &ne) || ne.Reason != edit.ReasonLayer || ne.Detail != ""):
			t.Errorf("API.md W5, %s: %v, want layer with no way out", c.name, err)
		case c.allow && (!failedAs(err, fs.ErrPermission, last) || errors.Is(err, edit.ErrInternal)):
			t.Errorf("API.md W5, %s: %v, want OpError{%d, %v}", c.name, err, last, denied)
		}
	}
}

// API.md W5 (DECISIONS 591): a Draft's trial is strict, its Undo built: a failure it meets there (the @files
// method placing the removed entry's Undo faults) fails the Draft, which builds no Undo of its own and plans
// without the trial.
func TestWayOutDraftTrialUndo(t *testing.T) {
	op := edit.Operation{Kind: edit.OpRemove, Path: "d:items[one]"}
	for _, hook := range []bool{false, true} {
		s := open(t, methodLaw("group", "String", "tag", 0), nil, "zz", "d")
		s.env.Host = trialFault(eval.ErrMethodInternal, nil)
		stub := &recheckStub{}
		if hook {
			s.env.Recheck = stub.recheck
		}
		_, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: []edit.Operation{op}, Draft: true})
		var ne *edit.NotEditableError
		switch {
		case !hook && (!errors.As(err, &ne) || ne.Reason != edit.ReasonLayer || ne.Detail != ""):
			t.Errorf("API.md W5, a Draft with no trial: %v, want layer with no way out", err)
		case hook && (!failedAs(err, edit.ErrInternal, 0) || len(stub.plans) != 0):
			t.Errorf("API.md W5, a Draft's trial: %v (Recheck asked %d times), want ErrInternal named by op 0", err, len(stub.plans))
		}
	}
}
