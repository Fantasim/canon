package ir

import (
	"slices"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/types"
)

// CParamName is a name a generated prototype or view writes bare as C spells it (CODEGEN.md §3.4 CN-06): its word, with `_` appended when it is a C23 or C++20 keyword, a name of the C library list, begins with canon, or has the _X or __ shape.
func CParamName(name string) string {
	if cKeywords()[name] || cLibraryNames()[name] || strings.HasPrefix(name, cruntime.CCanon) || cMemberShape.MatchString(name) {
		return name + underscore
	}
	return name
}

// memberWord is a field's, method's or case's view member before CN-06's escape: its @c(name:), else its Canon name (DECISIONS 742).
func memberWord(n NameOptions, canon string) string { return CParamName(cWord(n, canon)) }

// optionalWord is an optional field's or method's view member: its word then `_`, which makes a word CN-06 escapes a legal name with no second underscore (DECISIONS 767).
func optionalWord(n NameOptions, canon string) string { return cWord(n, canon) + underscore }

// ViewMember is the member of a record's or case's view holding field f (CODEGEN.md §8a.6 CS-20, CS-21; DECISIONS 742): f's C word escaped as CN-06 escapes a parameter, or with `_` after it when f is optional, which is its escape too (DECISIONS 767).
func (pl *CNamePlan) ViewMember(f *Field) string {
	if f.Optional {
		return optionalWord(f.C, f.Name)
	}
	return memberWord(f.C, f.Name)
}

// ViewValueMember is the member holding the define value of field f, a ref into a load.defines table or a list of them, <f>Value (CS-20).
func (pl *CNamePlan) ViewValueMember(f *Field) string {
	return memberWord(f.C, f.Name) + cruntime.CValue
}

// ViewResultMember is the member holding the stored result of method fn, or its cells, its C word escaped, or with `_` after it when its result is optional (CS-20, CS-21; DECISIONS 747 (7), 767).
func (pl *CNamePlan) ViewResultMember(fn *ExportFn) string {
	if fn.Result.Kind == types.Optional {
		return optionalWord(fn.C, fn.Name)
	}
	return memberWord(fn.C, fn.Name)
}

// ViewResultGetter is the reader of an optional stored result's member, pfx_<T>View_Get<Fn>, as an optional field's (CS-21; DECISIONS 747 (7)).
func (pl *CNamePlan) ViewResultGetter(class any, fn *ExportFn) string {
	return pl.Helper(pl.ViewName(class), cruntime.CGet+fnWord(fn))
}

// ViewCaseMember is case c's member of its variant view's union as, its C word escaped (CS-20).
func (pl *CNamePlan) ViewCaseMember(c *Case) string { return memberWord(c.C, c.Name) }

// ViewBranchMember is branch b's member of its dependent view's union as, its name escaped (CS-20).
func (pl *CNamePlan) ViewBranchMember(b *Branch) string { return CParamName(b.Name) }

// ViewBranchValueMember is the member of a dependent view's union holding the define value of an arm of type ref D, <arm>Value (CS-20; DECISIONS 747 (3)).
func (pl *CNamePlan) ViewBranchValueMember(b *Branch) string {
	return CParamName(b.Name) + cruntime.CValue
}

// declareMembers judges the members of the view of a record or case in their own scope (CS-20, CS-21; DECISIONS 742, 747, 780 (1)): has_ when a presence bit is held, each held field's member and a define ref's value member, then each held stored result's member.
func (pl *CNamePlan) declareMembers(view, origin string, fields []*Field, fns []*ExportFn) {
	sc := pl.scope(view)
	optional := func(f *Field) bool { return f.Optional && viewHolds(f) }
	if slices.ContainsFunc(fields, optional) || slices.ContainsFunc(fns, OptionalResult) {
		sc.names[cruntime.CMemberHas] = pl.p.Name
	}
	for _, f := range fields {
		if pl.HoldsField(f) {
			pl.fieldMember(sc, origin+qnameSep+f.Name, f)
		}
	}
	for _, fn := range fns {
		at := origin + qnameSep + fn.Name
		if pl.HoldsResult(fn) && pl.member(sc, fn.C, fn.Name, at, fn) && (fn.Result.Kind != types.Optional || pl.optionalMember(sc, fn.C, fn.Name, at, fn)) {
			pl.hold(sc, pl.ViewResultMember(fn), at, fn)
		}
	}
}

// viewHolds reports a field a view holds, by its member or its presence bit, and a getter reads: not an input, whose package C refuses (§8a.9), and not a Never? field, which has no value (DECISIONS 747 (5), as C++).
func viewHolds(f *Field) bool { return f.Input == nil && f.Type.Kind != types.Never }

