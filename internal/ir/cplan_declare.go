package ir

import (
	"slices"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
)

// declareAll declares the plan's names in gen/c's order (CODEGEN.md §2.7, §3.5 CN-08): the include guard, the runtime headers' identifiers, the members of a data emit's containers in a run that has one, the pool, a data emit's define tables and its snapshot first, so that a clash is reported at the user's item; then each type, each constant, the table ids, the containers' FindBy<F>, the values, and the defines header's names last.
func (pl *CNamePlan) declareAll() {
	pl.fixed(pl.Guard(), true)
	for _, name := range cRuntimeNames(pl.dataRun) {
		pl.fixed(name, false)
	}
	if pl.dataRun {
		for _, name := range cruntime.ContainerMembers() {
			pl.fixed(name, false) // a #define of one is E8005, no name E8011 refuses (DECISIONS 781 (2))
		}
	}
	pl.put(pl.p.Name, nil, nil, foreignNote{}, pl.Pool)
	pl.declareDefineTables()
	pl.declareSnapshot()
	for _, t := range pl.p.Types {
		pl.declareType(t)
	}
	for _, c := range pl.p.Consts {
		pl.declareConst(c)
	}
	pl.declareIDs()
	pl.declareFinders()
	for _, v := range pl.values {
		pl.declareValue(v, pl.valueRoot(v), pl.p.Name+qnameSep+v.Name, v)
	}
	pl.declareFns()
	if pl.e.Mode != ModeTypes {
		pl.declareLookupParams()
	}
	pl.declareDefines()
}

// declareFns declares each package fn's names in a baked emit (CODEGEN.md §8a.7 CS-24, CS-25): the function pfx_<Fn> of a precomputed scalar result or of a lookup, and the value <Fn>Result a structured result is stored as (CL-19), each renamed by the fn's @c(name:) (DECISIONS 747 (1)).
func (pl *CNamePlan) declareFns() {
	if pl.e.Mode != ModeBaked {
		return
	}
	for _, fn := range pl.p.Fns {
		if fn.Kind == FnTranslated {
			continue
		}
		origin, r := pl.fnOrigin(fn), FnResult(fn)
		if r == nil || fn.Kind == FnLookup {
			pl.put(origin, fn, nil, foreignNote{}, func() string { return pl.FnName(fn) })
		}
		if r != nil {
			pl.declareValue(r, pl.resultRoot(fn), origin, fn)
		}
	}
}

// fixed holds a name the plan's own text writes, against the package: the include guard, which another package's C emit can meet (shared), or one of the runtime headers', which every C emit of a run holds alike.
func (pl *CNamePlan) fixed(name string, shared bool) {
	if _, held := pl.sc.names[name]; held {
		return
	}
	pl.sc.names[name] = pl.p.Name
	if shared {
		pl.names = append(pl.names, cShared{name: name, origin: pl.p.Name, guard: true})
	}
}

// put declares the name build gives for origin at item, built on the name of from (declareFrom), under note, and keeps it for the program's scope when it is a C name at all.
func (pl *CNamePlan) put(origin string, item, from any, note foreignNote, build func() string) {
	name := build()
	pl.noteDeclared(pl.sc, name, note, func() { pl.declareFrom(pl.sc, origin, item, derivation{from, build}) })
	if ok, _ := pl.ident(name); ok {
		pl.names = append(pl.names, cShared{name: name, origin: pl.qualified(origin), item: item})
	}
}

// putRaw declares a name the namer's identifier test does not judge, a #define of the defines header (CODEGEN.md §7.9), which meets the plan's names all the same.
func (pl *CNamePlan) putRaw(name, origin string, item any) {
	if pl.hold(pl.sc, name, origin, item) {
		pl.names = append(pl.names, cShared{name: name, origin: pl.qualified(origin), item: item, define: true})
	}
}

// hold declares in sc a name the plan judged already, a #define or a view member, reporting whether sc did not hold it: one it holds is E8005.
func (pl *CNamePlan) hold(sc *nameScope, name, origin string, item any) bool {
	if first, held := sc.names[name]; held {
		pl.collide(sc, name, first, origin, item)
		return false
	}
	sc.names[name] = origin
	if sc.items == nil {
		sc.items = map[string]any{}
	}
	sc.items[name] = item
	return true
}

