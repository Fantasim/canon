package gogen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// Templates embedded from text/ (ADR-0028 §15.1 rule 1a).
var (
	//go:embed text/lookup_pair_format.txt
	lookupPairFormat string
)

// lookupTests lists the package-level lookups that have vectors among the fns the conformance file tests (internal/conform gives none to a result with no CONFORMANCE.md §7.2 form; orchestrator ruling, DECISIONS 594): their entry checks and index are generated code (CONFORMANCE.md §6; DECISIONS 530 (D-INTLOOKUP)).
func (g *gen) lookupTests() {
	if g.isData() { // E8013: a data emit holds no package-level lookup
		return
	}
	for _, fn := range g.p.Fns {
		if fn.Kind == ir.FnLookup && len(fn.Vectors) > 0 {
			g.pures = append(g.pures, g.lookupPure(fn))
		}
	}
}

// lookupPure is a lookup as the conformance file reads a translated fn: its test, vector fields and expected-value columns named here, with the same forms as a translated fn of its result type (CONFORMANCE.md §7.2); the call is its public function's.
func (g *gen) lookupPure(fn *ir.ExportFn) *pure {
	f := g.names.Finite(fn)
	plan := &ir.GoPure{Public: f.Name, Pure: f.Name, Test: g.lookupTestName(f.Name), TestLocal: lookupTestLocal}
	own := []string{lookupCodeField}
	for _, c := range ir.ResultColumns(fn) {
		ok := ""
		if c.Optional {
			ok = c.Name + lookupOKSuffix
			own = append(own, ok)
		}
		plan.Wants, plan.WantOKs = append(plan.Wants, c.Name), append(plan.WantOKs, ok)
		own = append(own, c.Name)
	}
	for _, local := range f.Params {
		if slices.Contains(own, local) { // an input named like a column of the vector is escaped (CONFORMANCE.md §7.2)
			local += underscore
		}
		plan.Fields = append(plan.Fields, local)
		plan.ParamOKs, plan.ParamFieldOKs = append(plan.ParamOKs, ""), append(plan.ParamFieldOKs, "")
	}
	return &pure{fn: fn, label: fn.Name, plan: plan, lookup: true}
}

// lookupTestName is Test<Name>Conformance, with `_` added while a package-level name or another test has it.
func (g *gen) lookupTestName(name string) string {
	test := lookupTestPrefix + name + lookupTestSuffix
	for g.packageNames()[test] || g.testNamed(test) {
		test += underscore
	}
	return test
}

// testNamed reports a test of that name among those the conformance file already holds.
func (g *gen) testNamed(name string) bool {
	for _, p := range g.pures {
		if p.plan.Test == name {
			return true
		}
	}
	return false
}

// callOf is the call of p's function with args: a translated fn's pure function, or a lookup's public one, read as a pure value as a translated body reads it (CONFORMANCE.md §2.2).
func (g *gen) callOf(p *pure, args string) string {
	call := p.plan.Pure + lparen + args + rparen
	if !p.lookup {
		return call
	}
	res := p.fn.Result
	switch {
	case scalarKinds[res.Kind]:
		return g.toPure(res, call)
	case res.Kind == types.Ref: // a ref result is compared as its key (CONFORMANCE.md §2.1)
		return g.lookupKey(p.fn, lparen+args+rparen)
	case res.Kind == types.Optional && res.Elem != nil && res.Elem.Kind == types.Ref && g.names.Finite(p.fn).Result.Main:
		return g.optRefPair(call, *res.Elem, res.Elem.Ref)
	case pairOptional(res) && g.toPure(*res.Elem, keyStepValue) != keyStepValue:
		return fmt.Sprintf(lookupPairFormat, g.pureType(*res.Elem), call, g.toPure(*res.Elem, keyStepValue), keyStepValue, keyOK)
	}
	return call
}

func fieldArgs(parts inputPieces) string { return strings.Join(parts.args, listSep) }
