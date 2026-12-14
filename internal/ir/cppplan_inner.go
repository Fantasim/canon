package ir

import (
	"maps"
	"slices"

	"github.com/fantasim/canonlang/internal/types"
)

// declareDetail declares detail's access struct with its loaders and resolvers (a baked emit's Data, Build, Get and constexpr cells), the @codes enums' ordinals, the closed, kind and id enums' name, wire and order tables and the opened enums' wire tables (§5.2, §5.3), the make struct (§5.14), the decoders when a class is decoded and the readers of other packages' classes (§2.8), each dependent type's Decode<Alias>, each translated method's pure function <Class>_<fn>, a baked emit's key-read helpers (CODEGEN.md §2.7 step 4, §3.3, §5.6, §5.10, §7.6; DECISIONS 531 (D-KEYREAD)), and the input namespace (§7.7).
func (pl *CppNamePlan) declareDetail() {
	sc := pl.scope(cppDetail)
	access := pl.AccessName()
	var members *nameScope
	pl.localInner(sc, access, pl.p.Name, nil, meetsNever)
	pl.declareOrdinals(sc)
	pl.declareCodedOrdinals(sc)
	pl.declareEnumTables(sc)
	pl.declareCodedTables(sc)
	pl.declareWireTables(sc)
	pl.declareMake(sc)
	pl.declareNoDefaults(sc)
	pl.declareElems(sc)
	if pl.baked() {
		pl.declareBakedDetail(sc, pl.accessScope(access))
		pl.declareFindTables(sc)
		pl.declareKeyHelpers(sc)
		pl.reserveBulk()
	} else {
		members = pl.declareAccess(access)
		pl.declareDecoders(sc)
		pl.declareReaders(sc)
		pl.declareBranchTables(sc)
		pl.declareDataDetail(sc)
	}
	for _, m := range pl.methods() {
		pl.innerOwn(sc, m, meetsNever, func() string { return pl.PureName(pl.className(m.class), m.fn) })
	}
	pl.declareSplitPures(sc)
	for _, d := range emitDefineRefs(pl.p, pl.e) {
		pl.noteDeclared(sc, pl.DefinesName(d), foreignNote{derived: true}, func() { pl.declareInner(sc, pl.DefinesName(d), d.Pkg+qnameSep+d.Value, d) })
	}
	pl.declareInputSlots(sc)
	if members != nil {
		pl.hideDeclared(members, sc)
	}
}

// declareDecoders declares, in a types emit, detail's Decode overloads when a class is decoded, and each dependent type's Decode<Alias> (CODEGEN.md §5.6, §7.2); a data emit reads no JSON.
func (pl *CppNamePlan) declareDecoders(sc *nameScope) {
	if pl.data() {
		return
	}
	if len(pl.classes()) > 0 {
		pl.declareInner(sc, CppDecode, pl.p.Name, nil)
		pl.shareAs(pl.e.Namespace+cppScope+cppDetail, CppDecode, pl.p.Name, nil, meetsOverload)
		pl.reserveDecodeParts()
	}
	for _, t := range pl.p.Types {
		if d, ok := t.(*Dependent); ok {
			pl.renamed(sc, pl.Dependent(d).Decode, func() { pl.shareInner(sc, pl.Dependent(d).Decode, d.QName(), d) })
		}
	}
}

// reserveDecodeParts is E8005 for a namespace name a Decode<N> part of the access struct hides where Decode names it, whatever the decoded classes' width (CODEGEN.md §2.11, §3.5, DECISIONS 435).
func (pl *CppNamePlan) reserveDecodeParts() {
	for _, name := range slices.Sorted(maps.Keys(pl.ns.names)) {
		if numbered(name, CppDecode) {
			pl.collide(pl.ns, name, pl.ns.names[name], pl.p.Name, pl.ns.items[name]) // at the user's declaration
		}
	}
}

// declareInner declares a name of detail or conformance, which inside that namespace hides the namespace's own name, which detail's decoders and conformance's vectors name: a namespace name equal to it collides (log-2026-09-24 "ir plans review", "Owed (C++ plan)").
func (pl *CppNamePlan) declareInner(sc *nameScope, name, origin string, item any) {
	if first, ok := pl.ns.names[name]; ok {
		pl.record(originPair{first, origin}, GoNameProblem{Kind: GoCollision, Scope: sc.what, Name: name, First: first, Origin: origin, Item: pl.nsItems[name]}, pl.heldNote(pl.ns, name, first))
	}
	pl.declare(sc, name, origin, item)
}

// shareInner is declareInner for a name the header declares, which the other packages of the namespace share (CODEGEN.md §3.5).
func (pl *CppNamePlan) shareInner(sc *nameScope, name, origin string, item any) {
	pl.localInner(sc, name, origin, item, meetsNever)
}

