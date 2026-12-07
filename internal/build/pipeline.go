package build

import (
	"context"
	"errors"
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/conform"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/i18n"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/load"
	"github.com/fantasim/canonlang/internal/lock"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/rules"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/verify"
	viewrules "github.com/fantasim/canonlang/internal/views/rules"
)

// run is one pass of phases 1 to 7 over a snapshot (EVALUATION.md §1).
type run struct {
	p         *Project
	rootMade  string          // the consumer root's directory --only-root may create (DECISIONS 343)
	declared  *project.Layout // the roots where project.canon places them, made on first use
	s         *snapshot
	selected  []*project.Unit
	orphans   []project.Orphan // the selected orphan directories: findings only, no package (DECISIONS 353)
	loaded    []*project.Unit  // the selected packages and their imports
	cps       []*check.Package // the selected packages, in package order
	bags      check.Bags
	fold      check.Folder
	folds     eval.Folds // phase 2's folds, which Analyze's cause re-run makes again (cause.go)
	prog      *check.Program
	opt       eval.Options // the evaluator's: the project budget, the active layers
	ev        *eval.Evaluator
	host      *evalHost
	assets    *assets
	vix       *verify.Index // built once, shared by every verifier of the run
	rix       *rules.Index  // idem, for the check runners
	order     []eval.Root   // the forced set, in order (EVALUATION.md §2.1)
	locks     []*lockState
	ir        []*ir.Package
	causes    bool                    // Analyze: the evaluator logs what poisons each root (Analysis.Cause)
	texts     map[string]*i18n.Result // phase 2's catalogues and translations, every package's
	failed    checkRuns               // stages C and D's failed named checks (VIEWMODEL.md J15)
	ownReads  *driverReads            // drivers read over the run's own program, once a model needs it
	wideReads *driverReads            // drivers read over the drivers-only program, idem
	cached    bool                    // phase 2 goes through the project's cache: the run's own program
	epoch     uint64                  // the cache's epoch of the program, 0 for none (IMPLEMENTATION-PLAN §7.6)
	memoized  bool                    // the evaluator replays the cache's memo, and so logs no cause
	runner    *rules.Runner           // stages C and D's
	w         *runWrites              // its staging token and what its writes read (stage.go), made on first use
	renames   []dirRename             // the directories the write gives their declared spelling, top-down (DECISIONS 377)
	refused   []eval.StableAmendment  // what canon test's worlds refused, reported by the run (LOCK.md §6.1)
	inactive  []layerPart             // a build's analyses of the layers it does not activate (layerErrors)
}

// prepare is phase 1: the snapshot parsed, the selection with its imports, the layers checked.
func (p *Project) prepare(ctx context.Context, selectors []string) (*run, error) {
	s, err := p.load(ctx)
	if err != nil {
		return nil, err
	}
	selected, orphans, err := project.Select(s.units, s.orphan, selectors)
	if err != nil {
		return nil, err
	}
	loaded := withStudio(s.units, imported(s.units, selected), s.proj.Studio.Path)
	if err := p.checkLayers(s, loaded); err != nil {
		return nil, err
	}
	return &run{p: p, s: s, selected: selected, orphans: orphans, loaded: loaded, bags: s.bagsOf(loaded), cached: true}, nil
}

// prepareOnly is prepare of exactly the packages pkgs names, an unknown name left out and none
// for none, with their imports and the studio when they use it; an active layer is judged against
// the layer headers of every scanned package, a layer amending only its own (API.md E17a, E1909).
func (p *Project) prepareOnly(ctx context.Context, pkgs []string) (*run, error) {
	s, err := p.load(ctx)
	if err != nil {
		return nil, err
	}
	var selected []*project.Unit
	for _, u := range s.units {
		if slices.Contains(pkgs, u.Name) {
			selected = append(selected, u)
		}
	}
	if err := p.checkLayers(s, s.units); err != nil {
		return nil, err
	}
	loaded := withStudio(s.units, imported(s.units, selected), s.proj.Studio.Path)
	return &run{p: p, s: s, selected: selected, loaded: loaded, bags: s.bagsOf(loaded), cached: true}, nil
}

