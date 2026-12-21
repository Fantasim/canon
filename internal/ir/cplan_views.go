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

// ViewMember is the member of a record's or case's view holding field f (CODEGEN.md §8a.6 CS-20, CS-21; DECISIONS 742): f's C word escaped as CN-06 escapes a parameter, with `_` after it when f is optional.
func (pl *CNamePlan) ViewMember(f *Field) string {
	if f.Optional {
		return memberWord(f.C, f.Name) + underscore
	}
	return memberWord(f.C, f.Name)
}

// ViewValueMember is the member holding the define value of field f, a ref into a load.defines table or a list of them, <f>Value (CS-20).
func (pl *CNamePlan) ViewValueMember(f *Field) string {
	return memberWord(f.C, f.Name) + cruntime.CValue
}

// ViewResultMember is the member holding the stored result of method fn, or its cells, its C word escaped (CS-20).
func (pl *CNamePlan) ViewResultMember(fn *ExportFn) string { return memberWord(fn.C, fn.Name) }

// ViewCaseMember is case c's member of its variant view's union as, its C word escaped (CS-20).
func (pl *CNamePlan) ViewCaseMember(c *Case) string { return memberWord(c.C, c.Name) }

// ViewBranchMember is branch b's member of its dependent view's union as, its name escaped (CS-20).
func (pl *CNamePlan) ViewBranchMember(b *Branch) string { return CParamName(b.Name) }

// declareMembers judges the members of the view of a record or case in their own scope (CS-20, CS-21; DECISIONS 742): has_ when a field is optional, each field's member and a define ref's value member, then each stored result's member.
func (pl *CNamePlan) declareMembers(view, origin string, fields []*Field, fns []*ExportFn) {
	sc := pl.scope(view)
	if slices.ContainsFunc(fields, func(f *Field) bool { return f.Optional && f.Input == nil }) {
		sc.names[CMemberHas] = pl.p.Name
	}
	for _, f := range fields {
		if f.Input != nil {
			continue
		}
		at := origin + qnameSep + f.Name
		if pl.member(sc, f.C, f.Name, at, f) && pl.optionalMember(sc, f, at) {
			pl.hold(sc, pl.ViewMember(f), at, f)
		}
		if DefineTarget(f.Type) != nil {
			pl.hold(sc, pl.ViewValueMember(f), at, f)
		}
	}
	for _, fn := range fns {
		if fn.Kind != FnTranslated && pl.member(sc, fn.C, fn.Name, origin+qnameSep+fn.Name, fn) {
			pl.hold(sc, pl.ViewResultMember(fn), origin+qnameSep+fn.Name, fn)
		}
	}
}

// declareCaseMembers judges the members of a variant view's union, one per case with fields (CS-20).
func (pl *CNamePlan) declareCaseMembers(v *Variant) {
	sc := pl.scope(pl.ViewName(v) + qnameSep + CMemberAs)
	for _, c := range v.Cases {
		at := v.QName() + qnameSep + c.Name
		if len(c.Fields) > 0 && pl.member(sc, c.C, c.Name, at, c) {
			pl.hold(sc, pl.ViewCaseMember(c), at, c)
		}
	}
}

// declareBranchMembers judges the members of a dependent view's union, one per branch (CS-20).
func (pl *CNamePlan) declareBranchMembers(d *Dependent) {
	sc := pl.scope(pl.ViewName(d) + qnameSep + CMemberAs)
	for _, b := range d.Branches {
		if pl.member(sc, NameOptions{}, b.Name, d.QName()+qnameSep+b.Name, d) {
			pl.hold(sc, pl.ViewBranchMember(b), d.QName()+qnameSep+b.Name, d)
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

// optionalMember reports whether optional field f's member can be written: a word CN-06 escapes would hold __ once the member's _ follows, E8011 cReserved, renamed by @c(name:) (DECISIONS 746 (2)).
func (pl *CNamePlan) optionalMember(sc *nameScope, f *Field, origin string) bool {
	if !f.Optional || memberWord(f.C, f.Name) == cWord(f.C, f.Name) {
		return true
	}
	pl.problems = append(pl.problems, GoNameProblem{Kind: GoNotIdentifier, Scope: sc.what, Name: pl.ViewMember(f), Origin: origin, Item: f, Reserved: true})
	return false
}

// declareLookupParams judges the parameters of each lookup's prototype in a baked emit, a package fn's and a method's (CODEGEN.md §3.4 CN-06, §8a.5 CS-11, §8a.7 CS-25, CS-26; DECISIONS 746 (4)).
func (pl *CNamePlan) declareLookupParams() {
	for _, fn := range pl.p.Fns {
		if fn.Kind == FnLookup {
			pl.declareParams(pl.fnOrigin(fn), lookupWrites(fn), fn.Params)
		}
	}
	for _, c := range packageClasses(pl.p) {
		_, fns := classBody(c)
		for _, fn := range fns {
			if fn.Kind == FnLookup && len(fn.Params) > 0 {
				pl.declareParams(pl.classOrigin(c)+qnameSep+fn.Name, cMethodWrites, fn.Params)
			}
		}
	}
}

// lookupWrites are the names a package lookup's prototype writes beside its parameters: ev first when one is an integer (CS-26).
func lookupWrites(fn *ExportFn) []string {
	if slices.ContainsFunc(fn.Params, func(p *Param) bool { return p.Type.Kind == types.Int }) {
		return []string{cParamEval}
	}
	return nil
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
