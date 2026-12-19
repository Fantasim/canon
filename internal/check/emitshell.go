package check

import (
	"regexp"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
	"github.com/fantasim/canonlang/internal/types"
)

// shellOut is the form a shell target's out file name takes, and the finding of one that does not.
type shellOut struct {
	form   func(base string) bool
	refuse func(span source.Span, value string) *diag.Builder
}

var (
	prefixRe = regexp.MustCompile(prefixPattern)
	shOutRe  = regexp.MustCompile(shOutPattern)
	envOutRe = regexp.MustCompile(envOutPattern)
)

// shOutName reports a file name of SH-02's bash form.
func shOutName(base string) bool { return shOutRe.MatchString(base) }

// envOutName reports a file name of SH-02's env forms: `.env.canon-tmp` is none, the build's staging name (DECISIONS 715).
func envOutName(base string) bool { return envOutRe.MatchString(base) && base != envStageName }

// ShellOutName reports a file name of either shell target's SH-02 forms: the build reads a marker only on such a name (SHELL.md SH-05).
func ShellOutName(base string) bool { return shOutName(base) || envOutName(base) }

// isShellTarget reports bash or env, whose values name consts as well as lets (SHELL.md SH-04).
func isShellTarget(target string) bool { return target == TargetBash || target == TargetEnv }

// shellOutName is E8009 `shOut` or `envOut` at x for a bash or env out whose last segment, once expanded, has none of its target's forms (SHELL.md SH-02).
func (c *checker) shellOutName(env *env, x syntax.Expr, target, text string) {
	rule, ok := shellOuts[target]
	if ok && !rule.form(text[strings.LastIndex(text, slash)+1:]) {
		c.report(env, rule.refuse(env.span(x), text))
	}
}

// valueObject reports o a top-level let, or for bash and env a const too: a name values may list, public or not (CODEGEN.md §2.1, SHELL.md SH-04).
func valueObject(o *object, target string) bool {
	return o != nil && (o.kind == ObjLet || o.kind == ObjConst && isShellTarget(target))
}

// notValue is the finding at a values name that is no public value of the target: `shellValues` for bash and env, else `values`.
func notValue(target string) func(span source.Span, name, target string) *diag.Builder {
	if isShellTarget(target) {
		return diag.E8009.AtShellValues
	}
	return diag.E8009.AtValues
}

// emitShellEmpty is E8009 `shellEmpty` at the target word of a package's first bash or env emit of a target whose name plan is empty, judged from types: no public const or let is selected, or each selected one's form writes nothing; judged records the targets already judged, once each (SHELL.md SH-04, CODEGEN.md §2.1, DECISIONS 705).
func (c *checker) emitShellEmpty(env *env, e *syntax.EmitDecl, judged map[string]bool) {
	if e.Target == nil || !isShellTarget(e.Target.Name) || judged[e.Target.Name] {
		return
	}
	judged[e.Target.Name] = true
	selected, known := shellSelection(env.pkg, e)
	if known && !slices.ContainsFunc(selected, writesName) {
		c.report(env, diag.E8009.AtShellEmpty(env.span(e.Target), e.Target.Name))
	}
}

// shellSelection is what e selects: every public const and let of p without values, else the public ones values names; false when values is not a list naming at least one, whose own findings stand (SHELL.md SH-04).
func shellSelection(p *pkgState, e *syntax.EmitDecl) ([]*object, bool) {
	x := EmitOption(e, OptValues)
	if x == nil {
		return slices.DeleteFunc(slices.Clone(p.all), func(o *object) bool { return !publicShellValue(o) }), true
	}
	list, ok := x.(*syntax.ListLit)
	if !ok {
		return nil, false
	}
	var selected []*object
	for _, el := range list.Elems {
		if id, isName := el.(*syntax.IdentExpr); isName && publicShellValue(p.names[id.Name]) {
			selected = append(selected, p.names[id.Name])
		}
	}
	return selected, len(selected) > 0
}

// publicShellValue reports o a public top-level const or let.
func publicShellValue(o *object) bool {
	return o != nil && (o.kind == ObjConst || o.kind == ObjLet) && !o.local
}

// writesName reports a selected declaration whose shell form writes a name; a type stage E refuses (SH-13), or one in error, counts as writing (SHELL.md SH-04).
func writesName(o *object) bool {
	return !writesNothing(o.typ, shellWalk{path: map[*types.RecordType]bool{}, empty: map[*types.RecordType]bool{}})
}

// shellWalk is the state of writesNothing: the records on the current path, and those already found to write nothing.
type shellWalk struct {
	path, empty map[*types.RecordType]bool
}

// writesNothing reports t, or the T of t = T?, a record whose every field is an input or itself writes nothing, recursively (SHELL.md SH-08); a record met again on its own path contains itself and counts as writing, as stage E refuses it (DECISIONS 714).
func writesNothing(t types.Type, w shellWalk) bool {
	if t == nil {
		return false
	}
	if opt, ok := t.Base().(*types.OptionalType); ok {
		t = opt.Elem
	}
	r := shellRecord(t.Base())
	if r == nil || w.path[r] || w.empty[r] {
		return r != nil && w.empty[r]
	}
	w.path[r] = true
	nothing := !slices.ContainsFunc(r.Fields, func(f *types.Field) bool { return f.Input == nil && !writesNothing(f.Type, w) })
	delete(w.path, r)
	w.empty[r] = nothing
	return nothing
}

// shellRecord is the record t is, applied or not; nil for any other type, a `Define` record included (SHELL.md SH-08, SH-13).
func shellRecord(t types.Type) *types.RecordType {
	switch r := t.(type) {
	case *types.AppliedRecord:
		return r.Rec
	case *types.RecordType:
		if r.Kind() == types.Record {
			return r
		}
	}
	return nil
}
