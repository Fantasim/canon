package edit

import (
	"context"
	"errors"
	"slices"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// Recheck reports a plan of W5's no-layer trial passing what Apply's caller checks after it (API.md E21);
// its error is a failure, no refusal (I/O, a closed project, an internal one, a cancellation), returned as it
// is, never changed: the plan names its operation as the request does, so one a failure names is the op refused.
type Recheck func(context.Context, *Plan) (bool, error)

// sessionView is the session's own view of the state a base edit plans on with no layer: its
// project, layers active, and its analysis of the state at generation gen (API.md W10).
type sessionView struct {
	project *build.Project
	snap    *Snapshot
	host    wire.Host
	layers  []string // the active ones, in stack order
	gen     int
}

// newPlanner is the applier of an edit against base. A base edit while layers are active plans its
// writes, typing, defaults and Undo on the state analyzed with no layer, what the base file holds,
// and keeps the session to judge each operation's verdict (API.md W8, W10, V1; EDIT-MATERIALIZE).
func newPlanner(ctx context.Context, env Env, base *Snapshot) (*applier, error) {
	if env.EditLayer != "" || len(base.a.Layers()) == 0 {
		return newApplier(ctx, env, base), nil
	}
	bare := env
	bare.Project = env.Project.WithLayers(nil)
	if bare.Scope == nil {
		bare.Scope = base.a.Selected()
	}
	an, err := bare.Project.AnalyzeOnly(ctx, bare.Scope)
	if err != nil {
		return nil, asIO(err)
	}
	a := newApplier(ctx, bare, NewSnapshot(an))
	a.session = &sessionView{project: env.Project, snap: base, host: env.Host(base.a), layers: base.a.Layers()}
	return a, nil
}

// judged is op's judge on res and its W5 refusal, Apply trying the no-layer way out itself for an op whose
// refusal it reports (asked; a cascade's own drop is not); the third result is a failure that trial meets.
func (a *applier) judged(res resolution, op Operation, asked bool) (*judge, error, error) {
	j := a.judgeOp(res, op.Kind)
	if !asked {
		return j, a.editable(j), nil
	}
	var trial error
	j.noLayer = func() bool {
		ok, err := a.passesWithoutLayer(op)
		if trial == nil {
			trial = err
		}
		return ok
	}
	refused := a.editable(j)
	return j, refused, trial
}

// passesWithoutLayer reports op, made alone without the edit layer from the state reached, with the request's
// AllowErrors, passing Apply, then Env.Recheck on the whole request's files (reached); without Recheck, never
// without AllowErrors (W5; DECISIONS 462, 474, 591). A failure the trial meets is returned (trialError).
func (a *applier) passesWithoutLayer(op Operation) (bool, error) {
	if a.recheck == nil && !a.allowErrors {
		return false, nil
	}
	env := a.env
	env.EditLayer, env.Project = "", env.Project.Over(a.overlay())
	plan, err := Apply(a.ctx, env, a.snap, Request{Ops: []Operation{op}, AllowErrors: a.allowErrors})
	if failure(err) {
		return false, a.trialFailure(err)
	}
	if passed := err == nil; !passed || a.recheck == nil {
		return passed, nil
	}
	if plan, err = a.reached(plan); err != nil {
		return false, err
	}
	plan.asked = a.askedAt(op, plan.asked)
	ok, err := a.recheck(a.ctx, plan)
	if err != nil {
		return false, &trialError{err: err}
	}
	return ok, nil
}

// askedAt is trial, the trial plan's one operation op, named as the request names it, op a.step: an operation
// a failure of its Undo the re-check meets names is the one refused (API.md W5, E22); the slots before name none.
func (a *applier) askedAt(op Operation, trial asked) asked {
	ops := make([]Operation, a.step+1)
	ops[a.step] = op
	paths := map[int]string{}
	if p, ok := trial.paths[0]; ok {
		paths[a.step] = p
	}
	trial.ops, trial.paths = ops, paths
	return trial
}

// failure reports err, the trial's inner Apply's, a failure Edit would return, no refusal that withholds the
// way out: the file system's, a cancellation or an internal one (API.md W5; DECISIONS 591).
func failure(err error) bool {
	return fatal(err) || errors.Is(err, ErrInternal)
}

// trialFailure is err, a failure the trial's own Apply of operation a.step met, as Edit returns it (API.md W5):
// an *OpError in it, that Apply's own, names its one operation, index 0, so it is named again by a.step.
func (a *applier) trialFailure(err error) error {
	var oe *OpError
	if errors.As(err, &oe) {
		oe.Index = a.step
	}
	return &trialError{err: err}
}

// sessionNow is the session's analysis of the current state, analyzed again once the files change.
func (a *applier) sessionNow() (*sessionView, error) {
	v := a.session
	if v.snap != nil && v.gen == a.gen {
		return v, nil
	}
	an, err := v.project.Over(a.overlay()).AnalyzeOnly(a.ctx, a.selected)
	if err != nil {
		return nil, asIO(err)
	}
	v.snap, v.host, v.gen = NewSnapshot(an), a.env.Host(an), a.gen
	return v, nil
}

// activeLayers are the layers the session activates, in stack order: the session's, or the edit's own analysis's.
func (a *applier) activeLayers() ([]string, error) {
	if a.session == nil {
		return a.snap.a.Layers(), nil
	}
	v, err := a.sessionNow()
	if err != nil {
		return nil, err
	}
	return v.snap.a.Layers(), nil
}

// layerSide is the scope's current state analyzed under the active layers and layer stacked last, as
// sessionNow analyzes it, without the build cache (the session's lineages stay): the side a rename's
// key tokens are judged on for a layer the session does not activate (API.md E12, E17a; DECISIONS 463, 652).
func (a *applier) layerSide(layer string) (refSide, error) {
	project := a.env.Project
	if a.session != nil {
		project = a.session.project
	}
	active, err := a.activeLayers()
	if err != nil {
		return refSide{}, err
	}
	stacked := project.WithLayers(append(slices.Clone(active), layer)).WithCache(nil)
	an, err := stacked.Over(a.overlay()).AnalyzeOnly(a.ctx, a.selected)
	if err != nil {
		return refSide{}, asIO(err)
	}
	return refSide{a: a, snap: NewSnapshot(an)}, nil
}

// sessionVerdict is op's refusal as the session judges its path, layers active: the rows a layer
// decides (`layered`, a Move a layer's position names) and all others, as Editable gives them; nil
// for a path the session does not resolve, whose resolution the base plan reports (E21).
func (a *applier) sessionVerdict(op Operation, p Path) error {
	v, err := a.sessionNow()
	if err != nil {
		return err
	}
	res, ok := v.snap.resolves(p)
	if !ok {
		return a.prefixVerdict(v.snap, p, op)
	}
	j := v.snap.judge(res, op.Kind, "")
	j.ctx, j.draft = a.ctx, a.draft // a Draft's Undo-only rows judged on the session too (V13; DECISIONS 474)
	return a.editable(j)
}

// prefixVerdict is the `layered` refusal of the deepest prefix of p the session resolves, for a
// path below a value an active layer replaced whole, which lacks it (API.md W10: the ancestor
// rule); when none resolves, lineVerdict's; nil when not layered: the base plan judges the rest.
func (a *applier) prefixVerdict(s *Snapshot, p Path, op Operation) error {
	for n := range slices.Backward(p.Segs) {
		res, ok := s.resolves(Path{Package: p.Package, Root: p.Root, Segs: p.Segs[:n]})
		if !ok {
			continue
		}
		j := s.judge(res, op.Kind, "")
		j.ctx = a.ctx
		if layeredRow(j) == ReasonLayered {
			return &NotEditableError{Reason: ReasonLayered, Layer: j.blockedBy()}
		}
		return nil
	}
	if a.replaying && a.recheckOwns(p) {
		return nil // a root the edit leaves uncomputed is the re-check's (E19; DECISIONS 273)
	}
	return s.lineVerdict(p)
}

// recheckOwns reports an inverse at p the replay leaves to E19 or 273: without AllowErrors, or when
// the base also computes no p's root; with AllowErrors, a layer's line in error that its Undo would
// meet refuses the edit `layered` (API.md E22, W10; DECISIONS 466).
func (a *applier) recheckOwns(p Path) bool {
	return !a.allowErrors || a.snap.unvalued(p.String())
}

// lineVerdict is the `layered` refusal of an active layer with a line on, above or below p, whose
// root the session does not compute: a layer whose line is in error still states the path (W10).
func (s *Snapshot) lineVerdict(p Path) error {
	if x, ok := s.layerOnPath(p); ok {
		return &NotEditableError{Reason: ReasonLayered, Layer: x}
	}
	return nil
}

// layerOnPath is layerOn of p's root, false when s has no such let.
func (s *Snapshot) layerOnPath(p Path) (string, bool) {
	r, err := s.lookup(Path{Package: p.Package, Root: p.Root})
	if err != nil || r.enum != nil {
		return "", false
	}
	return s.layerOn(r, Path{Package: r.pkg.Path, Root: r.obj.Name(), Segs: p.Segs}.String())
}

// resolves is p read in s, false when s does not resolve it or it names an enum member.
func (s *Snapshot) resolves(p Path) (resolution, bool) {
	res, err := s.open(p)
	return res, err == nil && res.root.enum == nil
}

// sessionDefault reports v, the base's evaluated default (setsDefault), the default the session
// gives the field at path, read in the session's record with its own host; true when there is no
// session, false where the session gives none (DECISIONS 793).
func (a *applier) sessionDefault(path string, v value.Value) bool {
	if a.session == nil {
		return true
	}
	s, err := a.sessionNow()
	p, perr := Parse(path)
	if err != nil || perr != nil {
		return false
	}
	res, err := s.snap.open(p)
	if err != nil {
		return false
	}
	rec, f, ok := fieldAt(res)
	if !ok || !hasDefault(f) {
		return false
	}
	d, ok := (&applier{ctx: a.ctx, host: s.host}).defaultOf(withField(rec, f.Index, nil), f.Index)
	return ok && d.CanonText() == v.CanonText()
}

// checkedUndo is ops, the inverses E23 lists, verified (verifiedUndo) and replayed (undoReplayed): where no Undo is found for
// a ref no text names (DECISIONS 790), the refusal is that inverse's own.
func (a *applier) checkedUndo(ops []Operation, touched []string) ([]Operation, error) {
	undo, err := a.verifiedUndo(ops, touched)
	switch {
	case err == nil:
		if err := a.undoReplayed(undo); err != nil {
			return nil, err
		}
		return undo, undoPrints(undo)
	case a.beside && errors.Is(err, errUndoUnverified):
		if refused := a.undoReplayed(ops); refused != nil {
			return nil, refused
		}
	}
	return nil, err
}

// undoReplayed refuses an edit whose Undo would be refused (API.md E22), with that refusal, where an active layer may block it,
// it writes a ref beside a literal of its text or takes away a key a word names (keysFree; DECISIONS 790): the Undo is planned as
// this edit is, each inverse judged, by the session under layers, in the state those before it leave (DECISIONS 466, 273).
func (a *applier) undoReplayed(undo []Operation) error {
	if !a.beside && (a.session == nil || !a.layerBlockable(undo)) {
		return nil
	}
	if err := a.settle(); err != nil {
		return err
	}
	over := a.overlay()
	env := a.env
	env.Project = env.Project.Over(over)
	b := newApplier(a.ctx, env, a.snap)
	b.selected = a.selected
	if a.session != nil {
		b.session = &sessionView{project: a.session.project.Over(over), layers: a.session.layers}
	}
	b.replaying, b.allowErrors, b.uncovered = true, a.allowErrors, a.uncovered
	return b.replay(undo, a.snap)
}

// replay applies undo's inverses in turn as the replaying a, the first refusal named by its path;
// without AllowErrors, one on a root result, the edit's, has no value of is the re-check's (E19).
func (a *applier) replay(undo []Operation, result *Snapshot) error {
	for i, op := range undo {
		a.step = i
		err := a.operation(op)
		switch {
		case err == nil:
		case !a.allowErrors && result.unvalued(op.Path):
			return nil
		default:
			return undoLine(op.Path, err)
		}
	}
	return nil
}

// unvalued reports a path whose root, a let or const, has no value in s; false for a path naming
// none, or a RenameName's name.
func (s *Snapshot) unvalued(path string) bool {
	p, err := Parse(path)
	if err != nil {
		return false
	}
	root := Path{Package: p.Package, Root: p.Root}
	if r, err := s.lookup(root); err != nil || r.enum != nil {
		return false
	}
	_, valued := s.resolves(root)
	return !valued
}
