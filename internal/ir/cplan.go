package ir

import (
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/check"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
)

// CNamePlan is the C name plan of a package and its c emit for every type-level construct (CODEGEN.md §3.3 CN-01, CN-02, §3.5 CN-08, CN-10; §8a.4, §8a.6): each enum with its members, count and helpers, each kind and branch enum, each table id, each constant, each view with its optional readers and its members (CS-20, CS-21; DECISIONS 742), the bound constants, a container's FindBy<F>, the include guard and the defines; for a baked emit each value's container, acquisition, positions with their row types and words, recursive segments, and each package fn's function and <Fn>Result (CN-03 to CN-05); and for a data emit each value's container, open, scratch size and the words both modes share (§8a.6 CS-23, §8a.12), with the @reload values' snapshot (§5.11), every one beginning with the emit's prefix, in the one scope of the C program, canon_c.h's identifiers included, and canon_c_bin.h's where the run has a data emit. Stage E reports E8005 and E8011 from its problems and across every package's C emits (CN-08); gen/c writes every name from its lookups and the C words (CN-11). It keeps the values the emit writes, each case's variant, the FindBy<F> names (whose meetings are E8005 finder) and every name but the runtime headers' that another package's C emit can meet.
type CNamePlan struct {
	p *Package
	e *Emit
	namer
	sc      *nameScope
	cycles  *ClassCycles
	values  []*Value
	caseOf  map[*Case]*Variant
	finders map[string]bool
	names   []cShared
	dataRun bool // the run has a c data emit (planCNames)

	viewless map[any]bool // the records and cases Viewless judged
}

// cShared is a name a C emit declares in the program's one scope, with its qualified origin and its item, and whether it is the include guard or a #define, whose meetings across packages take E8005 derived and define (DECISIONS 742).
type cShared struct {
	name, origin  string
	item          any
	guard, define bool
}

// PlanCNames is the type-level C name plan of p's c emit e, with every problem found (CODEGEN.md §3.3, §3.5); a types-mode emit selects no value, so its ids are the coded tables' alone (§8a.4 CS-09).
func PlanCNames(p *Package, e *Emit) *CNamePlan { return planCNames(p, e, false) }

// planCNames is PlanCNames in a run that has a c data emit, e's or another's, when dataRun: canon_c_bin.h's names are then in the program's scope (CN-08; DECISIONS 779 (2)).
func planCNames(p *Package, e *Emit, dataRun bool) *CNamePlan {
	pl := &CNamePlan{p: p, e: e, dataRun: dataRun || e.Mode == ModeData, namer: newNamer(p.Name, cValidIdent), cycles: NewClassCycles(), caseOf: map[*Case]*Variant{}, finders: map[string]bool{}, viewless: map[any]bool{}}
	pl.sc = pl.scope(e.CPrefix)
	for _, t := range p.Types {
		if v, ok := t.(*Variant); ok {
			for _, c := range v.Cases {
				pl.caseOf[c] = v
			}
		}
	}
	for _, v := range p.Values {
		if pl.writes(v) {
			pl.values = append(pl.values, v)
		}
	}
	pl.problems = cOverrideProblems(p)
	pl.declareAll()
	return pl
}

// Problems are the plan's problems, the invalid @c(name:) overrides first, then in declaration order.
func (pl *CNamePlan) Problems() []GoNameProblem { return pl.problems }

// Prefix is the emit's prefix, which begins every name (CN-01).
func (pl *CNamePlan) Prefix() string { return pl.e.CPrefix }

// Guard is the header's include guard, CANON_C_GEN_<package path with . → _>_H, with _<prefix> before _H when the prefix is not the default, so two emits of one package that one program links keep two guards (CN-08, CS-03; DECISIONS 743).
func (pl *CNamePlan) Guard() string {
	path := check.DefaultCPrefix(pl.p.Name)
	if pl.e.CPrefix != path {
		path += underscore + pl.e.CPrefix
	}
	return cruntime.CGuardStart + path + cruntime.CGuardEnd
}

