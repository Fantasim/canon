package edit

import (
	"errors"
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/value"
)

// amendedLet is a let by its package and name, as an amend line's head names one of its package.
type amendedLet struct {
	pkg, name string
}

// layerStuck is why joined by the first inactive layer, in name order, amending a let the key tokens read
// through and refusing, stacked last, a ref why lacks: `computed`, naming it (API.md E12, E17a, W10; DECISIONS
// 652); a world with a root uncomputed is the re-check's (E18, E19), unless AllowErrors (DECISIONS 499).
func (a *applier) layerStuck(res resolution, why stuckRefs, plan *refList) (stuckRefs, error) {
	if a.replaying {
		return why, nil // an inverse is judged as the session judges it (E22)
	}
	layers, err := a.amendingLayers(res, plan)
	if err != nil {
		return why, err
	}
	for _, layer := range layers {
		side, err := a.layerSide(layer)
		if err != nil {
			return why, err
		}
		got, err := side.layerJudge(res.Canonical, plan)
		switch {
		case errors.Is(err, ErrNoValue) && a.ctx.Err() == nil && !a.allowErrors:
		case err != nil:
			return why, err
		default:
			if joined := why.joined(got, layer); len(joined.all()) > len(why.all())+1 {
				return joined, nil // beyond why's refs, the layer's own note
			}
		}
	}
	return why, nil
}

// joined is s with o's refs and shared paths, o found with layer stacked last, which Detail names
// after them: a `computed` refusal unless s already has its reason (DECISIONS 464, 652).
func (s stuckRefs) joined(o stuckRefs, layer string) stuckRefs {
	s.refs = slices.Concat(s.refs, o.refs)
	s.shared = slices.Concat(s.shared, o.shared)
	s.reason = blame(s.reason, ReasonComputed)
	s.under = layer
	return s
}

// layerJudge is what refuses renaming the entry at path on s, a layer's side: judge's verdict on its
// refs when s reads the entry the base states, or one standing for it; else, the layer lacking it,
// the entry's path for any key token of plan s still reads, which no longer reaches it (DECISIONS 574, 652).
func (s refSide) layerJudge(path string, plan *refList) (stuckRefs, error) {
	p, err := Parse(path)
	if err != nil {
		return stuckRefs{}, err
	}
	if res, ok := s.snap.resolves(p); ok && s.snap.basedEntry(res.Target) {
		l, err := s.snap.refsOf(s.a.ctx, res.Resolved)
		if err != nil || l == nil {
			return stuckRefs{}, err
		}
		out, _ := s.judge(l)
		return out, nil
	}
	if plan != nil && slices.ContainsFunc(plan.refs, func(r Ref) bool { return plan.token(r) && s.readsToken(r) }) {
		return stuckRefs{shared: []string{path}}, nil
	}
	return stuckRefs{}, nil
}

// token reports r a key token of l the rename rewrites: a value, a key or a name in code, not computed.
func (l *refList) token(r Ref) bool {
	return !l.computed[r] && (r.Kind == RefValue || r.Kind == RefKey || r.Kind == RefCode)
}

// basedEntry reports v, an entry read in s, the one the base states or one standing for it: a copy
// an amendment made of it, or a line's value replacing it in its own place, never an entry of a
// collection a line replaced whole (DECISIONS 486, 574).
func (s *Snapshot) basedEntry(v value.Value) bool {
	return slices.ContainsFunc(standsFor(s, v, 0), func(old value.Value) bool { return !s.stackStated(old) })
}

// readsToken reports s's world reading r, a key token of the plan: a name in code outside the files
// of a layer s does not stack, or a value or map entry whose place s takes from no layer's text.
func (s refSide) readsToken(r Ref) bool {
	if r.Kind == RefCode {
		f := s.a.snap.files[r.Span.File] // r's span is the plan's
		return f == nil || !inactiveLayer(f, s.snap.a.Layers())
	}
	res, err := s.snap.openText(r.Package + packageMark + r.Path)
	return err == nil && !s.snap.stackStated(res.Target)
}

// stackStated reports v stated by a layer s stacks.
func (s *Snapshot) stackStated(v value.Value) bool {
	return slices.ContainsFunc(s.a.Layers(), func(x string) bool { return s.statedBy(v, x) })
}

