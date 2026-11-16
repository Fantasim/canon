package gogen_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"

	gogen "github.com/fantasim/canonlang/internal/gen/go"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// CODEGEN.md §5.10, CONFORMANCE.md §2.2, §2.5 (DECISIONS 520, 521, 522): the translated control constructs equal their goldens, and two runs agree.
func TestControlGolden(t *testing.T) {
	files := calcFiles(t, newCtl().pkg())
	checkGoldens(t, files, sortedPaths(files), controlGolden)
}

// noMemberTests drives the `default` of a match without `_` with values only a conversion outside Canon makes (CODEGEN.md §5.10, DECISIONS 520).
func noMemberTests() string {
	code, grade := ir.NoMemberFailure("ctl.Grade", "ctl.grading")
	_, tone := ir.NoMemberFailure("ctl.Tone", "ctl.weight")
	_, picked := ir.NoMemberFailure("ctl.Tone", "ctl.pick")
	_, shape := ir.NoMemberFailure("Kind(ctl.Shape)", "ctl.Gadget.size")
	return fmt.Sprintf(`package ctl

import (
	"testing"

	"%s/rt"
)

func caught(f func()) (e *rt.EvalError) {
	defer func() {
		if r := recover(); r != nil {
			e = r.(*rt.EvalError)
		}
	}()
	f()
	return nil
}

func TestNoMember(t *testing.T) {
	for name, c := range map[string]struct {
		f   func()
		msg string
	}{
		"grade": {func() { Grading(Grade(9)) }, %q},
		"tone":  {func() { Weight(Tone{position: 7}) }, %q},
		"stmt":  {func() { Pick(Tone{position: 7}, 1) }, %q},
		"shape": {func() { gadgetSize(ShapeKind{position: 9}, 1) }, %q},
	} {
		e := caught(c.f)
		if e == nil || e.Code != %q || e.Message != c.msg {
			t.Errorf("%%s: got %%v, want %%s %%q", name, e, %q, c.msg)
		}
	}
}
`, calcModule, grade, tone, picked, shape, code, code)
}

