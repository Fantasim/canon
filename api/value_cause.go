package canon

import (
	"slices"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// cause explains why root has no value, from evaluation, else from the checker that broke it,
// either way in the call's language (rules R6, R6a; DECISIONS 345).
func (s *snapshot) cause(root eval.Root) ([]Finding, error) {
	c, err := s.a.CauseIn(s.ctx, root, s.lang)
	if err != nil || len(c) > 0 {
		return fromDiag(s.a.Files(), c), err
	}
	obj := s.object(root)
	if obj == nil {
		return nil, nil
	}
	broken, err := s.a.InOrder(s.ctx, s.brokenBy(s.a.Source(), obj, map[check.Object]bool{}), s.lang)
	if err != nil {
		return nil, err
	}
	return fromDiag(s.a.Files(), broken), nil
}

// object is the let or const root names.
func (s *snapshot) object(root eval.Root) check.Object {
	for _, pkg := range s.a.Program().Packages {
		if pkg.Path != root.Pkg {
			continue
		}
		for _, obj := range pkg.Decls {
			if obj.Name() == root.Name && (obj.Kind() == check.ObjLet || obj.Kind() == check.ObjConst) {
				return obj
			}
		}
	}
	return nil
}

// brokenBy is the errors of list inside obj's declaration, its active layers' amendments and
// the whole of a broken active layer file amending it (API.md R6, DECISIONS 556 (D-LAYERCAUSE));
// with none there, those of the broken declarations it names, the dependency that broke it.
func (s *snapshot) brokenBy(list []diag.Finding, obj check.Object, seen map[check.Object]bool) []diag.Finding {
	seen[obj] = true
	nodes := s.sources(obj)
	scope := append(slices.Clone(nodes), s.brokenLayers(obj)...)
	var own []diag.Finding
	for _, f := range list {
		if f.Severity == diag.Error && slices.ContainsFunc(scope, func(n located) bool { return n.holds(f.Span) }) {
			own = append(own, f)
		}
	}
	if len(own) > 0 {
		return own
	}
	var out []diag.Finding
	for _, d := range s.brokenNames(nodes) {
		if !seen[d] {
			out = append(out, s.brokenBy(list, d, seen)...)
		}
	}
	return out
}

// located is a node and the file it is in.
type located struct {
	f *syntax.File
	n syntax.Node
}

func (l located) holds(sp source.Span) bool {
	outer := l.f.Span(l.n)
	return sp.File == outer.File && outer.Start <= sp.Start && sp.End <= outer.End
}

// sources are obj's declaration and, for a let, the amend blocks of its active layers (EVALUATION.md §9.3).
func (s *snapshot) sources(obj check.Object) []located {
	var out []located
	if obj.File() != nil {
		out = append(out, located{obj.File(), obj.Decl()})
	}
	for _, pkg := range s.a.Program().Packages {
		if pkg.Path == obj.Pkg() {
			out = append(out, s.amends(pkg, obj)...)
		}
	}
	return out
}

// amends are the amend blocks of obj in pkg's files of an active layer.
func (s *snapshot) amends(pkg *check.Package, obj check.Object) []located {
	var out []located
	for _, f := range pkg.Files {
		if f.Layer != nil && slices.Contains(s.layers, f.Layer.Name) {
			out = append(out, s.layerBlocks(f, obj)...)
		}
	}
	return out
}

// layerBlocks are f's blocks amending obj, or all of them when f is broken (rule R6, DECISIONS 514).
func (s *snapshot) layerBlocks(f *syntax.File, obj check.Object) []located {
	info := s.a.Program().Info
	amends := s.amendsObj(f, obj)
	var out []located
	for _, blk := range f.Amends {
		if info.NameUses[blk.Target] == obj || amends && info.Broken[info.Defs[f.Layer]] {
			out = append(out, located{f, blk})
		}
	}
	return out
}

// amendsObj is whether f holds a block amending obj.
func (s *snapshot) amendsObj(f *syntax.File, obj check.Object) bool {
	info := s.a.Program().Info
	return slices.ContainsFunc(f.Amends, func(blk *syntax.AmendBlock) bool { return info.NameUses[blk.Target] == obj })
}

// brokenLayers are the broken active layer files holding a block amending obj, each whole.
func (s *snapshot) brokenLayers(obj check.Object) []located {
	info := s.a.Program().Info
	var out []located
	for _, pkg := range s.a.Program().Packages {
		if pkg.Path != obj.Pkg() {
			continue
		}
		for _, f := range pkg.Files {
			if f.Layer != nil && slices.Contains(s.layers, f.Layer.Name) && info.Broken[info.Defs[f.Layer]] && s.amendsObj(f, obj) {
				out = append(out, located{f, f})
			}
		}
	}
	return out
}

// brokenNames are the broken declarations the nodes name, in source order; the let an amend block
// targets is not one (DECISIONS 514).
func (s *snapshot) brokenNames(nodes []located) []check.Object {
	info := s.a.Program().Info
	var out []check.Object
	targets := map[syntax.Node]bool{}
	for _, l := range nodes {
		syntax.Inspect(l.n, func(n syntax.Node) bool {
			if blk, ok := n.(*syntax.AmendBlock); ok {
				targets[blk.Target] = true
			}
			if o := info.ObjectOf(n); o != nil && !targets[n] && info.Broken[o] && !slices.Contains(out, o) {
				out = append(out, o)
			}
			return true
		})
	}
	return out
}