// localInner is shareInner for a name of meets kind: a conformance file's anonymous namespace holds names local to it, which hide the namespace's names of every package it sees (log-2026-09-24 "Owed (C++ plan)").
func (pl *CppNamePlan) localInner(sc *nameScope, name, origin string, item any, meets cppMeet) {
	pl.declareInner(sc, name, origin, item)
	pl.shareAs(pl.e.Namespace+cppScope+sc.what, name, origin, item, meets)
}

// innerFrom is localInner for the name build makes of m on its class's name, unless it is the class's E8011 (builtOnRefused, decision 213).
func (pl *CppNamePlan) innerFrom(sc *nameScope, m cppMethod, meets cppMeet, build func() string) {
	if name := build(); !pl.builtOnRefused(name, m.fn, derivation{m.class, build}) {
		pl.localInner(sc, name, m.origin, m.fn, meets)
	}
}

// ownerName is m's class name, "" for a package fn.
func (pl *CppNamePlan) ownerName(m cppMethod) string {
	if m.class == nil {
		return ""
	}
	return pl.className(m.class)
}

// cppMethod is a translated method with its class and its name in messages; a package fn has no class.
type cppMethod struct {
	fn     *ExportFn
	class  any
	origin string
}

// methods are the translated methods in class order.
func (pl *CppNamePlan) methods() []cppMethod {
	var out []cppMethod
	for _, c := range pl.classes() {
		_, fns := classBody(c)
		for _, fn := range fns {
			if fn.Kind == FnTranslated {
				out = append(out, cppMethod{fn: fn, class: c, origin: pl.classOrigin(c) + qnameSep + fn.Name})
			}
		}
	}
	return out
}

// declareConformance declares the conformance namespace: its capture and show helpers, Run<P>Conformance, each translated fn's vector struct and table, the methods' then the package fns', with the struct's fields (CONFORMANCE.md §7).
func (pl *CppNamePlan) declareConformance() {
	methods := pl.methods()
	var fns []*ExportFn
	for _, fn := range pl.p.Fns {
		if fn.Kind == FnTranslated {
			fns = append(fns, fn)
		}
	}
	if len(methods)+len(fns) == 0 {
		return
	}
	sc := pl.scope(cppConformance)
	for _, n := range cppConformanceOwn {
		pl.localInner(sc, n, cppConformance, nil, meetsLocal)
	}
	if pl.showsOptional(methods, fns) {
		pl.localInner(sc, cppShow, cppConformance, nil, meetsLocal)
	}
	pl.localInner(sc, pl.RunConformanceName(), pl.p.Name, nil, meetsNever)
	for _, m := range methods {
		pl.declareVectors(sc, m)
	}
	for _, fn := range fns {
		pl.declareVectors(sc, cppMethod{fn: fn, origin: pl.fnOrigin(fn)})
	}
}

// declareVectors declares a fn's vector struct, its fields and table, built on its class's name, and the pool of each list input (CONFORMANCE.md §7.2; DECISIONS 527 (D-RECRESULT), 528 (D-STRUCTVEC)): an input taking a column's name or the code's is escaped with `_`.
func (pl *CppNamePlan) declareVectors(sc *nameScope, m cppMethod) {
	fn, origin := m.fn, m.origin
	vec := pl.Vector(pl.ownerName(m), fn)
	pl.innerOwn(sc, m, meetsLocal, func() string { return pl.Vector(pl.ownerName(m), fn).Struct })
	pl.innerOwn(sc, m, meetsLocal, func() string { return pl.Vector(pl.ownerName(m), fn).Table })
	fields := pl.scope(vec.Struct)
	fields.hidden = pl.signatureTypes(fn)
	own := vectorOwn(fn, "")
	for _, in := range vectorInputs(fn) {
		field := pl.FnParam(in.name)
		if slices.Contains(own, in.name) {
			field = in.name + underscore
		}
		pl.declareOwn(fields, field, origin+qnameSep+in.name, fn)
		if in.t.Kind == types.List {
			pl.innerOwn(sc, m, meetsLocal, func() string { return pl.Pool(pl.ownerName(m), fn, field) })
		}
	}
	for _, n := range own {
		pl.declare(fields, n, origin, fn)
	}
}

// declareAllParams declares the parameters of every lookup and translated fn, the methods' and the package's, in every mode (CODEGEN.md §3.4).
func (pl *CppNamePlan) declareAllParams() {
	for _, c := range pl.classes() {
		_, fns := classBody(c)
		for _, fn := range fns {
			if fn.Kind != FnPrecomputed {
				pl.declareParams(cppMethod{fn: fn, class: c, origin: pl.classOrigin(c) + qnameSep + fn.Name})
			}
		}
	}
	for _, fn := range pl.p.Fns {
		if fn.Kind != FnPrecomputed {
			pl.declareParams(cppMethod{fn: fn, origin: pl.fnOrigin(fn)})
		}
	}
}

