package cppgen

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
)

// detailPure is one pure function of §2.7 step (4): a translated method's, or a package fn's with a structured parameter, under its name in detail.
type detailPure struct {
	fn   *ir.ExportFn
	name string
	item string // its T3 comment's type, or the package of a package fn
}

// detailPures are the pure functions in detail, the methods' in declaration order then the package fns' with a structured parameter (CODEGEN.md §2.7 step (4), §5.10).
func (g *gen) detailPures() []detailPure {
	var out []detailPure
	for _, m := range g.methods {
		out = append(out, detailPure{fn: m.fn, name: g.pl.PureName(g.className(m.class), m.fn), item: m.class.canonName()})
	}
	for _, fn := range g.pkgFns {
		if name := g.pl.SplitPureName(fn); name != "" {
			out = append(out, detailPure{fn: fn, name: name, item: g.p.Name})
		}
	}
	return out
}

// pureDecls are §2.7 step (4)'s pure functions: one with a record result declared, to be defined after the hooks it builds through, the others defined here.
func (g *gen) pureDecls() {
	for _, d := range g.detailPures() {
		leave := g.enter(d.item + qnameSep + d.fn.Name)
		if d.fn.File == "" {
			g.fail(fmt.Errorf("%w: translated fn %s without its source file", ErrMalformed, g.at))
		}
		g.h.blank()
		if recordResult(d.fn) {
			g.h.printf(protoFormat, g.pureSignature(d.name, d.fn))
		} else {
			g.h.printf(translatedDocText, g.p.Dir+pathSep+d.fn.File, d.item, d.fn.Name)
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
			g.h.printf(translatedDocText, g.p.Dir+pathSep+d.fn.File, d.item, d.fn.Name)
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

// splitFn is a package fn with a structured parameter: its public function, apart from its pure one in detail (CODEGEN.md §5.10).
func (g *gen) splitFn(fn *ir.ExportFn) {
	params, body := g.publicCall(nil, fn, detailPrefix+g.pl.SplitPureName(fn))
	g.h.printf(pureOpenFormat, fmt.Sprintf(signatureFormat, g.storage(fn.Result), g.pl.FnName(fn), params))
	g.h.linef(1, returnFormat, body)
	g.h.line(closeBrace)
}
