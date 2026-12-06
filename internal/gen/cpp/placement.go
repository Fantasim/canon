package cppgen

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
)

// detailPure is one pure function of §2.7 step (4): a translated method's, or a split package fn's (ir.PublicApart), under its name in detail.
type detailPure struct {
	fn     *ir.ExportFn
	name   string
	item   string // its T3 comment's type, or the package of a package fn
	caller string // who calls it beside the conformance test, in its T3 comment
}

// detailPures are the pure functions in detail, the methods' in declaration order then the split package fns' (CODEGEN.md §2.7 step (4), §5.10; DECISIONS 524 (D-STRUCTPARAM), 644 (D-FNRESULT)).
func (g *gen) detailPures() []detailPure {
	var out []detailPure
	for _, m := range g.methods {
		out = append(out, detailPure{fn: m.fn, name: g.pl.PureName(g.className(m.class), m.fn), item: m.class.canonName(), caller: ir.PureCallerMethod})
	}
	for _, fn := range g.pkgFns {
		if name := g.pl.SplitPureName(fn); name != "" {
			out = append(out, detailPure{fn: fn, name: name, item: g.p.Name, caller: ir.PureCallerFn})
		}
	}
	return out
}

// takesPure reports a package-level fn without a structured parameter: its public function takes the pure parameter types and passes them unconverted, only its result converting (CODEGEN.md §5.10; DECISIONS 530 (D-INTLOOKUP), 644 (D-FNRESULT)).
func (g *gen) takesPure(fn *ir.ExportFn) bool {
	return !ir.HasStructured(fn) && slices.Contains(g.pkgFns, fn)
}

// calleeName is the function a translated body calls for fn: a split package fn's pure function in detail, which computes at the pure types (CONFORMANCE.md §2.2; DECISIONS 644 (D-FNRESULT)), else fn's own.
func (g *gen) calleeName(fn *ir.ExportFn) string {
	if pure := g.pl.SplitPureName(fn); pure != "" {
		return detailPrefix + pure
	}
	return g.pl.FnName(fn)
}

// splitProtos declare in detail the pure function of each split package fn a translated body calls, so that a pure function defined before it may call it (CONFORMANCE.md §2.2; DECISIONS 644 (D-FNRESULT)).
func (g *gen) splitProtos() {
	for _, fn := range g.pkgFns {
		if name := g.pl.SplitPureName(fn); name != "" && g.called(fn) {
			leave := g.enter(fn.Name)
			g.h.printf(protoFormat, g.pureSignature(name, fn))
			leave()
		}
	}
}

// pureDecls are §2.7 step (4)'s pure functions: one with a record result declared, to be defined after the hooks it builds through, the others defined here.
func (g *gen) pureDecls() {
	g.splitProtos()
	for _, d := range g.detailPures() {
		leave := g.enter(d.item + qnameSep + d.fn.Name)
		if d.fn.File == "" {
			g.fail(fmt.Errorf("%w: translated fn %s without its source file", ErrMalformed, g.at))
		}
		g.h.blank()
		if recordResult(d.fn) {
			g.h.printf(protoFormat, g.pureSignature(d.name, d.fn))
		} else {
			g.h.printf(translatedDocText, g.p.Dir+pathSep+d.fn.File, d.item, d.fn.Name, d.caller)
			g.pureFn(d.name, d.fn)
		}
		leave()
	}
}

// deferredDefs are §2.7 step (5)'s definitions after the hooks and the value accessors: the pure functions with a record result, then the translated methods whose signature names a record, variant or ref, declared in their class (CODEGEN.md §2.7; ADR-0027 §5.7).
func (g *gen) deferredDefs() {
	var pures []detailPure
	for _, d := range g.detailPures() {
		if recordResult(d.fn) {
			pures = append(pures, d)
		}
	}
	if len(pures) > 0 {
		g.h.line(detailOpen)
		for _, d := range pures {
			leave := g.enter(d.item + qnameSep + d.fn.Name)
			g.h.blank()
			g.h.printf(translatedDocText, g.p.Dir+pathSep+d.fn.File, d.item, d.fn.Name, d.caller)
			g.pureFn(d.name, d.fn)
			leave()
		}
		g.h.line(detailClose)
		g.h.blank()
	}
	wrote := false
	for _, m := range g.methods {
		if !namesClass(m.fn) {
			continue
		}
		leave := g.enter(m.class.canonName() + qnameSep + m.fn.Name)
		owner := g.className(m.class)
		params, body := g.publicCall(m.fields, m.fn, detailPrefix+g.pl.PureName(owner, m.fn))
		g.h.printf("inline %s %s::%s(%s) const { return %s; }\n", g.storage(m.fn.Result), owner, g.pl.FnName(m.fn), params, body)
		wrote = true
		leave()
	}
	if wrote {
		g.h.blank()
	}
}

// splitFn is a split package fn (ir.PublicApart): its public function, apart from its pure one in detail, converting the result back after the pure function's exit check (CODEGEN.md §5.10; DECISIONS 644 (D-FNRESULT)).
func (g *gen) splitFn(fn *ir.ExportFn) {
	params, body := g.publicCall(nil, fn, detailPrefix+g.pl.SplitPureName(fn))
	g.h.printf(pureOpenFormat, fmt.Sprintf(signatureFormat, g.storage(fn.Result), g.pl.FnName(fn), params))
	g.h.linef(1, returnFormat, body)
	g.h.line(closeBrace)
}
