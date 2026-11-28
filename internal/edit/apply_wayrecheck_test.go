package edit_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/edit"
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

// API.md W5, X2 (DECISIONS 591): a failure Env.Recheck meets in the trial (the file system's, a closed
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
			t.Errorf("API.md X2, Recheck failing with %v: Apply %v, want that failure as it is", fail, err)
		}
	}
}
