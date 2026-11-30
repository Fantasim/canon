package ir

import (
	"maps"
	"slices"

	"github.com/fantasim/canonlang/internal/types"
)

// classScope opens a class's scope; a member named like a type its body names hides it (CODEGEN.md §3.5).
func (pl *CppNamePlan) classScope(name, origin string, class any) *nameScope {
	sc := pl.scope(name)
	sc.hidden = map[string]string{name: origin}
	switch x := class.(type) {
	case *Variant:
		sc.hidden[pl.KindName(x)] = x.QName()
		for _, c := range casesWithFields(x) {
			sc.hidden[pl.className(c)] = pl.classOrigin(c)
		}
	case *Dependent:
		sc.hidden[pl.Dependent(x).Branch] = x.QName()
		for _, b := range x.Branches {
			pl.namedIn(&b.Type, sc.hidden)
		}
	default:
		fields, fns := classBody(class)
		for _, f := range fields {
			pl.namedIn(&f.Type, sc.hidden)
		}
		for _, fn := range fns {
			pl.namedIn(&fn.Result, sc.hidden)
			for _, p := range fn.Params {
				pl.namedIn(&p.Type, sc.hidden)
			}
		}
	}
	return sc
}

// namedIn adds the own types t names unqualified, itself or through elements, keys and ref targets.
func (pl *CppNamePlan) namedIn(t *TypeRef, out map[string]string) {
	if t == nil {
		return
	}
	if n := t.Named; n != nil && PkgOf(n) == pl.p.Name {
		out[pl.TypeName(n)] = n.QName()
	}
	if v, ok := t.Named.(*Variant); ok && t.Kind == types.Case && t.Case != nil && v.Pkg == pl.p.Name {
		out[pl.CaseName(v, t.Case)] = v.QName() + qnameSep + t.Case.Name
	}
	if t.Ref != nil && t.Ref.Elem != nil && PkgOf(t.Ref.Elem) == pl.p.Name {
		out[pl.TypeName(t.Ref.Elem)] = t.Ref.Elem.QName()
	}
	pl.namedIn(t.Elem, out)
	pl.namedIn(t.Key, out)
}

// snapshotHidden hides the snapshot's own name and each @reload value's type (CODEGEN.md §5.11).
func (pl *CppNamePlan) snapshotHidden(sc *nameScope) {
	sc.hidden = map[string]string{sc.what: pl.p.Name}
	for _, v := range pl.values {
		switch {
		case !v.Reload:
		case v.Type.Kind == types.Record:
			pl.namedIn(&v.Type, sc.hidden)
		default:
			sc.hidden[pl.ContainerName(v)] = pl.valueOrigin(v)
		}
	}
}

// containerScope opens a container's scope, hiding its own name and its rows' types (CODEGEN.md §5.9).
func (pl *CppNamePlan) containerScope(v *Value, name string) *nameScope {
	sc := pl.scope(name)
	sc.hidden = map[string]string{name: pl.valueOrigin(v)}
	pl.rowTypes(v, sc.hidden)
	return sc
}

// rowTypes adds a container's row record and its key and @stable fields' types (CODEGEN.md §5.9).
func (pl *CppNamePlan) rowTypes(v *Value, out map[string]string) {
	rec := containerRecord(v)
	if rec == nil {
		return
	}
	out[pl.TypeName(rec)] = rec.QName()
	for _, f := range rec.Fields {
		if findsBy(f) || v.Type.KeyedBy != nil && f.Name == v.Type.KeyedBy.Name {
			pl.namedIn(&f.Type, out)
		}
	}
}

// accessScope opens detail's access struct, hiding its own name and its loaders' types (CODEGEN.md §7.6).
func (pl *CppNamePlan) accessScope(access string) *nameScope {
	sc := pl.scope(access)
	sc.hidden = map[string]string{access: pl.p.Name}
	for _, v := range pl.values {
		pl.namedIn(&v.Type, sc.hidden)
		if IsContainer(v) {
			sc.hidden[pl.ContainerName(v)] = pl.valueOrigin(v)
			pl.rowTypes(v, sc.hidden)
		}
	}
	if pl.reloads() {
		sc.hidden[pl.SnapshotName()] = pl.p.Name
	}
	for _, c := range pl.classes() {
		if pl.walks(c, map[any]bool{}) {
			sc.hidden[pl.className(c)] = pl.classOrigin(c)
		}
	}
	return sc
}