// amendingLayers are the declared layers the session does not activate, in name order, one of whose
// amend lines names a let the rename's key tokens may read through (API.md E12, E17a; DECISIONS 652);
// none, and no let walked, when every layer the scope declares is active (NFR-01).
func (a *applier) amendingLayers(res resolution, plan *refList) ([]string, error) {
	active, err := a.activeLayers()
	if err != nil || !a.snap.inactiveDeclared(active) {
		return nil, err
	}
	lets := a.snap.readLets(res, plan)
	var out []string
	for _, pkg := range a.snap.pkgs {
		for _, f := range pkg.Files {
			if inactiveLayer(f, active) && layerAmendsAny(f, pkg.Path, lets) {
				out = append(out, f.Layer.Name)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// inactiveDeclared reports a layer file of a package of s that active does not stack.
func (s *Snapshot) inactiveDeclared(active []string) bool {
	return slices.ContainsFunc(s.pkgs, func(pkg *check.Package) bool {
		return slices.ContainsFunc(pkg.Files, func(f *syntax.File) bool { return inactiveLayer(f, active) })
	})
}

// inactiveLayer reports f a layer file whose layer active does not stack.
func inactiveLayer(f *syntax.File, active []string) bool {
	return f.FileKind == syntax.FileLayer && f.Layer != nil && !slices.Contains(active, f.Layer.Name)
}

// layerAmendsAny reports an amend line of f, a layer file of package pkg, whose head names a let of lets.
func layerAmendsAny(f *syntax.File, pkg string, lets map[amendedLet]bool) bool {
	return slices.ContainsFunc(f.Amends, func(b *syntax.AmendBlock) bool {
		return b.Target != nil && lets[amendedLet{pkg: pkg, name: b.Target.Name}]
	})
}

// readLets are the lets a rename's key tokens may read the target through: the target's root let,
// the let or declaration holding each ref of plan, and every let they read, transitively: a static
// superset of the lets the base evaluation's history holds (DECISIONS 489, 652).
func (s *Snapshot) readLets(res resolution, plan *refList) map[amendedLet]bool {
	w := &letWalk{s: s, lets: map[amendedLet]bool{}, seen: map[check.Object]bool{}}
	w.queue = append(w.queue, res.root.obj)
	if plan != nil {
		for _, r := range plan.refs {
			w.holder(r)
		}
	}
	for len(w.queue) > 0 {
		o := w.queue[0]
		w.queue = w.queue[1:]
		w.visit(o)
	}
	return w.lets
}

// letWalk is readLets' walk: the lets met, the objects already walked and those still to walk.
type letWalk struct {
	s     *Snapshot
	lets  map[amendedLet]bool
	seen  map[check.Object]bool
	queue []check.Object
}

// holder queues the root let a value or key ref r states, and walks the declaration holding r.
func (w *letWalk) holder(r Ref) {
	if root, ok := w.s.refRoot(r); ok {
		w.queue = append(w.queue, root)
	}
	f := w.s.files[r.Span.File]
	if f == nil {
		return
	}
	for _, d := range f.Decls {
		if sp := f.Span(d); sp.Start <= r.Span.Start && r.Span.End <= sp.End {
			w.names(d)
		}
	}
}

// refRoot is the let or constant whose value holds the value or map entry r states; false for a name in code.
func (s *Snapshot) refRoot(r Ref) (check.Object, bool) {
	if r.Path == "" {
		return nil, false
	}
	p, err := Parse(r.Package + packageMark + r.Path)
	if err != nil {
		return nil, false
	}
	root, err := s.lookup(Path{Package: p.Package, Root: p.Root})
	return root.obj, err == nil && root.enum == nil
}

// visit notes o when it is a let, and queues every object its declaration names.
func (w *letWalk) visit(o check.Object) {
	if o == nil || w.seen[o] || o.Decl() == nil {
		return
	}
	w.seen[o] = true
	if o.Kind() == check.ObjLet {
		w.lets[amendedLet{pkg: o.Pkg(), name: o.Name()}] = true
	}
	w.names(o.Decl())
}

// names queues every object an identifier of n names.
func (w *letWalk) names(n syntax.Node) {
	syntax.Inspect(n, func(x syntax.Node) bool {
		switch id := x.(type) {
		case *syntax.IdentExpr:
			w.queue = append(w.queue, w.s.info.Uses[id])
		case *syntax.Ident:
			w.queue = append(w.queue, w.s.info.NameUses[id])
		}
		return true
	})
}
