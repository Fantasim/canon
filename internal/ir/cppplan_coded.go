package ir

import "slices"

// codedRecord reports a record some public coded table value of p holds (CODEGEN.md §5.3).
func codedRecord(p *Package, rec *Record) bool {
	return slices.ContainsFunc(codedValues(p), func(v *Value) bool { return tableRecord(v) == rec })
}

// codedRecords are the records p's coded table values hold, each once, in value order.
func codedRecords(p *Package) []*Record {
	var out []*Record
	for _, v := range codedValues(p) {
		if rec := tableRecord(v); !slices.Contains(out, rec) {
			out = append(out, rec)
		}
	}
	return out
}

// codedValues are p's public coded table values, in declaration order (CODEGEN.md §5.3, DECISIONS 619).
func codedValues(p *Package) []*Value {
	var out []*Value
	for _, v := range p.Values {
		if v.Type.Coded != nil && tableRecord(v) != nil {
			out = append(out, v)
		}
	}
	return out
}

// declareCodedIDs declares, in value order, each coded table's id (declareCodedID), and the id of its record again for another table of it in a mode whose tables of no code hold string ids, then for the first table field holding its record: a record class has one id type, so either is E8005 `idType` (CODEGEN.md §5.3, DECISIONS 348, 619).
func (pl *CppNamePlan) declareCodedIDs() {
	for _, v := range pl.p.Values {
		rec := tableRecord(v)
		switch {
		case rec == nil:
		case v.Type.Coded != nil:
			pl.declareCodedID(v, rec)
		case !pl.baked() && codedRecord(pl.p, rec): // a baked table's id enum already meets it (declareBaked)
			pl.declare(pl.ns, pl.IDName(rec), pl.valueOrigin(v), v)
		}
	}
	for _, rec := range codedRecords(pl.p) {
		if origin, f := nestedField(pl.p, rec); f != nil {
			pl.declare(pl.ns, pl.IDName(rec), origin, f)
		}
	}
}

// declareCodedID declares coded table v's id in a mode that declares no id enum for every table (declareBaked does in baked mode), then in every mode its <Rec>IdFromCode, k<Rec>IdMembers and k<Rec>IdLiveMembers, and an opened one's class names (CODEGEN.md §5.3, DECISIONS 362, 619).
func (pl *CppNamePlan) declareCodedID(v *Value, rec *Record) {
	var sc *nameScope
	if !pl.baked() {
		sc = pl.declareIDEnum(v, rec)
	}
	origin, byRecord := pl.valueOrigin(v), foreignNote{origin: rec.QName(), renamed: true}
	for _, build := range pl.codedBuilders(rec) {
		pl.noteDeclared(pl.ns, build(), byRecord, func() { pl.shareNSFrom(origin, v, derivation{rec, build}) })
	}
	if OpenID(pl.e, v) { // an opened id is a class: its enumerators meet its own name and its wire storage (DECISIONS 362)
		pl.declareRenamed(sc, pl.IDName(rec), origin, nil)
		pl.declare(sc, CppOpenWire, origin, nil)
	}
}

// codedBuilders build a coded id's <Rec>IdFromCode, k<Rec>IdMembers and k<Rec>IdLiveMembers on rec's C++ name.
func (pl *CppNamePlan) codedBuilders(rec *Record) []func() string {
	return []func() string{
		func() string { return pl.EnumHelpers(pl.IDName(rec)).FromCode },
		func() string { return pl.EnumHelpers(pl.IDName(rec)).Members },
		func() string { return pl.EnumHelpers(pl.IDName(rec)).LiveMembers },
	}
}

// codedOverloads are the free functions coded ids and closed @codes enums add, one overload each, beyond have: ToWire and IsRetired for a coded id, ToPosition for a closed one or a closed @codes enum, and an opened id's ToName, IsKnown and ToCode (CODEGEN.md §5.2, §5.3).
func (pl *CppNamePlan) codedOverloads(have []string) []string {
	var add []string
	for _, v := range codedValues(pl.p) {
		add = append(add, CppToWire, CppIsRetired)
		if OpenID(pl.e, v) {
			add = append(add, CppToName, CppIsKnown, CppToCode)
		} else {
			add = append(add, CppToPosition)
		}
	}
	if len(pl.closedCodesEnums()) > 0 {
		add = append(add, CppToPosition)
	}
	out := slices.Clone(have)
	for _, n := range add {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// closedCodesEnums are the package's @codes enums e does not open.
func (pl *CppNamePlan) closedCodesEnums() []*Enum {
	var out []*Enum
	for _, t := range pl.p.Types {
		if e, ok := t.(*Enum); ok && e.Codes != nil && !OpenEnum(pl.p, pl.e, e) {
			out = append(out, e)
		}
	}
	return out
}

// codeIndexNames are the detail tables of a CodeIndexOf strategy in h: direct its k<E>CodeSlots, search its k<E>Codes and k<E>CodeOrdinals (CODEGEN.md §5.2, DECISIONS 620).
func codeIndexNames(h CppEnumHelpers, k CodeIndexKind) []string {
	switch k {
	case CodeDirect:
		return []string{h.CodeSlots}
	case CodeSearch:
		return []string{h.Codes, h.CodeOrdinals}
	case CodeOffset: // code − first: no table
	}
	return nil
}

// declareCodedOrdinals declares, in detail, each closed coded id's <Rec>IdOrdinal, <Rec>IdOrdinalOfCode and its strategy's tables, which the header defines (CODEGEN.md §5.2, §5.3).
func (pl *CppNamePlan) declareCodedOrdinals(detail *nameScope) {
	for _, v := range codedValues(pl.p) {
		if OpenID(pl.e, v) {
			continue
		}
		rec := tableRecord(v)
		h, byRecord := pl.EnumHelpers(pl.IDName(rec)), foreignNote{origin: rec.QName(), renamed: true}
		for _, n := range append([]string{h.Ordinal, h.OrdinalOfCode}, codeIndexNames(h, v.Type.Coded.Index.Kind)...) {
			pl.noteDeclared(detail, n, byRecord, func() { pl.shareInner(detail, n, pl.valueOrigin(v), v) })
		}
	}
}

// declareCodedTables declares, in detail, the tables a coded id's helpers read in the .gen.cpp in a mode whose declareEnumTables does not: a closed id's k<Rec>IdWires, k<Rec>IdByWire and k<Rec>IdRetired; an opened one's wires, retired flags and codes, as an opened @codes enum's (CODEGEN.md §5.2, §5.3).
func (pl *CppNamePlan) declareCodedTables(detail *nameScope) {
	for _, v := range codedValues(pl.p) {
		rec := tableRecord(v)
		h, byRecord := pl.EnumHelpers(pl.IDName(rec)), foreignNote{origin: rec.QName(), renamed: true}
		names := []string{h.Wires, h.ByWire, h.Retired}
		switch {
		case OpenID(pl.e, v):
			names = []string{h.Wires, h.Retired, h.WireCodes, h.Codes, h.CodeAt}
		case pl.baked():
			continue
		}
		for _, n := range names {
			pl.noteDeclared(detail, n, byRecord, func() { pl.localInner(detail, n, pl.valueOrigin(v), v, meetsLocal) })
		}
	}
}

// codedJSONHooks reports a package whose closed coded id gets the deleted to_json and from_json pair where JSONHooksOrigin names none (CODEGEN.md §5.3, DECISIONS 379).
func (pl *CppNamePlan) codedJSONHooks() bool {
	return slices.ContainsFunc(codedValues(pl.p), func(v *Value) bool { return !OpenID(pl.e, v) })
}