// Holds reports a name the plan holds in the program's one scope (CN-08): one it declares, a #define of the package that stage E accepts, or a name of the runtime headers. A static name of the emit's .gen.c is none of them (DECISIONS 781 (6)).
func (pl *CNamePlan) Holds(name string) bool {
	_, held := pl.sc.names[name]
	return held
}

func (pl *CNamePlan) name(parts ...string) string {
	return pl.e.CPrefix + underscore + strings.Join(parts, underscore)
}

// cWord is the word a C name flattens: a valid @c(name:) override, else def (CN-10; an invalid one is E8011 override, and the plan builds on def so nothing cascades from it, DECISIONS 213).
func cWord(n NameOptions, def string) string {
	if n.Name != "" && identPattern.MatchString(n.Name) {
		return n.Name
	}
	return def
}

// typeWord is the word of a record, enum, variant or dependent type: its Canon name or its @c(name:); of a case, its class's, the variant's word and UpperCamel(c), or the case's @c(name:) whole, as C++ names its class (CN-02, CN-10, §3.3).
func (pl *CNamePlan) typeWord(class any) string {
	switch x := class.(type) {
	case *Record:
		return cWord(x.C, x.Name)
	case *Enum:
		return cWord(x.C, x.Name)
	case *Variant:
		return cWord(x.C, x.Name)
	case *Dependent:
		return cWord(x.C, x.Name)
	case *Case:
		return cWord(x.C, pl.typeWord(pl.caseOf[x])+UpperCamel(x.Name))
	}
	return ""
}

// fieldWord is a field's F: UpperCamel(f), or its @c(name:) (CN-04, CN-10).
func fieldWord(f *Field) string { return cWord(f.C, UpperCamel(f.Name)) }

// EnumName is an enum's type, pfx_E (CN-02).
func (pl *CNamePlan) EnumName(e *Enum) string { return pl.name(pl.typeWord(e)) }

// Enumerator is an enum member, pfx_E_m: m verbatim, escaped as C++ escapes it, or its @c(name:) (CN-02, §3.4).
func (pl *CNamePlan) Enumerator(e *Enum, m *EnumMember) string {
	return pl.name(pl.typeWord(e), cWord(m.C, cppVerbatim(m.Name)))
}

// EnumCount is an enum's member count, pfx_kECount (CN-02, CS-08).
func (pl *CNamePlan) EnumCount(e *Enum) string {
	return pl.name(cppConstPrefix + pl.typeWord(e) + cruntime.CCount)
}

// EnumLiveCount is the count of an enum's members not retired, pfx_kELiveCount (CS-08).
func (pl *CNamePlan) EnumLiveCount(e *Enum) string {
	return pl.name(cppConstPrefix + pl.typeWord(e) + cruntime.CLiveCount)
}

// Helper is the helper word of a C type, a constant or a view: <name>_<word> (pfx_E_ToName, pfx_<Rec>Id_FromWire, pfx_<NAME>_Len; CN-02, CS-08).
func (pl *CNamePlan) Helper(name, word string) string { return name + underscore + word }

// EnumOrdinalOfCode is a @codes enum's code index, the reference layout's pfx_d_EOrdinalOfCode (CS-08, §1.3).
func (pl *CNamePlan) EnumOrdinalOfCode(e *Enum) string {
	return pl.name(cruntime.CDetail, pl.typeWord(e)+cruntime.COrdinalOfCode)
}

// ViewName is the view of a record, variant, case with fields or dependent type, pfx_<T>View (CN-02, CS-20).
func (pl *CNamePlan) ViewName(class any) string { return pl.name(pl.typeWord(class) + cruntime.CView) }

// ViewGetter is the reader of an optional member of a view, pfx_<T>View_Get<F> (CN-02, CS-21).
func (pl *CNamePlan) ViewGetter(class any, f *Field) string {
	return pl.Helper(pl.ViewName(class), cruntime.CGet+fieldWord(f))
}

// KindName is a variant's kind enum, pfx_<X>Kind (CN-02, CS-08).
func (pl *CNamePlan) KindName(v *Variant) string { return pl.name(pl.typeWord(v) + cruntime.CKind) }

