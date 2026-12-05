package types

// CodeField is a stable t's code, its record's `@stable` integer field; else nil (LOCK.md §1, DECISIONS 619).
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