// OptionalResult reports a stored result with a presence bit in its view and a reader of it (CS-21; DECISIONS 747 (5), (7)): an optional one, but for a Never?'s, and for a finite method's, whose member is its cells.
func OptionalResult(fn *ExportFn) bool {
	return fn.Kind != FnTranslated && len(fn.Params) == 0 && fn.Result.Kind == types.Optional && refBare(&fn.Result).Kind != types.Never
}

// HoldsField reports a field with a view member (CS-20; DECISIONS 780 (1)): one of a record without a view has none, its presence bit alone when it is optional.
func (pl *CNamePlan) HoldsField(f *Field) bool { return viewHolds(f) && pl.held(&f.Type) }

// HoldsResult reports a method with a view member (CS-20; DECISIONS 780 (1)): its stored result's, one of a record without a view having none, or a finite method's cells.
func (pl *CNamePlan) HoldsResult(fn *ExportFn) bool {
	return fn.Kind != FnTranslated && (len(fn.Params) > 0 || pl.held(&fn.Result))
}

// held reports a type whose value, when present, a view member holds: not Never, and not a record without a view (DECISIONS 747 (5), 780 (1)).
func (pl *CNamePlan) held(t *TypeRef) bool {
	t = refBare(t)
	c := classOf(t)
	return t.Kind != types.Never && (c == nil || !pl.Viewless(c))
}

// fieldMember judges field f's member, and a ref into a load.defines table's value member; a [ref D] list carries only its handle (DECISIONS 747 (3)).
func (pl *CNamePlan) fieldMember(sc *nameScope, at string, f *Field) {
	if pl.member(sc, f.C, f.Name, at, f) && (!f.Optional || pl.optionalMember(sc, f.C, f.Name, at, f)) {
		pl.hold(sc, pl.ViewMember(f), at, f)
	}
	if DefinesRef(f.Type) {
		pl.hold(sc, pl.ViewValueMember(f), at, f)
	}
}

// Viewless reports a record or case whose view would hold no member and no presence bit, so that it has no view, stamp or Read (CS-20; DECISIONS 780 (1)), judged once: a variant's holds its kind; a recursive class's a cut, or the bit of an optional one (CL-02).
func (pl *CNamePlan) Viewless(c any) bool {
	if _, variant := c.(*Variant); variant || pl.cycles.Recursive(c) {
		return false
	}
	if empty, judged := pl.viewless[c]; judged {
		return empty
	}
	fields, fns := classBody(c)
	holds := func(f *Field) bool { return pl.HoldsField(f) || f.Optional && viewHolds(f) }
	returns := func(fn *ExportFn) bool { return pl.HoldsResult(fn) || OptionalResult(fn) }
	pl.viewless[c] = !slices.ContainsFunc(fields, holds) && !slices.ContainsFunc(fns, returns)
	return pl.viewless[c]
}

// readsView reports an element, a value or a cell of type t that a data emit, which has no row handles, gives its reader (CS-23; DECISIONS 780 (2)): any but one of a record without a view, unless it is optional, whose reader says whether it is present.
func (pl *CNamePlan) readsView(t *TypeRef) bool {
	c := classOf(refBare(t))
	return c == nil || t.Kind == types.Optional || !pl.Viewless(c)
}

// declareCaseMembers judges the members of a variant view's union, one per case with fields (CS-20).
func (pl *CNamePlan) declareCaseMembers(v *Variant) {
	sc := pl.scope(pl.ViewName(v) + qnameSep + cruntime.CMemberAs)
	for _, c := range v.Cases {
		at := v.QName() + qnameSep + c.Name
		if len(c.Fields) > 0 && !pl.Viewless(c) && pl.member(sc, c.C, c.Name, at, c) {
			pl.hold(sc, pl.ViewCaseMember(c), at, c)
		}
	}
}

// declareBranchMembers judges the members of a dependent view's union, one per branch (CS-20).
func (pl *CNamePlan) declareBranchMembers(d *Dependent) {
	sc := pl.scope(pl.ViewName(d) + qnameSep + cruntime.CMemberAs)
	for _, b := range d.Branches {
		at := d.QName() + qnameSep + b.Name
		if pl.member(sc, NameOptions{}, b.Name, at, d) {
			pl.hold(sc, pl.ViewBranchMember(b), at, d)
		}
		if DefinesRef(b.Type) {
			pl.hold(sc, pl.ViewBranchValueMember(b), at, d)
		}
	}
}

// member reports whether the member of word canon, or of its @c(name:) n, can be written (DECISIONS 742): an @c(name:) that CN-06's escape would change is E8011 written, being refused rather than escaped; an escaped word still of the _X or __ shape, which appending `_` cannot clear, is E8011 cReserved.
func (pl *CNamePlan) member(sc *nameScope, n NameOptions, canon, origin string, item any) bool {
	word := cWord(n, canon)
	escaped := CParamName(word)
	switch {
	case n.Name != "" && word == n.Name && escaped != word:
		pl.problems = append(pl.problems, GoNameProblem{Kind: cWrittenName, Scope: sc.what, Name: n.Name, Origin: origin, Item: item})
	case cMemberShape.MatchString(escaped):
		pl.problems = append(pl.problems, GoNameProblem{Kind: GoNotIdentifier, Scope: sc.what, Name: escaped, Origin: origin, Item: item, Reserved: true})
	default:
		return true
	}
	return false
}

