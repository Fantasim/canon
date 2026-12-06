package ir

import (
	"slices"

	"github.com/fantasim/canonlang/internal/types"
)

// nestedRows are the records of this package that a table field of its own classes holds, in first-use order: their entries have an id and a retired flag (CODEGEN.md §4.2, §5.3); a record another package declares is held in this package's row type instead (ForeignRows, CODEGEN.md §5.9, DECISIONS 323).
func nestedRows(p *Package) []*Record {
	var out []*Record
	seen := map[*Record]bool{}
	add := func(t TypeRef) {
		if rec, ok := tableElem(t); ok && rec.Pkg == p.Name && !seen[rec] {
			seen[rec] = true
			out = append(out, rec)
		}
	}
	each := func(fields []*Field) {
		for _, f := range fields {
			walkTypeRef(f.Type, add)
		}
	}
	for _, t := range p.Types {
		switch x := t.(type) {
		case *Record:
			each(x.Fields)
		case *Variant:
			for _, c := range x.Cases {
				each(c.Fields)
			}
		}
	}
	return out
}

// NestedRow reports a record of this package that a table field holds: Go gives its entries an id even when no public table value is of it (CODEGEN.md §4.2, §5.3).
func (pl *GoNamePlan) NestedRow(rec *Record) bool {
	return slices.Contains(pl.nested, rec)
}

// HasNestedTables reports a package with a table field, of its own records or another package's, or another package's class its readers read holding one: a data-mode decoder then reads a nested table (WIRE.md §5.7; log-2026-10-06 "U2 (gen/go) done" 5).
func (pl *GoNamePlan) HasNestedTables() bool {
	if len(pl.nested) > 0 || slices.ContainsFunc(pl.rows, func(r ForeignRow) bool { return r.Field != nil }) {
		return true
	}
	return pl.data != nil && slices.ContainsFunc(pl.foreign.Read, func(class any) bool {
		return classHolds(class, func(t TypeRef) bool { return t.Kind == types.Table })
	})
}

// declareNestedIDs declares the id type of each record only a table field holds, a string in both modes: a nested table has no id constants (CODEGEN.md §5.3). In data and types mode one named like a string id type of strs is that type (DECISIONS 348); a coded table's record held by a table field is a second id type, at that field (E8005 `idType`, DECISIONS 619).
func (pl *GoNamePlan) declareNestedIDs(top *nameScope, strs map[string]bool) {
	for _, rec := range pl.nested {
		switch {
		case pl.isCodedRecord(rec):
			origin, f := nestedField(pl.p, rec)
			pl.declareFrom(top, origin, f, derivation{rec, func() string { return pl.IDTypeName(rec) }})
		case pl.isTableValueRecord(rec) || strs[pl.IDTypeName(rec)]:
		default:
			pl.declareFrom(top, rec.QName(), rec, derivation{rec, func() string { return pl.IDTypeName(rec) }})
		}
	}
}

// isCodedRecord reports a record some public coded table value holds (CODEGEN.md §5.3).
func (pl *GoNamePlan) isCodedRecord(rec *Record) bool {
	return slices.ContainsFunc(pl.p.Values, func(v *Value) bool { return v.Type.Coded != nil && tableRecord(v) == rec })
}

// nestedField is the first field of p's own records and cases, in declaration order, that holds a table of rec, with its qualified name.
func nestedField(p *Package, rec *Record) (string, *Field) {
	for _, t := range p.Types {
		switch x := t.(type) {
		case *Record:
			if f := tableField(x.Fields, rec); f != nil {
				return x.QName() + qnameSep + f.Name, f
			}
		case *Variant:
			if origin, f := caseTableField(x, rec); f != nil {
				return origin, f
			}
		}
	}
	return rec.QName(), nil
}

// caseTableField is the first field of v's cases holding a table of rec, with its qualified name.
func caseTableField(v *Variant, rec *Record) (string, *Field) {
	for _, c := range v.Cases {
		if f := tableField(c.Fields, rec); f != nil {
			return v.QName() + qnameSep + c.Name + qnameSep + f.Name, f
		}
	}
	return "", nil
}

// tableField is the first of fields holding a table of rec, at any depth, nil when none does.
func tableField(fields []*Field, rec *Record) *Field {
	for _, f := range fields {
		held := false
		walkTypeRef(f.Type, func(t TypeRef) {
			r, ok := tableElem(t)
			held = held || ok && r == rec
		})
		if held {
			return f
		}
	}
	return nil
}

// isTableValueRecord reports a record some public table value holds, emitted or not (decision 124).
func (pl *GoNamePlan) isTableValueRecord(rec *Record) bool {
	for _, v := range pl.p.Values {
		if tableRecord(v) == rec {
			return true
		}
	}
	return false
}

// tableValueRecords are the records the public table values of u hold, which baked Go gives an id enum (CODEGEN.md §5.3).
func tableValueRecords(p *Package) map[*Record]bool {
	out := map[*Record]bool{}
	for _, v := range p.Values {
		if rec := tableRecord(v); rec != nil {
			out[rec] = true
		}
	}
	return out
}
