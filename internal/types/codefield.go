package types

// CodeField is the code field of a coded stable table t: its record's `@stable` integer field, the first in field order when there are two (E6003 `codes`, check's); nil when t is not coded; a field in error or with no type is skipped (LOCK.md §1, DECISIONS 619, IMPLEMENTATION-PLAN §4.2).
func CodeField(t *TableType) *Field {
	if t == nil || !t.Stable || t.Elem == nil {
		return nil
	}
	rec, ok := t.Elem.Base().(*RecordType)
	if !ok {
		return nil
	}
	for _, f := range rec.Fields {
		if f.Stable && f.Type != nil && f.Type.Base().Kind() == Int {
			return f
		}
	}
	return nil
}