// declareType declares a type's names: an enum's, a record's view, a variant's view, kind enum and case views, a dependent type's view and branch enum (CN-02).
func (pl *CNamePlan) declareType(t Type) {
	switch x := t.(type) {
	case *Enum:
		pl.declareEnum(x)
	case *Record:
		if !pl.Viewless(x) {
			pl.declareClass(x, x.QName(), nil, x.Fields)
			pl.declareMembers(pl.ViewName(x), x.QName(), x.Fields, x.Methods)
			pl.declareResultGetters(x, x.QName(), x.Methods)
		}
	case *Variant:
		pl.declareVariant(x)
	case *Dependent:
		pl.declareDependent(x)
	}
}

// declareEnum declares an enum pfx_E, its count, its helpers (with retired members its live count and LiveMember; with @codes FromCode, ToPosition and the code index), then its members (CN-02, CS-08).
func (pl *CNamePlan) declareEnum(e *Enum) {
	origin := e.QName()
	pl.put(origin, e, nil, foreignNote{}, func() string { return pl.EnumName(e) })
	for _, build := range pl.enumBuilders(e) {
		pl.put(origin, e, e, foreignNote{}, build)
	}
	for _, m := range e.Members {
		pl.put(origin+qnameSep+m.Name, m, unlessOverridden(m.C, e), foreignNote{}, func() string { return pl.Enumerator(e, m) })
	}
}

// enumBuilders build an enum's count and helpers (CS-08).
func (pl *CNamePlan) enumBuilders(e *Enum) []func() string {
	helper := func(word string) func() string { return func() string { return pl.Helper(pl.EnumName(e), word) } }
	out := []func() string{func() string { return pl.EnumCount(e) }}
	for _, w := range cEnumHelpers {
		out = append(out, helper(w))
	}
	if retiredMembers(e) {
		out = append(out, func() string { return pl.EnumLiveCount(e) }, helper(cruntime.CLiveMember))
	}
	if e.Codes != nil {
		out = append(out, helper(cruntime.CFromCode), helper(cruntime.CToPosition), func() string { return pl.EnumOrdinalOfCode(e) })
	}
	return out
}

// retiredMembers reports an enum holding a retired member.
func retiredMembers(e *Enum) bool {
	for _, m := range e.Members {
		if m.Retired {
			return true
		}
	}
	return false
}

// declareClass declares the view of a record or case, built on the name of from, then its optional members' readers and its fields' bound constants (CN-02, CS-20, CS-21, CS-08).
func (pl *CNamePlan) declareClass(class any, origin string, from any, fields []*Field) {
	pl.put(origin, class, from, foreignNote{}, func() string { return pl.ViewName(class) })
	for _, f := range fields {
		at := origin + qnameSep + f.Name
		if f.Optional && viewHolds(f) {
			pl.put(at, f, class, foreignNote{}, func() string { return pl.ViewGetter(class, f) })
		}
		for _, b := range FieldBounds(f) {
			pl.put(at, f, class, foreignNote{}, func() string { return pl.BoundName(class, f, b) })
		}
	}
}

// declareResultGetters declares the reader of each optional stored result's presence bit and member (CS-21; DECISIONS 747 (7), 780 (1)).
func (pl *CNamePlan) declareResultGetters(class any, origin string, fns []*ExportFn) {
	for _, fn := range fns {
		if OptionalResult(fn) {
			pl.put(origin+qnameSep+fn.Name, fn, class, foreignNote{}, func() string { return pl.ViewResultGetter(class, fn) })
		}
	}
}