// CONFORMANCE.md §1, §7.2 (DECISIONS 520-522): the generated module is gofmt-clean and vet-clean, and `go test -race` runs every hand-computed vector of every construct; a match without `_` signals E8304 on a value made outside Canon.
func TestControlConformanceRuns(t *testing.T) {
	files := calcFiles(t, newCtl().pkg())
	files["nomember_test.go"] = []byte(noMemberTests())
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// ctlFn is the control package's fn of that name.
func ctlFn(t *testing.T, p *ir.Package, name string) *ir.ExportFn {
	t.Helper()
	for _, fn := range p.Fns {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("no fn %s", name)
	return nil
}

// malformedFn is the fn whose body each case replaces.
const malformedFn = "weight"

// malformed is a body weight cannot hold, over one parameter with an argument of its own type, so the body is the one thing wrong, and the refusal its guard writes (its format and args).
type malformed struct {
	param  ir.TypeRef
	arg    value.Value
	body   ir.PExpr
	format string
	args   []any
}

// over is a malformed case on a parameter of type t taking arg, refused with format and args.
func over(t ir.TypeRef, arg value.Value, body ir.PExpr, format string, args ...any) malformed {
	return malformed{param: t, arg: arg, body: body, format: format, args: args}
}

// matchOn is a match expression on x with the arms.
func matchOn(x ir.PExpr, arms ...*ir.MatchArm) *ir.Match {
	return &ir.Match{T: intT, X: x, Arms: arms}
}

// matchMalformed are the matches gen/go refuses (CODEGEN.md §5.10, DECISIONS 520): on a Bool or an optional (ir writes an If, and refuses the optional; no pure parameter is optional, so the subject is a literal none) or an Int, a member the enum lacks, an arm naming nothing or a member twice, an arm after `_`, a second `_`, an arm without a body.
func matchMalformed(c *ctl) map[string]malformed {
	t, tone := prm(0, c.toneT), memb(0)
	return map[string]malformed{
		"match on a Bool": over(boolT, yes(true), matchOn(prm(0, boolT), arm(lit0(1), 1), arm(lit0(0), 0)), gogen.MatchOnFormat, gogen.KindText(types.Bool), malformedFn),
		"match on an optional": over(c.toneT, tone, matchOn(lit(optT(c.toneT), &value.None{}), arm(lit0(1), 0), wild(lit0(0))),
			gogen.MatchOnFormat, gogen.KindText(types.Optional), malformedFn),
		"match on an Int":              over(intT, num(1), matchOn(prm(0, intT), wild(lit0(0))), gogen.MatchOnFormat, gogen.KindText(types.Int), malformedFn),
		"a member the enum lacks":      over(c.toneT, tone, matchOn(t, arm(lit0(1), 7), wild(lit0(0))), gogen.MemberFormat, 7, gogen.QName(c.tone)),
		"an arm naming nothing":        over(c.toneT, tone, matchOn(t, arm(lit0(1)), wild(lit0(0))), gogen.NoClauseFormat, malformedFn),
		"an arm naming a member twice": over(c.toneT, tone, matchOn(t, arm(lit0(1), 0), arm(lit0(2), 0, 1), wild(lit0(0))), gogen.RepeatedFormat, 0, malformedFn),
		"an arm after `_`":             over(c.toneT, tone, matchOn(t, wild(lit0(0)), arm(lit0(1), 0)), gogen.AfterDefaultFormat, malformedFn),
		"a second `_`":                 over(c.toneT, tone, matchOn(t, wild(lit0(0)), wild(lit0(1))), gogen.AfterDefaultFormat, malformedFn),
		"an arm without a body": over(c.toneT, tone, blk(&ir.MatchStmt{X: t, Arms: []*ir.MatchArm{armB(nil, 0), wildB(blk(ret(lit0(0))))}}, ret(lit0(0))),
			gogen.NoBodyFormat, malformedFn),
	}
}

// stmtMalformed are the statements gen/go refuses (CODEGEN.md §5.10, DECISIONS 522): a loop over a list (nothing reaches one before a list parameter exists), a break or continue outside a loop, a loop without a body, an assignment to no local, a break inside a match that ir did not label its loop for (here the break is in a returned block, where ir.BreaksInMatch does not look).
func stmtMalformed(c *ctl) map[string]malformed {
	list := listT(intT)
	unlabelled := &ir.MatchStmt{X: prm(0, c.toneT), Arms: []*ir.MatchArm{armB(blk(ret(blk(&ir.BreakStmt{}))), 0), wildB(blk())}}
	return map[string]malformed{
		"for over a list": over(intT, num(1), blk(&ir.ForList{Var: "x", List: lit(list, &value.List{}), Body: blk()}, ret(lit0(0))),
			gogen.ForListFormat, malformedFn),
		"break outside a loop":    over(intT, num(1), blk(&ir.BreakStmt{}), gogen.OutsideFormat, gogen.BreakWord, malformedFn),
		"continue outside a loop": over(intT, num(1), blk(&ir.ContinueStmt{}), gogen.OutsideFormat, gogen.ContinueWord, malformedFn),
		"a loop without a body":   over(intT, num(1), blk(&ir.ForRange{Var: "i", Lo: lit0(0), Hi: lit0(1)}, ret(lit0(0))), gogen.NoBodyFormat, malformedFn),
		"assign to no local":      over(intT, num(1), blk(setVar("nowhere", lit0(1)), ret(lit0(0))), gogen.NoLocalFormat, "nowhere", malformedFn),
		"a break the loop's label misses": over(c.toneT, memb(0), blk(forTo("i", lit0(0), lit0(1), unlabelled), ret(lit0(0))),
			gogen.UnlabelledFormat, malformedFn),
	}
}

// CODEGEN.md §5.10 (DECISIONS 520, 522): what the translator never writes is ErrMalformed, never silently dropped code; each case's vector fits its parameter, so the error is the one its own guard writes, compared whole.
func TestControlMalformed(t *testing.T) {
	for _, name := range slices.Sorted(maps.Keys(malformedCases(newCtl()))) {
		c := newCtl()
		p := c.pkg()
		fn := ctlFn(t, p, malformedFn)
		m := malformedCases(c)[name]
		fn.Params, fn.Body = []*ir.Param{{Name: "x", Type: m.param}}, m.body
		fn.Vectors = []*ir.Vector{{Args: vals(m.arg), Want: num(0)}}
		want := fmt.Errorf("%w: "+m.format, append([]any{gogen.ErrMalformed}, m.args...)...)
		if _, err := gogen.Generate(p, p.Emits[0]); !errors.Is(err, gogen.ErrMalformed) || err.Error() != want.Error() {
			t.Errorf("%s: got %v, want %v", name, err, want)
		}
	}
}

// malformedCases are every case, over c's types: the package Generate writes must hold the very enum a case matches on.
func malformedCases(c *ctl) map[string]malformed {
	cases := matchMalformed(c)
	maps.Copy(cases, stmtMalformed(c))
	return cases
}
