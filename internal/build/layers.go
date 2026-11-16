package build

import (
	"context"
	"slices"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/project"
)

// LayerRun asks Layered for the declared layers an analysis does not activate (DECISIONS 463, 469).
type LayerRun struct {
	Pkgs  []string // the packages the run checked
	Lang  string   // the messages' language, "" for Options.Lang
	Own   bool     // compare Own's findings, an edit's re-check; else Result's, a check or a build
	Plain bool     // while layers are active, also the worlds plain canon check judges: an edit's re-check (DECISIONS 561)
}

// LayerOut is LayeredAll's result and its analyses: the inactive layers stacked on the active ones,
// and the plain worlds, the one with no layer first, then each layer alone in name order.
type LayerOut struct {
	Result  *Result
	Stacked []*Analysis
	Plain   []*Analysis
}

// layerPart is the analysis of one inactive layer.
type layerPart struct {
	layer string
	a     *Analysis
}

// Layered is res, a's result in lr.Lang, with what each inactive layer of lr.Pkgs and their imports
// finds beyond it, and the layers' analyses; res itself when there is no such layer or none adds
// (API.md E18, F7, F11; DECISIONS 463, 469).
func (a *Analysis) Layered(ctx context.Context, res *Result, lr LayerRun) (*Result, []*Analysis, error) {
	out, err := a.LayeredAll(ctx, res, lr)
	return out.Result, out.Stacked, err
}

// LayeredAll is Layered with, when lr.Plain and a's layers are active, what the plain worlds add,
// merged after the session in this order: the no-layer world, the stacked layers, then the layers
// alone (API.md E17a, E18, F11; DECISIONS 561).
func (a *Analysis) LayeredAll(ctx context.Context, res *Result, lr LayerRun) (LayerOut, error) {
	out := LayerOut{Result: res}
	parts, err := a.layerParts(ctx, lr.Pkgs, nil)
	out.Stacked = analysesOf(nil, parts)
	if err != nil {
		return out, err
	}
	base, singles, err := a.plainParts(ctx, lr)
	out.Plain = analysesOf(base, singles)
	if err != nil || (len(parts) == 0 && base == nil) {
		return out, err
	}
	whole := (*Analysis).resultWhole
	if lr.Own {
		whole = (*Analysis).ownWhole
	}
	m := newMerge(a, whole)
	if base != nil {
		m.addBase(base)
	}
	for _, p := range slices.Concat(parts, singles) {
		m.add(p.layer, p.a)
	}
	out.Result, err = m.result(ctx, res, lr.Lang)
	return out, err
}

// plainParts are, when lr.Plain and a's layers are active, the analyses of the worlds plain canon
// check judges: lr.Pkgs with no layer, then each layer they or their imports declare alone, in name
// order, over the packages importing its declarer, but the stack a analyses (DECISIONS 561).
func (a *Analysis) plainParts(ctx context.Context, lr LayerRun) (*Analysis, []layerPart, error) {
	active := a.Layers()
	if !lr.Plain || len(active) == 0 {
		return nil, nil, nil
	}
	base, err := a.r.p.WithLayers(nil).WithCache(nil).AnalyzeOnly(ctx, lr.Pkgs)
	if err != nil {
		return nil, nil, err
	}
	var same []string // a layer alone that is a's own stack is not analysed again
	if len(active) == 1 {
		same = active
	}
	singles, err := base.layerParts(ctx, lr.Pkgs, same) // in base, every declared layer is inactive
	return base, singles, err
}

// analysesOf is first, when there is one, then the analyses of parts.
func analysesOf(first *Analysis, parts []layerPart) []*Analysis {
	var out []*Analysis
	if first != nil {
		out = append(out, first)
	}
	for _, p := range parts {
		out = append(out, p.a)
	}
	return out
}