// declareVariant declares a variant's view, its kind enum with its helpers and members, then the view of each case with fields (CN-02, CS-08, CS-20).
func (pl *CNamePlan) declareVariant(v *Variant) {
	origin := v.QName()
	pl.put(origin, v, nil, foreignNote{}, func() string { return pl.ViewName(v) })
	pl.put(origin, v, v, foreignNote{}, func() string { return pl.KindName(v) })
	for _, w := range cKindHelpers {
		pl.put(origin, v, v, foreignNote{}, func() string { return pl.Helper(pl.KindName(v), w) })
	}
	for _, c := range v.Cases {
		pl.put(origin+qnameSep+c.Name, c, unlessOverridden(c.C, v), foreignNote{}, func() string { return pl.KindMember(v, c) })
	}
	for _, c := range v.Cases {
		if len(c.Fields) > 0 && !pl.Viewless(c) {
			pl.declareClass(c, origin+qnameSep+c.Name, unlessOverridden(c.C, v), c.Fields)
			pl.declareMembers(pl.ViewName(c), origin+qnameSep+c.Name, c.Fields, c.Methods)
			pl.declareResultGetters(c, origin+qnameSep+c.Name, c.Methods)
		}
	}
	pl.declareCaseMembers(v)
}

// declareDependent declares a dependent type's view and its branch enum with its members, which no @c(name:) renames (CN-02, CS-20).
func (pl *CNamePlan) declareDependent(d *Dependent) {
	origin := d.QName()
	pl.put(origin, d, nil, foreignNote{}, func() string { return pl.ViewName(d) })
	pl.put(origin, d, d, foreignNote{}, func() string { return pl.BranchName(d) })
	for _, b := range d.Branches {
		pl.put(origin+qnameSep+b.Name, d, d, foreignNote{derived: true, owner: d}, func() string { return pl.BranchMember(d, b) })
	}
	pl.declareBranchMembers(d)
}

// declareConst declares a constant's macro, or a list or map constant's accessors, which has none (CN-02, CS-08).
func (pl *CNamePlan) declareConst(c *Const) {
	origin, words := pl.p.Name+qnameSep+c.Name, cConstHelpers[c.Type.Kind]
	if len(words) == 0 {
		pl.put(origin, c, nil, foreignNote{}, func() string { return pl.ConstName(c) })
	}
	for _, w := range words {
		pl.put(origin, c, nil, foreignNote{}, func() string { return pl.Helper(pl.ConstName(c), w) })
	}
}

// declareIDs declares the id of each public table in a baked emit, of each coded table in every mode (CS-09): two tables of one record meet in its id (E8005 idType).
func (pl *CNamePlan) declareIDs() {
	for _, v := range pl.p.Values {
		if rec := tableRecord(v); rec != nil && (pl.e.Mode == ModeBaked || v.Type.Coded != nil) {
			pl.declareID(v, rec)
		}
	}
}

// declareID declares table v's id pfx_<Rec>Id, its count and helpers, then its keys' enumerators: the helpers and keys are built on the record's name and on keys no @c(name:) renames, so two of them meet as E8005 derived (DECISIONS 458).
func (pl *CNamePlan) declareID(v *Value, rec *Record) {
	origin, keyed := pl.p.Name+qnameSep+v.Name, foreignNote{derived: true, owner: rec}
	pl.put(origin, v, rec, foreignNote{}, func() string { return pl.IDName(rec) })
	builders := []func() string{func() string { return pl.IDCount(rec) }}
	words := cIDHelpers
	if v.Type.Coded != nil {
		words = append(slices.Clip(words), cruntime.CFromCode, cruntime.CToPosition)
		builders = append(builders, func() string { return pl.IDOrdinalOfCode(rec) })
	}
	for _, w := range words {
		builders = append(builders, func() string { return pl.Helper(pl.IDName(rec), w) })
	}
	for _, build := range builders {
		pl.put(origin, v, rec, keyed, build)
	}
	for _, key := range idKeys(v) {
		pl.put(origin+qnameSep+key, v, rec, keyed, func() string { return pl.IDMember(rec, key) })
	}
}

// idKeys are a table's keys in entry order: its value's, or a coded table's as its declaration writes them when the value is not evaluated (an unselected package).
func idKeys(v *Value) []string {
	if len(v.IDs) == 0 && v.Type.Coded != nil {
		return v.Type.Coded.Keys
	}
	return v.IDs
}