// KindMember is a case's kind enumerator, pfx_<X>Kind_<c>: c verbatim, escaped as C++ escapes it, or its @c(name:) (CN-02, §3.5).
func (pl *CNamePlan) KindMember(v *Variant, c *Case) string {
	return pl.Helper(pl.KindName(v), cWord(c.C, cppVerbatim(c.Name)))
}

// BranchName is a dependent type's branch enum, pfx_<D>Branch (CN-02, CS-08).
func (pl *CNamePlan) BranchName(d *Dependent) string {
	return pl.name(pl.typeWord(d) + cruntime.CBranch)
}

// BranchMember is a branch's enumerator, pfx_<D>Branch_<b>, b verbatim as C++'s (CN-02, §5.6).
func (pl *CNamePlan) BranchMember(d *Dependent, b *Branch) string {
	return pl.Helper(pl.BranchName(d), cppVerbatim(b.Name))
}

// IDName is the id enum of a table of rec, pfx_<Rec>Id (CN-02, CS-09).
func (pl *CNamePlan) IDName(rec *Record) string { return pl.name(pl.typeWord(rec) + cruntime.CID) }

// IDMember is a table key's enumerator, pfx_<Rec>Id_<key>, the key verbatim, escaped as C++ escapes it (CN-02, CS-09).
func (pl *CNamePlan) IDMember(rec *Record, key string) string {
	return pl.Helper(pl.IDName(rec), cppVerbatim(key))
}

// IDCount is an id's member count, pfx_k<Rec>IdCount (CS-09).
func (pl *CNamePlan) IDCount(rec *Record) string {
	return pl.name(cppConstPrefix + pl.typeWord(rec) + cruntime.CID + cruntime.CCount)
}

// IDOrdinalOfCode is a coded id's code index, pfx_d_<Rec>IdOrdinalOfCode (§3.3, §8a.4).
func (pl *CNamePlan) IDOrdinalOfCode(rec *Record) string {
	return pl.name(cruntime.CDetail, pl.typeWord(rec)+cruntime.CID+cruntime.COrdinalOfCode)
}

// ConstName is a constant, pfx_<NAME>: its name verbatim, or its @c(name:) (CN-02, CS-08).
func (pl *CNamePlan) ConstName(c *Const) string { return pl.name(cWord(c.C, c.Name)) }

// BoundName is a bound constant of field f of a record or case, pfx_<T>_k<F> + the path and side (CN-02, CS-08, §5.15).
func (pl *CNamePlan) BoundName(class any, f *Field, b BoundConst) string {
	return pl.name(pl.typeWord(class), cppConstPrefix+fieldWord(f)+boundSuffix(b))
}

// FindByName is a container's lookup by @stable field f, pfx_<V>_FindBy<F>, V and F UpperCamel of the Canon names, which an override does not change (CN-05, CS-10; the finder way out renames the field, DECISIONS 369).
func (pl *CNamePlan) FindByName(v *Value, f *Field) string {
	return pl.name(UpperCamel(v.Name), cruntime.CFindBy+UpperCamel(f.Name))
}

// cValidIdent is the namer's test of a derived C name: a plain identifier, neither a C23 or C++20 keyword, a reserved shape (_X, __, C17 §7.31's library shapes) nor a name of the C library list; reserved is set when it fails for one of those, E8011 cReserved or cLibrary (CODEGEN.md §3.5 CN-08), rather than for not being an identifier (E8011 derived).
func cValidIdent(name string) (ok, reserved bool) {
	if !identPattern.MatchString(name) {
		return false, false
	}
	if cReserved(name) || cLibraryNames()[name] {
		return false, true
	}
	return true, false
}

// cReserved reports a C or C++ keyword or a reserved shape (CN-08: E8011 cReserved).
func cReserved(name string) bool { return cKeywords()[name] || cReservedShape.MatchString(name) }

func cOnly(c []string, cpp map[string]bool) map[string]bool {
	return nameSet(slices.DeleteFunc(slices.Clone(c), func(k string) bool { return cpp[k] })...)
}
