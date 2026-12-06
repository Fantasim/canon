package ir

import "github.com/fantasim/canonlang/internal/types"

// TSOpenNames are the names an opened enum adds in TypeScript (CODEGEN.md §5.2, DECISIONS 362): `<E>Known`, the closed union; `is<E>Known`; `<e>Name`, e lowerCamel of the enum's TypeScript name.
type TSOpenNames struct {
	Known, IsKnown, Name string
}

// TSOpenEnumNames are the names opened enum e adds in TypeScript.
func TSOpenEnumNames(e *Enum) TSOpenNames { return tsOpenNames(tsName(e)) }

// TSOpenIDNames are the names a coded id named id adds when its ts types emit opens it: its Known and IsKnown; an id's keys are its names, so it has no Name (CODEGEN.md §5.3, DECISIONS 362, 619).
func TSOpenIDNames(id string) TSOpenNames {
	n := tsOpenNames(id)
	return TSOpenNames{Known: n.Known, IsKnown: n.IsKnown}
}

// tsOpenNames are the names an opened enum or coded id named name adds (DECISIONS 362, 619).
func tsOpenNames(name string) TSOpenNames {
	return TSOpenNames{Known: name + openKnown, IsKnown: tsIsPrefix + name + openKnown, Name: TSLowerCamel(name) + tsNameSuffix}
}

// TSFromCodeName is lowerCamel(name) + FromCode, of an @codes enum or a coded id named name (CODEGEN.md §5.2, §5.3; DECISIONS 620).
func TSFromCodeName(name string) string { return TSLowerCamel(name) + fromCodeSuffix }

// declareCodedFields declares, for the first table field holding the record of a coded table, that record's id again: its rows' CanonRow id is the one id type of the record, so it is E8005 `idType` (CODEGEN.md §5.3, DECISIONS 348, 619).
func (pl *tsNamePlan) declareCodedFields(mod *nameScope) {
	for _, rec := range codedRecords(pl.p) {
		if origin, f := nestedField(pl.p, rec); f != nil {
			pl.declare(mod, tsIDName(rec), origin, f)
		}
	}
}

// declareCodedID declares coded table value v's id, named id, in every mode: the union, Members, LiveMembers and the private Index, Codes and <id>FromCode, and an opened one's Known and IsKnown, the names gen/ts writes (CODEGEN.md §5.3, DECISIONS 362, 619).
func (pl *tsNamePlan) declareCodedID(mod *nameScope, v *Value, org, id string) {
	names := []string{id, id + tsMembersName, TSLiveMembersName(id), id + tsIndexName, id + tsCodesName, TSFromCodeName(id)}
	if OpenID(pl.e, v) {
		n := TSOpenIDNames(id)
		names = append(names, n.Known, n.IsKnown)
	}
	for _, n := range names {
		pl.declare(mod, n, org, v)
	}
}

// TSFinderName is the container method of a @stable field f, findBy + UpperCamel of f's Canon name; a @ts(name:) override renames the row property, not the method (CODEGEN.md §5.9, DECISIONS 369).
func TSFinderName(f *Field) string { return tsFindByPrefix + UpperCamel(f.Name) }

// declareFinders declares, in the container of table or keyed list v, each @stable field's findBy<F>: two of one name are E8005 (DECISIONS 369).
func (pl *tsNamePlan) declareFinders(v *Value) {
	if v.Type.Kind != types.Table && (v.Type.Kind != types.List || v.Type.KeyedBy == nil) || v.Type.Elem == nil {
		return
	}
	rec, ok := v.Type.Elem.Named.(*Record)
	if !ok {
		return
	}
	sc := pl.scope(tsContainerScope + v.Name)
	for _, f := range rec.Fields {
		if f.Stable {
			pl.declare(sc, TSFinderName(f), pl.origin(v.Name)+qnameSep+f.Name, f)
		}
	}
}

// declareOpenEnum declares the names an enum the ts emit opens adds (DECISIONS 362).
func (pl *tsNamePlan) declareOpenEnum(mod *nameScope, e *Enum) {
	if !OpenEnum(pl.p, pl.e, e) {
		return
	}
	n := TSOpenEnumNames(e)
	for _, name := range []string{n.Known, n.IsKnown, n.Name} {
		pl.declare(mod, name, e.QName(), e)
	}
}