// declareFinders declares each container's FindBy<F>, of those the emit writes, per @stable field, a coded table's code field among them, which finds through its id (CN-05, CS-10; DECISIONS 619).
func (pl *CNamePlan) declareFinders() {
	for _, v := range pl.values {
		rec := containerRecord(v)
		if !IsContainer(v) || rec == nil {
			continue
		}
		for _, f := range rec.Fields {
			if !findsBy(f) {
				continue
			}
			pl.finders[pl.FindByName(v, f)] = true
			pl.put(pl.p.Name+qnameSep+v.Name+qnameSep+f.Name, f, nil, foreignNote{}, func() string { return pl.FindByName(v, f) })
		}
	}
}

// declareDefines declares the defines header's names, which a C emit writes (CODEGEN.md §8a.1 CS-01, DECISIONS 733) and which meet every C name (CN-08): a name E8011 refuses is no define (DECISIONS 213), and one a line before wrote is E8005 define's.
func (pl *CNamePlan) declareDefines() {
	seen := map[string]bool{}
	for _, d := range CppDefineLines(pl.p) {
		if seen[d.Name] || defineProblem(d.Name) != nil || cDefineReserved(d.Name, pl.dataRun) {
			continue
		}
		seen[d.Name] = true
		pl.putRaw(d.Name, pl.qualified(d.origin()), d.decl())
	}
}

// cRuntimeNames are the names the runtime headers hold in the program's one scope (CN-08): canon_c.h's identifiers and, in a run with a c data emit, canon_c_bin.h's and the parameters of a data emit's opens, which a program without one gives up to no rule (DECISIONS 713, 779 (2)).
func cRuntimeNames(dataRun bool) []string {
	if !dataRun {
		return cruntime.Identifiers()
	}
	return slices.Concat(cruntime.Identifiers(), cruntime.BinIdentifiers(), cOpenParams)
}

// cDefineReserved reports a define name a package with a C emit may not write besides C++'s rules: a keyword of C23 that C++20 lacks, or one of cRuntimeNames, a run's with a c data emit when dataRun (CN-08, DECISIONS 733, 739, 779 (2)).
func cDefineReserved(name string, dataRun bool) bool {
	return cOnlyKeywords()[name] || cHeaderNames()[name] || dataRun && cDataNames()[name]
}

// cOverrideProblems are p's @c(name:) overrides that are no C identifier (CN-10: E8011 override with target c), in declaration order: every c emit judges them, whatever its mode.
func cOverrideProblems(p *Package) []GoNameProblem {
	var out []GoNameProblem
	add := func(item any, origin string, n NameOptions) {
		if n.Name != "" && !identPattern.MatchString(n.Name) {
			out = append(out, GoNameProblem{Kind: GoOverrideInvalid, Name: n.Name, Origin: origin, Item: item})
		}
	}
	for _, t := range p.Types {
		cTypeOverrides(t, add)
	}
	for _, c := range p.Consts {
		add(c, p.Name+qnameSep+c.Name, c.C)
	}
	for _, v := range p.Values {
		add(v, p.Name+qnameSep+v.Name, v.C)
	}
	for _, fn := range p.Fns {
		add(fn, p.Name+qnameSep+fn.Name, fn.C)
	}
	return out
}

// cTypeOverrides passes each @c(name:) of a type and of what it holds to add.
func cTypeOverrides(t Type, add func(any, string, NameOptions)) {
	fields := func(owner string, fs []*Field, fns []*ExportFn) {
		for _, f := range fs {
			add(f, owner+qnameSep+f.Name, f.C)
		}
		for _, fn := range fns {
			add(fn, owner+qnameSep+fn.Name, fn.C)
		}
	}
	switch x := t.(type) {
	case *Record:
		add(x, x.QName(), x.C)
		fields(x.QName(), x.Fields, x.Methods)
	case *Enum:
		add(x, x.QName(), x.C)
		for _, m := range x.Members {
			add(m, x.QName()+qnameSep+m.Name, m.C)
		}
	case *Variant:
		add(x, x.QName(), x.C)
		for _, c := range x.Cases {
			add(c, x.QName()+qnameSep+c.Name, c.C)
			fields(x.QName()+qnameSep+c.Name, c.Fields, c.Methods)
		}
	case *Dependent:
		add(x, x.QName(), x.C)
	}
}