// optionalMember reports whether an optional member of word canon, or of its @c(name:) n, can be written: a word ending in `_` would hold __ once the member's own follows, E8011 cReserved, renamed by @c(name:) (DECISIONS 767).
func (pl *CNamePlan) optionalMember(sc *nameScope, n NameOptions, canon, origin string, item any) bool {
	name := optionalWord(n, canon)
	if !cMemberShape.MatchString(name) {
		return true
	}
	pl.problems = append(pl.problems, GoNameProblem{Kind: GoNotIdentifier, Scope: sc.what, Name: name, Origin: origin, Item: item, Reserved: true})
	return false
}

// declareLookupParams judges the parameters of each lookup's prototype, a package fn's in a baked emit and a method's in a baked or data one (CODEGEN.md §3.4 CN-06, §8a.5 CS-11, §8a.6 CS-23, §8a.7 CS-25, CS-26; DECISIONS 746 (4)): data files hold no package fn (E8013).
func (pl *CNamePlan) declareLookupParams() {
	for _, fn := range pl.p.Fns {
		if fn.Kind == FnLookup && !pl.data() {
			pl.declareParams(pl.fnOrigin(fn), lookupWrites(fn), fn.Params)
		}
	}
	for _, c := range packageClasses(pl.p) {
		_, fns := classBody(c)
		for _, fn := range fns {
			if fn.Kind == FnLookup && len(fn.Params) > 0 && (!pl.data() || pl.readsView(&fn.Result)) {
				pl.declareParams(pl.classOrigin(c)+qnameSep+fn.Name, pl.methodWrites(fn), fn.Params)
			}
		}
	}
}

// methodWrites are the names a finite method's prototypes write beside its parameters: its receiver's and its cells', then its result's; in a data emit, whose one prototype is the cell reader (CellFn or ReadCellFn: CS-20, CS-23), no row, and out where the result is optional or a record or variant, read into its view (DECISIONS 779 (1)), but for a record without one (780 (2)).
func (pl *CNamePlan) methodWrites(fn *ExportFn) []string {
	if !pl.data() {
		return append(slices.Clone(cMethodWrites), resultWrites(fn)...)
	}
	out, t := slices.Clone(cCellWrites), refBare(&fn.Result)
	if (fn.Result.Kind == types.Optional || classOf(t) != nil) && pl.held(t) {
		out = append(out, cruntime.CParamOut)
	}
	if cResultLocals[t.Kind] == cruntime.CLocalEl {
		out = append(out, cruntime.CLocalEl)
	}
	return out
}

// lookupWrites are the names a package lookup writes beside its parameters: ev first when one is an integer (CS-26), then its result's (DECISIONS 762).
func lookupWrites(fn *ExportFn) []string {
	if slices.ContainsFunc(fn.Params, func(p *Param) bool { return p.Type.Kind == types.Int }) {
		return append([]string{cruntime.CParamEval}, resultWrites(fn)...)
	}
	return resultWrites(fn)
}

// resultWrites are the words fn's C writes by its result's shape: out when it is optional, r when it is a row (a record or variant), e when it is a collection handle (CS-06, CS-14, CS-25; DECISIONS 762).
func resultWrites(fn *ExportFn) []string {
	var out []string
	if fn.Result.Kind == types.Optional {
		out = append(out, cruntime.CParamOut)
	}
	if local, ok := cResultLocals[refBare(&fn.Result).Kind]; ok {
		out = append(out, local)
	}
	return out
}

// declareParams declares a prototype's own names, then each parameter's escaped word, in one scope: two that meet are E8005 derived, a parameter taking no @c(name:), so a Canon rename is the way out (DECISIONS 305, 746 (4)).
func (pl *CNamePlan) declareParams(origin string, writes []string, params []*Param) {
	sc, note := pl.scope(origin), foreignNote{derived: true}
	sc.notes = map[string]foreignNote{}
	for _, name := range writes {
		sc.names[name], sc.notes[name] = origin, note
	}
	for _, p := range params {
		name, at := CParamName(p.Name), origin+qnameSep+p.Name
		pl.noteDeclared(sc, name, note, func() { pl.hold(sc, name, at, p) })
	}
}

// classOrigin is a record's or case's qualified name.
func (pl *CNamePlan) classOrigin(c any) string {
	if cs, ok := c.(*Case); ok {
		return pl.caseOf[cs].QName() + qnameSep + cs.Name
	}
	return c.(Type).QName()
}