// declareParams declares fn's reads and parameters as the function spells them (FnParam), a structured parameter by its reads: two that meet are E8005 `derived`, rename one of them in Canon (CODEGEN.md §3.4; DECISIONS 442). The scope is no scope of the generated files and checks no identifier: the parameter's own name is judged where it is declared.
func (pl *CppNamePlan) declareParams(m cppMethod) {
	sc := &nameScope{what: m.origin + goParamsSuffix, names: map[string]string{}, items: map[string]any{}}
	for _, in := range vectorInputs(m.fn) {
		name, origin := pl.FnParam(in.name), m.origin+qnameSep+in.name
		pl.noteDeclared(sc, name, foreignNote{derived: true}, func() {
			if first, ok := sc.names[name]; ok {
				pl.collide(sc, name, first, origin, m.fn)
				return
			}
			sc.names[name], sc.items[name] = origin, m.fn
		})
	}
}

// FnParam is a parameter or read of a translated fn or lookup as its body and signature spell it: cppParamName's, and `_` more when it is the C++ name of a package fn or the pure name of a translated method, called or not, which the body may name (`Helper(Helper)`) (CODEGEN.md §3.4).
func (pl *CppNamePlan) FnParam(name string) string {
	out := cppParamName(name)
	if pl.fnNames()[out] {
		return out + underscore
	}
	return out
}

// fnNames are the C++ names of the package fns and the pure names of the translated methods.
func (pl *CppNamePlan) fnNames() map[string]bool {
	if pl.fns != nil {
		return pl.fns
	}
	pl.fns = map[string]bool{}
	for _, fn := range pl.p.Fns {
		pl.fns[pl.FnName(fn)] = true
	}
	for _, m := range pl.methods() {
		pl.fns[pl.PureName(pl.ownerName(m), m.fn)] = true
	}
	return pl.fns
}

// vectorInput is one input column of a vector: a read, or a declared parameter that is not structured (its reads are its columns, CONFORMANCE.md §7.2).
type vectorInput struct {
	name string
	t    TypeRef
}

// vectorInputs are fn's input columns, the reads then the parameters.
func vectorInputs(fn *ExportFn) []vectorInput {
	var out []vectorInput
	for _, r := range fn.Reads {
		out = append(out, vectorInput{r.Name, r.Type})
	}
	for _, p := range fn.Params {
		if !Structured(p.Type) {
			out = append(out, vectorInput{p.Name, p.Type})
		}
	}
	return out
}

// showsOptional reports a translated fn with an optional input, a read or a scalar parameter: the conformance file then writes Show (CONFORMANCE.md §7.2; DECISIONS 525 (D-OPTPARAM)).
func (pl *CppNamePlan) showsOptional(methods []cppMethod, fns []*ExportFn) bool {
	return slices.ContainsFunc(methods, func(m cppMethod) bool { return showsOptionalInput(m.fn) }) || slices.ContainsFunc(fns, showsOptionalInput)
}

// declareAccess declares the access struct's members (CODEGEN.md §7.6): Load<V> per value that is not @reload, LoadSnapshot with @reload values, Resolve when a class resolves a ref at load.
func (pl *CppNamePlan) declareAccess(access string) *nameScope {
	sc := pl.accessScope(access)
	for _, v := range pl.values {
		if !v.Reload { // the snapshot's loader reads it
			pl.declareDerived(sc, pl.AccessLoader(v), v)
		}
	}
	pl.declareBinHeads(sc)
	pl.declareDataAccess(sc)
	if pl.reloads() {
		pl.declare(sc, pl.AccessSnapshotLoader(), pl.p.Name, nil)
	}
	if slices.ContainsFunc(pl.classes(), func(c any) bool { return pl.walks(c, map[any]bool{}) }) {
		pl.declare(sc, CppResolve, pl.p.Name, nil)
	}
	return sc
}

// declareSplitPures declares in detail the pure function `<fn>` of each package-level translated fn whose public function PublicApart sets apart (a structured parameter; a sized integer, Duration or optional of either as the result), as SplitPureName names it (CODEGEN.md §5.10; DECISIONS 524 (D-STRUCTPARAM), 644 (D-FNRESULT)): built on the fn's Canon name, which @cpp(name:) does not change.
func (pl *CppNamePlan) declareSplitPures(sc *nameScope) {
	for _, fn := range pl.p.Fns {
		if name := pl.SplitPureName(fn); name != "" {
			origin := pl.fnOrigin(fn)
			pl.noteDeclared(sc, name, foreignNote{derived: true}, func() { pl.localInner(sc, name, origin, fn, meetsNever) })
		}
	}
}