// Merged is res, a's result in lang, with what layers, analyses Layered made of a's inactive
// layers, add beyond it, Result's findings compared: a check's merge without analysing again.
func (a *Analysis) Merged(ctx context.Context, res *Result, layers []*Analysis, lang string) (*Result, error) {
	if len(layers) == 0 {
		return res, nil
	}
	parts := make([]layerPart, 0, len(layers))
	for _, la := range layers {
		if stack := la.r.p.opt.Layers; len(stack) > 0 { // each layer is stacked last (layerParts); none is no layer's
			parts = append(parts, layerPart{layer: stack[len(stack)-1], a: la})
		}
	}
	return a.mergeLayers((*Analysis).resultWhole, parts).result(ctx, res, lang)
}

// layerParts analyses each inactive layer of pkgs and their imports but skip, in name order, singly
// on the active ones, without the build cache (its lineages stay), over the packages of pkgs
// importing a declarer of the layer.
func (a *Analysis) layerParts(ctx context.Context, pkgs, skip []string) ([]layerPart, error) {
	units, active := a.Units(), a.Layers()
	var out []layerPart
	for _, layer := range inactiveLayers(units, pkgs, slices.Concat(active, skip)) {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		b := a.r.p.WithLayers(append(slices.Clone(active), layer)).WithCache(nil)
		la, err := b.AnalyzeOnly(ctx, unitNames(dependents(units, declaring(units, layer)), pkgs))
		if err != nil {
			return out, err
		}
		out = append(out, layerPart{layer: layer, a: la})
	}
	return out, nil
}

// mergeLayers is the merge of a's findings with the layers' parts, each read by whole.
func (a *Analysis) mergeLayers(whole func(*Analysis) []diag.Finding, parts []layerPart) *merge {
	m := newMerge(a, whole)
	for _, p := range parts {
		m.add(p.layer, p.a)
	}
	return m
}

// inactiveLayers are the layers pkgs of units and their imports declare that active does not
// stack, in name order.
func inactiveLayers(units []*project.Unit, pkgs, active []string) []string {
	var out []string
	for _, u := range imported(units, unitsNamed(units, pkgs)) {
		out = append(out, u.Layers...)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	return slices.DeleteFunc(out, func(l string) bool { return slices.Contains(active, l) })
}

// declaring are the names of the packages of units that declare layer.
func declaring(units []*project.Unit, layer string) []string {
	var out []string
	for _, u := range units {
		if slices.Contains(u.Layers, layer) {
			out = append(out, u.Name)
		}
	}
	return out
}

// unitsNamed are the units of units that names holds, in units' order.
func unitsNamed(units []*project.Unit, names []string) []*project.Unit {
	return slices.DeleteFunc(slices.Clone(units), func(u *project.Unit) bool { return !slices.Contains(names, u.Name) })
}

// unitNames are the names of units that keep holds, in units' order.
func unitNames(units []*project.Unit, keep []string) []string {
	var out []string
	for _, u := range units {
		if slices.Contains(keep, u.Name) {
			out = append(out, u.Name)
		}
	}
	return out
}

// frozen is the done run r as an analysis whose bags are read whole, for a merge of its own
// findings with its layers' (r is private: no other call reads it).
func (r *run) frozen() *Analysis {
	return &Analysis{r: r, wholes: r.wholeBags()}
}

// layerErrors analyses the inactive layers of the build's selection, kept on r, and counts the
// errors they add to its findings, which block code, data and the lock (API.md B1a; DECISIONS 469).
func (r *run) layerErrors(ctx context.Context) (int, error) {
	base := r.frozen()
	parts, err := base.layerParts(ctx, r.selectedNames(), nil)
	if err != nil || len(parts) == 0 {
		return 0, err
	}
	r.inactive = parts
	return base.mergeLayers((*Analysis).resultWhole, parts).addedErrors(), nil
}

// checked is r's result in Options.Lang with what its inactive layers add (DECISIONS 469).
func (r *run) checked(ctx context.Context) (*Result, error) {
	res := r.result()
	if err := r.localized(ctx, res); err != nil {
		return nil, err
	}
	if len(r.inactive) == 0 {
		return res, nil
	}
	return r.frozen().mergeLayers((*Analysis).resultWhole, r.inactive).result(ctx, res, "")
}