// analyze runs phases 2 to 7: check, then stages A to E (EVALUATION.md §1).
func (r *run) analyze(ctx context.Context) error {
	if err := r.check(ctx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil { // a program checked in part is never evaluated
		return err
	}
	return r.evaluate(ctx)
}

// interrupted is ctx's error once cancelled, else err: the interrupt is reported (IMPLEMENTATION-PLAN §4.8).
func interrupted(ctx context.Context, err error) error {
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	return err
}

// evaluate runs phases 3 to 7 over the checked program: stages A to E (EVALUATION.md §1).
func (r *run) evaluate(ctx context.Context) error {
	return interrupted(ctx, r.stages(ctx))
}

// stages is evaluate's work, stage by stage.
func (r *run) stages(ctx context.Context) error {
	r.stageA(ctx)
	if err := r.stageB(ctx); err != nil {
		return err
	}
	if err := r.stagesCD(ctx); err != nil {
		return err
	}
	if err := r.stageE(ctx); err != nil {
		return err
	}
	if r.host.refused() { // an unsupported load leaves values no emit may meet (DECISIONS 37, 196)
		return r.host.failure(r.s.set, r.prog)
	}
	free := r.errorFree()
	r.collide(free) // DECISIONS 355
	if err := r.binLimits(free); err != nil {
		return err
	}
	if err := r.feedback(ctx, free); err != nil { // DECISIONS 341
		return err
	}
	r.reportStableAmendments()
	r.host.loader.FinishDefines() // once every stage has forced its loads (WIRE.md §6.8)
	if err := ctx.Err(); err != nil {
		return err
	}
	return r.host.failure(r.s.set, r.prog)
}

// check is phase 2: resolve and type-check the loaded packages (EVALUATION.md §1).
func (r *run) check(ctx context.Context) error {
	r.opt = eval.Options{Budget: r.s.proj.Budget, Layers: r.p.opt.Layers}
	if err := r.phase2(ctx); err != nil {
		return err
	}
	r.dirConflicts()
	project.CheckTierImports(r.s.proj, r.loaded, r.s.units, r.s.bag)
	r.checkViews(ctx)
	return nil
}

// phase2 resolves and type-checks the loaded packages into r.bags, through the Checker seam if set.
func (r *run) phase2(ctx context.Context) error {
	r.fold = eval.NewFolder(r.bags, r.opt)
	defer func() { r.folds = eval.FoldsOf(r.fold) }()
	files := filesOf(r.loaded)
	switch {
	case r.p.opt.Checker != nil:
		r.prog = r.p.opt.Checker(ctx, r.s.proj, files, r.bags)
	case r.cached && r.s.gen != nil:
		in := checkInput{proj: r.s.proj, key: keyOf(r.s, r.opt.Layers), files: files, bags: r.bags, fold: r.fold}
		r.prog, r.epoch = r.s.gen.check(ctx, r.p.cache, in)
	default:
		r.prog = check.Check(ctx, r.s.proj, files, r.bags, r.fold)
	}
	if r.prog == nil {
		return internal(errNoProgram)
	}
	return nil
}

// checkViews runs phase 2's static view and translation checks (EVALUATION.md §1 row 2, DECISIONS 221).
func (r *run) checkViews(ctx context.Context) {
	ev := r.emitsView()
	studio := r.s.proj.Studio.Path
	viewrules.Check(ctx, r.prog, r.bags, studio, ev)
	r.texts = i18n.CheckWith(r.prog, r.s.proj, r.bags, ev, r.badCache())
}

// emitsView is the selected packages that declare `emit view` (I18N.md W1, VIEWMODEL.md N4).
func (r *run) emitsView() map[string]bool {
	out := map[string]bool{}
	for _, cp := range r.prog.Packages {
		if r.selects(cp.Path) && hasEmitView(cp.Files) {
			out[cp.Path] = true
		}
	}
	return out
}

// newHost is the run's host and evaluator, reporting into bags: stage A's, or canon test's.
func (r *run) newHost(bags check.Bags) {
	r.vix, r.rix = r.indexes()
	r.host = &evalHost{prog: r.prog, bags: bags, index: r.vix, fold: r.fold, sites: r.loadSites()}
	r.host.loader = &load.Loader{FS: r.p.fs, Layout: r.s.layout, Set: r.s.set}
	if g := r.s.gen; g != nil {
		r.host.loader.Parse, r.host.loader.Headers = g.json.parse, &g.headers
	}
	r.ev = eval.New(r.prog, r.host, bags, r.opt)
	if !r.ev.UseFolder(r.fold) { // one counter per invocation, phase 2's folds on it (DECISIONS 104)
		r.host.errs = append(r.host.errs, internal(errTwoCounts))
	}
	r.host.ev = r.ev
	r.assets = &assets{fs: r.p.fs, layout: r.s.layout, host: r.host, dirs: map[string]dirListing{}}
	r.host.assets = r.assets
	r.host.verifier = verify.NewShared(r.vix, r.ev, bags, r.assets)
}

// indexes is the verification and check indexes of the run's program, built once per run: the
// one place the cache's per-file index caches plug in.
func (r *run) indexes() (*verify.Index, *rules.Index) {
	if g := r.s.gen; g != nil {
		return g.vix.Index(r.prog), g.rix.Index(r.prog)
	}
	return verify.NewIndex(r.prog), rules.NewIndex(r.prog)
}

// stageA forces the selected packages' consts and lets, then what phase 2's folds read (EVALUATION.md §2.1).
func (r *run) stageA(ctx context.Context) {
	r.newHost(r.bags)
	if r.epoch != 0 {
		r.ev.UseMemo(r.p.cache.memo, r.epoch) // IMPLEMENTATION-PLAN §7.6 NFR-02
		r.host.verifier.UseMemo()
		r.memoized = true
	}
	if r.causes && !r.memoized {
		r.ev.LogCauses() // API.md R6; a memoized run's causes are logged apart (cause.go)
	}
	r.forceSelected(ctx)
	// EVALUATION.md §1, DECISIONS 331: what the broken records and variants left unevaluated.
	eval.ReportSilenced(r.prog, r.cps, r.bags)
	for _, root := range r.folds.Reads() { // item 3: charged again, a value already forced is not (§12.2)
		r.ev.Force(ctx, root)
	}
}

// forceSelected is items 1 and 2 of EVALUATION.md §2.1, kept in r.order for stage C (§8.1).
func (r *run) forceSelected(ctx context.Context) {
	for _, cp := range r.prog.Packages {
		if !r.selects(cp.Path) {
			continue
		}
		r.cps = append(r.cps, cp)
		for _, obj := range cp.Decls {
			if obj.Kind() == check.ObjConst || obj.Kind() == check.ObjLet {
				root := eval.Root{Pkg: cp.Path, Name: obj.Name()}
				r.order = append(r.order, root)
				r.ev.Force(ctx, root)
			}
		}
	}
}

// selectedNames are the selected packages' names, in name order.
func (r *run) selectedNames() []string {
	names := make([]string, len(r.selected))
	for i, u := range r.selected {
		names[i] = u.Name
	}
	return names
}

// selects reports a selected package.
func (r *run) selects(pkg string) bool {
	return project.UnitIndex(r.selected, pkg) >= 0
}

// loads reports a package the run loaded: a selected one, an import of one, or the studio's.
func (r *run) loads(pkg string) bool {
	return project.UnitIndex(r.loaded, pkg) >= 0
}

// stageB verifies what stage A evaluated, then the codes, then compares the locks (LOCK.md §4.5).
func (r *run) stageB(ctx context.Context) error {
	r.ev.BeginVerification(ctx)
	if err := r.verifyCodes(); err != nil {
		return err
	}
	if err := r.compareLocks(ctx); err != nil {
		return err
	}
	r.checkUnits(ctx)
	return nil
}

// checkUnits reports an unknown unit name against the studio's evaluated `units` (EVALUATION.md §1 row 4, VIEWMODEL.md G16).
func (r *run) checkUnits(ctx context.Context) {
	studio := r.s.proj.Studio.Path
	if studio == "" {
		return
	}
	units, _ := r.ev.Force(ctx, eval.Root{Pkg: studio, Name: syntax.StudioUnits})
	viewrules.CheckUnits(ctx, r.prog, r.bags, studio, units)
}

// verifyCodes checks every @codes enum of every loaded package once (TYPES.md §8.1).
func (r *run) verifyCodes() error {
	return r.verifyCodesBy(r.host.verifier)
}

// verifyCodesBy is verifyCodes through vr, reporting into its bags.
func (r *run) verifyCodesBy(vr *verify.Verifier) error {
	for _, cp := range r.prog.Packages {
		for _, obj := range cp.Decls {
			if obj.Kind() != check.ObjTypeName || r.prog.Info.Broken[obj] {
				continue
			}
			if _, err := vr.Codes(obj); err != nil {
				return internal(err)
			}
		}
	}
	return nil
}

// stagesCD runs the instance checks, then the package checks (EVALUATION.md §8).
func (r *run) stagesCD(ctx context.Context) error {
	r.failed.prog = r.prog
	runner := rules.NewShared(r.rix, checks{Evaluator: r.ev, failed: &r.failed}, r.bags)
	if r.memoized {
		runner.UseMemo(r.alone()) // IMPLEMENTATION-PLAN §7.6 NFR-02
	}
	r.runner = runner
	for _, root := range r.order {
		if v, ok := r.ev.Force(ctx, root); ok {
			if err := runner.Instances(ctx, root, v); err != nil {
				return internal(err)
			}
		}
	}
	r.checkNames()
	for _, cp := range r.cps {
		if err := runner.Names(cp); err != nil {
			return internal(err)
		}
		if err := runner.Tests(cp); err != nil {
			return internal(err)
		}
		if err := runner.Package(ctx, cp); err != nil {
			return internal(err)
		}
	}
	return nil
}

// stageE precomputes the export fns, validates the emits, then computes the vectors, in check and build alike (EVALUATION.md §1, §2.3, DECISIONS 37).
func (r *run) stageE(ctx context.Context) error {
	r.ir = ir.Build(ctx, ir.Input{
		Program: r.prog, Project: r.s.proj, Selected: r.selectedNames(), Bags: r.bags, Host: irHost{r}, Fold: r.fold, Units: r.s.units,
	})
	if err := untranslated(r.ir); err != nil {
		return err
	}
	err := conform.Fill(ctx, r.prog, r.ir, conformer{r}, r.bags)
	if err == nil {
		return nil
	}
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	if len(r.host.loads) > 0 { // an unsupported load explains an evaluation without an outcome (DECISIONS 196)
		return r.host.failure(r.s.set, r.prog)
	}
	return errors.Join(internal(err), r.host.failure(r.s.set, r.prog))
}

// reportStableAmendments has lock report the amendments the evaluator refused (LOCK.md §6.1).
func (r *run) reportStableAmendments() {
	r.reportRefused(r.ev.StableAmendments())
}

// reportRefused has lock report each refused amendment of as (LOCK.md §6.1).
func (r *run) reportRefused(as []eval.StableAmendment) {
	for _, a := range as {
		lock.ReportLayer(lock.LayerAmendment{Layer: a.Layer, Table: a.Table, Field: a.Field, Span: a.Span}, r.s.bag(a.Pkg))
	}
}

// Own is Result without the errors of the packages a only imports: the selected packages' findings
// and the project's own, what an edit's re-check reports (API.md E18).
func (a *Analysis) Own() *Result {
	r := a.r
	bags := make([]*diag.Bag, len(r.selected))
	for i, u := range r.selected {
		bags[i] = r.s.bag(u.Name)
	}
	res := a.res
	out := &Result{Packages: slices.Clone(res.Packages), Revision: res.Revision}
	out.Findings = Findings{Files: res.Files, Summary: collect(r.s.set, r.s.own, bags...).Summary}
	out.Summary = out.Summary.Merge(orphanSummary(r.orphanBags()))
	out.List = a.ownOf(res.List)
	return out
}

// ownOf is the findings of list that Own keeps: the selected packages', the selected orphan
// bags' and the project's own.
func (a *Analysis) ownOf(list []diag.Finding) []diag.Finding {
	keep := map[string]bool{"": true}
	for _, u := range a.r.selected {
		keep[u.Name] = true
	}
	for _, o := range a.r.orphans {
		keep[o.Name] = true
	}
	var out []diag.Finding
	for _, f := range list {
		if keep[f.Package] {
			out = append(out, f)
		}
	}
	return out
}

// result is the findings of the selected packages and of the project itself, with the errors
// of the imported packages, which block the build (API.md R2, DECISIONS 196).
func (r *run) result() *Result {
	res := &Result{Revision: r.s.revision()}
	bags := make([]*diag.Bag, len(r.selected))
	for i, u := range r.selected {
		res.Packages = append(res.Packages, u.Name)
		bags[i] = r.s.bag(u.Name)
	}
	res.Findings = collect(r.s.set, r.s.own, bags...)
	res.addOrphans(r.orphanBags())
	for _, u := range r.loaded {
		if !slices.Contains(r.selected, u) {
			res.addErrors(r.s.bag(u.Name))
		}
	}
	return res
}