// hideDeclared is E8005 for an access member named like a name the plan declares in the emit's namespace or in detail: types, enum helpers and tables, constants, containers, readers, functions. A cut decoder is a set of Decode<N> members of the access struct (CODEGEN.md §2.11), so a name its body uses unqualified is hidden by a member of that name, which no size-independent rule can tell from one it does not use; the whole declared set keeps the verdict the same for every data (§3.5). Not a collision: the member's own free forwarder, declared for the same item (the free Load<V> of a value of another package's record), which denotes the same loader; a name the generator fixes, which no decoder body uses (LoadInputs; hideExempt in the test pins the set); a name already reported.
func (pl *CppNamePlan) hideDeclared(access, detail *nameScope) {
	for _, name := range slices.Sorted(maps.Keys(access.names)) {
		for _, sc := range []*nameScope{pl.ns, detail} {
			first, ok := sc.names[name]
			if !ok || pl.reportedName(name) {
				continue
			}
			if item := sc.items[name]; item != nil && item != access.items[name] {
				pl.collide(access, name, first, access.names[name], access.items[name])
			}
		}
	}
}

// reportedName reports a name that is already a collision of the plan, one finding per name.
func (pl *CppNamePlan) reportedName(name string) bool {
	return slices.ContainsFunc(pl.problems, func(p GoNameProblem) bool { return p.Kind == GoCollision && p.Name == name })
}

// signatureTypes are the own types fn's C++ signature and conformance vector name.
func (pl *CppNamePlan) signatureTypes(fn *ExportFn) map[string]string {
	out := map[string]string{}
	pl.namedIn(&fn.Result, out)
	for _, r := range fn.Reads {
		pl.namedIn(&r.Type, out)
	}
	for _, p := range fn.Params {
		pl.namedIn(&p.Type, out)
	}
	return out
}

// checkSignatures checks each export fn's parameter list, the methods' then the package fns'.
func (pl *CppNamePlan) checkSignatures() {
	for _, c := range pl.classes() {
		_, fns := classBody(c)
		for _, fn := range fns {
			pl.checkSignature(pl.classOrigin(c)+qnameSep+fn.Name, fn)
		}
	}
	for _, fn := range pl.p.Fns {
		pl.checkSignature(pl.fnOrigin(fn), fn)
	}
}

// checkSignature is E8005 at a parameter of fn named like a type its signature names (CODEGEN.md §3.5), but at one E8011 already reported (checkParamIdents): its name is no identifier, whatever it collides with; in a baked emit, at a translated fn's input named like a key-read helper its body calls (keyInputs).
func (pl *CppNamePlan) checkSignature(origin string, fn *ExportFn) {
	if pl.baked() && fn.Kind == FnTranslated {
		pl.keyInputs(origin, fn, cppVerbatim)
	}
	unusable := pl.checkParamIdents(origin, fn)
	named := pl.signatureTypes(fn)
	params := &nameScope{what: origin + goParamsSuffix}
	for _, r := range fn.Reads {
		if first, ok := named[cppVerbatim(r.Name)]; ok {
			pl.collide(params, cppVerbatim(r.Name), first, origin+qnameSep+r.Name, fn)
		}
	}
	for _, p := range fn.Params {
		if first, ok := named[cppVerbatim(p.Name)]; ok && !unusable[p.Name] {
			pl.collide(params, cppVerbatim(p.Name), first, origin+qnameSep+p.Name, p)
		}
	}
}

// checkParamIdents is E8011 at a parameter of a lookup or precomputed fn whose verbatim C++ name is no usable identifier: a keyword, a reserved name or a standard macro (CODEGEN.md §3.4, DECISIONS 388); a translated fn's are the conformance fields'. It returns the names it reported.
func (pl *CppNamePlan) checkParamIdents(origin string, fn *ExportFn) map[string]bool {
	reported := map[string]bool{}
	if fn.Kind == FnTranslated {
		return reported
	}
	for _, p := range fn.Params {
		if ok, reserved := cppValidIdent(cppVerbatim(p.Name)); !ok {
			reported[p.Name] = true
			pl.problems = append(pl.problems, GoNameProblem{Kind: GoNotIdentifier, Scope: origin + goParamsSuffix, Name: cppVerbatim(p.Name), Origin: origin + qnameSep + p.Name, Item: p, Reserved: reserved})
		}
	}
	return reported
}
