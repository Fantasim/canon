package cppgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

var (
	//go:embed text/bin/arm_mismatch.txt
	binArmMismatchText string
	//go:embed text/bin/judge_open.txt
	binJudgeOpenText string
	//go:embed text/bin/none_arg.txt
	binNoneArgText string
)

// binNoteNone notes, at at and when guard holds, a value whose type the sources srcs make Never when one of them, read in the current record, reads none: judged with its record, after its fields (TYPES.md §11.6, BINARY.md §6.3).
func (g *gen) binNoteNone(a binAt, srcs []*ir.Source, at, guard string) {
	nones := g.binInside(srcs)
	if len(nones) == 0 {
		return
	}
	g.binNote(a.depth, binDep{site: a.site.text(), nones: nones}, at, zeroInt, guard)
}

// binNoteDep notes a dependent value read in the current record whose discriminant's path stays in it, or one of whose arguments read there: its tag's offset at and its member m (BINARY.md §6.3).
func (g *gen) binNoteDep(a binAt, dep *ir.Dependent, at, m string) {
	path, inside := binPathIn(g.bin.binds, a.t.Args, dep.DiscParam)
	nones := g.binInside(a.t.Args)
	if !inside && len(nones) == 0 {
		return
	}
	d := binDep{site: a.site.text(), nones: nones, dep: dep}
	if inside {
		d.disc = append(path, dep.DiscPath...)
	}
	g.binNote(a.depth, d, at, m, "")
}

// binNote writes the note of judgement d, in encoding order, into the reader's state; a judgement whose paths all leave the record or end at a field never none judges nothing and is not noted.
func (g *gen) binNote(depth int, d binDep, at, m, guard string) {
	k := len(g.bin.deps)
	if len(g.binDepLines(k, d)) == 0 {
		return
	}
	g.bin.deps = append(g.bin.deps, d)
	line := fmt.Sprintf(binPushFormat, k, at, m)
	if guard != "" {
		line = fmt.Sprintf(binGuardedFormat, guard, line)
	}
	g.c.lineAt(depth, line)
}

// binInside are the wire paths in the current record that the sources read, in order, those leaving it left out.
func (g *gen) binInside(srcs []*ir.Source) [][]string {
	if g.bin == nil {
		return nil
	}
	var out [][]string
	for i := range srcs {
		if path, inside := binPathIn(g.bin.binds, srcs, i); inside {
			out = append(out, path)
		}
	}
	return out
}

// binPathIn is the wire path in the current record that argument i of args reads, binds the arguments of the dependents enclosing it in that record, innermost last (BINARY.md §6.3): an `ArgField` source's own; an `ArgParam` source followed through the enclosing dependent's arguments; a record parameter, a map key or no binding is not one.
func binPathIn(binds [][]*ir.Source, args []*ir.Source, i int) ([]string, bool) {
	var path []string
	level := len(binds)
	for i >= 0 && i < len(args) {
		s := args[i]
		path = append(slices.Clone(s.WirePath), path...)
		switch {
		case s.From == types.ArgField:
			return path, true
		case s.From != types.ArgParam || level == 0:
			return nil, false
		}
		level--
		args, i = binds[level], s.Param
	}
	return nil, false
}

// binJudge writes the judgements of the record just read, in encoding order: `noneArg` when an argument reads none, then `armMismatch` when a dependent value's tag differs from the member its discriminant holds (BINARY.md §6.3); a path across a ref, a variant or none is not consulted.
func (g *gen) binJudge(depth int) {
	if len(g.bin.deps) == 0 {
		return
	}
	g.c.textAt(depth, binJudgeOpenText)
	for k, d := range g.bin.deps {
		for _, l := range g.binDepLines(k, d) {
			g.c.lineAt(depth+1, l)
		}
	}
	g.c.linef(depth, closeBrace)
}

// binDepLines are the checks of judgement k, d: each argument path reading none, then the tag against its discriminant.
func (g *gen) binDepLines(k int, d binDep) []string {
	var out []string
	for _, p := range d.nones {
		if cond, ok := g.binNone(p); ok {
			out = append(out, strings.TrimSuffix(fmt.Sprintf(binNoneArgText, k, cond, g.siteTemplate(binVariantNoneArg), quote(d.site)), newline))
		}
	}
	if d.disc != nil {
		out = append(out, g.binArmCheck(k, d)...)
	}
	return out
}

