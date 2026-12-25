package edit

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/value"
)

// linePath is a path below a value, as an amend line names it (EVALUATION.md 9.2).
type linePath []*syntax.AmendSegment

// layerReach is what the active layers change where a value an edit writes stands: for each of their lines at
// or below it, the rest of the line's path, empty for one giving the value itself or a value holding it
// (DECISIONS 793).
type layerReach struct {
	s     *Snapshot // the state whose files hold the lines
	root  rootRef   // the root they amend
	lines []linePath
	now   func() (depFrame, bool) // the frame of the value at a cursor as the layers leave it (frameNow), nil inside it
}

// layersOver are the active layers whose lines meet what the edit writes, in stack order: every one for a
// base edit, those stacked after the edit layer for its own.
func (a *applier) layersOver() []string {
	if a.session != nil {
		return a.session.layers
	}
	active := a.snap.a.Layers()
	i := slices.Index(active, a.env.EditLayer)
	if a.env.EditLayer == "" || i < 0 {
		return nil
	}
	return active[i+1:]
}

// reachAt is what the active layers change at the value at cursor k, nil when no layer is over the edit's.
func (x *opCtx) reachAt(k int) *layerReach {
	k = min(k, len(x.res.Steps))
	layers, root := x.a.layersOver(), x.res.root
	if len(layers) == 0 || root.obj == nil || root.enum != nil {
		return nil
	}
	r := &layerReach{s: x.a.stateOf(root.pkg), root: root, now: func() (depFrame, bool) { return x.frameNow(k) }}
	for _, layer := range layers {
		for _, l := range linePaths(root, layer) {
			if rest, ok := r.s.restAt(l, x.res, k); ok {
				r.lines = append(r.lines, rest)
			}
		}
	}
	return r
}

// frameNow is frameAt in the session's state, a ref followed there; false where the session has no value there, and for an edit
// layer's edit.
func (x *opCtx) frameNow(k int) (depFrame, bool) {
	if x.a.session == nil {
		return depFrame{}, false
	}
	now, err := x.a.sessionNow()
	if err != nil {
		return depFrame{}, false
	}
	res, err := now.snap.openText(x.pathAt(k))
	if err != nil {
		return depFrame{}, false
	}
	return (&opCtx{a: &applier{ctx: x.a.ctx, host: now.host}, res: res}).frameAt(k), true
}

// reachFrame is a frame holding only what the active layers change at the value at cursor k.
func (x *opCtx) reachFrame(k int) depFrame {
	return depFrame{reach: func() *layerReach { return x.reachAt(k) }}
}

// reachTo is a frame holding only what the active layers change at path, read in the edit's base.
func (a *applier) reachTo(path string) depFrame {
	return depFrame{reach: func() *layerReach {
		if len(a.layersOver()) == 0 {
			return nil
		}
		res, err := a.base.openText(path)
		if err != nil {
			return nil
		}
		return (&opCtx{a: a, res: res}).reachAt(len(res.Steps))
	}}
}

// stateOf is the state pkg was analyzed in: the current one, else the edit's base.
func (a *applier) stateOf(pkg *check.Package) *Snapshot {
	if slices.Contains(a.snap.pkgs, pkg) {
		return a.snap
	}
	return a.base
}

// linePaths are the paths of layer's lines on root r, in source order.
func linePaths(r rootRef, layer string) []linePath {
	var out []linePath
	for _, f := range layerFiles(r.pkg, layer) {
		for _, b := range f.Amends {
			if b.Target == nil || b.Target.Name != r.obj.Name() {
				continue
			}
			for _, it := range b.Items {
				out = append(out, it.Path)
			}
		}
	}
	return out
}

// restAt is the rest of line path l from the value at cursor k of res, empty for a line naming that value or
// one holding it; false when l leads elsewhere. A key read from a name in scope may name any item
// (DECISIONS 318), but gives none whole for sure.
func (s *Snapshot) restAt(l linePath, res resolution, k int) (linePath, bool) {
	n := min(len(l), k)
	for i, seg := range l[:n] {
		scoped := s.scopedSegs(l[i : i+1])
		if scoped && len(l) <= k || !scoped && !s.segMatches(seg, res, i) {
			return nil, false
		}
	}
	return l[n:], true
}

// at is r at st, a child of the value c r stands at.
func (r *layerReach) at(c value.Value, st Step) *layerReach {
	if r == nil {
		return nil
	}
	out := &layerReach{s: r.s, root: r.root}
	for _, l := range r.lines {
		if len(l) == 0 {
			continue
		}
		scoped := r.s.scopedSegs(l[:1])
		if scoped && len(l) > 1 || !scoped && r.s.segNames(l[0], c, st) {
			out.lines = append(out.lines, l[1:])
		}
	}
	return out
}

// item is fr, the frame of collection c, for what the layers change at its i-th item.
func (fr depFrame) item(c value.Value, i int) depFrame {
	around := fr.reach
	fr.reach = func() *layerReach {
		e := children(c)[i]
		return around().at(c, Step{Seg: e.seg, Value: e.v})
	}
	return fr
}

// fieldStep is the step into field i of rec.
func fieldStep(rec *value.Record, i int) Step {
	return Step{Seg: Seg{Kind: SegField, Name: fieldsOf(rec.T)[i].Name}, Value: rec.Fields[i]}
}

// copied reports v, the value r stands at, given by a spread or a name from another let or a constant: a line inside it
// re-derives none of its defaults (EVALUATION.md 9.3; DECISIONS 486). One of a JSON file is, where r's root loads none.
func (r *layerReach) copied(v value.Value) bool {
	p := provOf(v)
	for p != nil && p.Via != nil && (p.Kind == value.ProvSpread || p.Kind == value.ProvDefault) {
		p = p.Via
	}
	switch {
	case p == nil:
		return false
	case p.Kind == value.ProvJSON:
		return !r.loads()
	case p.Kind != value.ProvLiteral || r.s.files[p.Span.File] == nil:
		return false
	}
	from := r.s.declaring(r.s.files[p.Span.File], p.Span)
	return len(from) > 0 && from[0].obj != r.root.obj
}

// loads reports a load in the source of r's root.
func (r *layerReach) loads() bool {
	entry := func(it item) bool { return loads(braceOf(it.node)) }
	return loads(initializer(r.root.obj.Decl())) || slices.ContainsFunc(r.s.entryDecls(r.root), entry)
}

// whole reports a line giving the value r stands at: nothing the edit writes there is left.
func (r *layerReach) whole() bool {
	return slices.ContainsFunc(r.lines, func(l linePath) bool { return len(l) == 0 })
}