// binArmCheck is the refusal `armMismatch` at the tag when the discriminant inside the record is present and differs from the member the tag names; none when the path leaves the record.
func (g *gen) binArmCheck(k int, d binDep) []string {
	r, ok := g.binPath(d.disc)
	if !ok || r.last.Type.Kind != types.Enum && r.last.Type.Kind != types.Bool {
		return nil
	}
	guards, expr, f := r.guards, r.expr, r.last
	v := expr
	if f.Optional {
		guards, v = append(guards, fmt.Sprintf(parenFormat, expr)), fmt.Sprintf(derefFormat, expr)
	}
	ord, name := binOrdinal(g, f.Type, v)
	cond := strings.Join(append(guards, fmt.Sprintf(binDiffersFormat, ord)), andSep)
	return []string{strings.TrimSuffix(fmt.Sprintf(binArmMismatchText, k, cond, g.siteTemplate(binVariantArmMismatch), quote(d.site), name), newline)}
}

// binNone is the test that the field at wire path segs reads none, its intermediate records present; false when the path leaves the record or ends at a field that is never none.
func (g *gen) binNone(segs []string) (string, bool) {
	r, ok := g.binPath(segs)
	if !ok || !r.last.Optional {
		return "", false
	}
	return strings.Join(append(r.guards, fmt.Sprintf(binNotFormat, r.expr)), andSep), true
}

// binOrdinal is a discriminant's member ordinal and its name as a std::string: an enum's position (detail::<E>Ordinal under @codes), a Bool's 0 or 1.
func binOrdinal(g *gen, t ir.TypeRef, v string) (ord, name string) {
	e, ok := t.Named.(*ir.Enum)
	if !ok {
		return fmt.Sprintf(staticCastFormat, cppSize, v), fmt.Sprintf(binBoolNameFormat, v)
	}
	ord = fmt.Sprintf(staticCastFormat, cppSize, v)
	if e.Codes != nil {
		ord = fmt.Sprintf(helperFormat, g.enumHelpers(e).Ordinal, v)
	}
	return ord, fmt.Sprintf(stringOfFormat, fmt.Sprintf(helperFormat, ir.CppToName, v))
}

// binReach is where binPath arrives: the guards that each optional record on the way is present, the expression of the last field's storage, and that field.
type binReach struct {
	guards []string
	expr   string
	last   *ir.Field
}

// binPath walks the wire path segs from the record just read through records only (BINARY.md §6.3) to its binReach; false when it crosses a ref, a variant or another kind.
func (g *gen) binPath(segs []string) (binReach, bool) {
	fields, own := g.bin.fields, !g.bin.recv.local()
	r := binReach{expr: g.bin.recv.prefix}
	for len(segs) > 0 {
		f := binWireField(fields, segs)
		if f == nil {
			return binReach{}, false
		}
		r.expr = g.binStep(r.expr, f, own)
		segs, r.last = segs[len(f.WirePath):], f
		if len(segs) == 0 {
			break
		}
		rec, isRec := f.Type.Named.(*ir.Record)
		if !isRec || f.Type.Kind != types.Record {
			return binReach{}, false
		}
		if f.Optional {
			r.guards, r.expr = append(r.guards, fmt.Sprintf(parenFormat, r.expr)), fmt.Sprintf(derefFormat, r.expr)
		}
		fields, own, r.expr = rec.Fields, rec.Pkg == g.p.Name, r.expr+memberAccess
	}
	return r, r.last != nil
}

// binStep reaches field f from the object prefix expr (ending in its member access, or "" for a foreign reader's locals): a class of this package's storage, through opt_t's getter for an optional it holds; another package's through its getter.
func (g *gen) binStep(expr string, f *ir.Field, own bool) string {
	m, err := g.member(f.Name)
	g.fail(err)
	switch {
	case expr == "":
		return m
	case !own:
		return expr + g.getterName(f) + callSuffix
	case g.optField(f):
		return optGet(strings.TrimSuffix(expr, memberAccess), f.Name)
	}
	return expr + m
}

// binWireField is the non-input field whose wire path starts segs.
func binWireField(fields []*ir.Field, segs []string) *ir.Field {
	for _, f := range fields {
		if n := len(f.WirePath); f.Input == nil && n > 0 && n <= len(segs) && slices.Equal(f.WirePath, segs[:n]) {
			return f
		}
	}
	return nil
}
