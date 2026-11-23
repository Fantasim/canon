package conform

import (
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// intLookup reports a package-level lookup with an integer parameter, whose table stage E computed: its entry checks and its index are generated code, so it gets vectors (CONFORMANCE.md §6, DECISIONS 530 (D-INTLOOKUP)); a table that failed is reported already.
func intLookup(owner string, fn *ir.ExportFn) bool {
	return fn.Kind == ir.FnLookup && owner == "" && fn.Table != nil && slices.ContainsFunc(fn.Params, func(p *ir.Param) bool { return p.Type.Kind == types.Int }) && hasColumns(fn.Result)
}

// hasColumns reports a lookup result with a CONFORMANCE.md §7.2 form (DECISIONS 594): a scalar, an enum, an optional of these, or a record (optional allowed) whose fields all are such values, a ref field included, none @ts(bigint), which every target shares; a ref result is its key (§6.4); a literal union, list, map, table, variant or case result has none, nor a ref to a bigint key.
func hasColumns(t ir.TypeRef) bool {
	if t.Kind == types.Optional && t.Elem != nil {
		t = *t.Elem
	}
	if t.Kind == types.Record {
		return recordColumns(t, map[*ir.Record]bool{})
	}
	return columnType(t)
}

// recordColumns reports a record type whose every field is a column value or a record of such; open guards a recursive record, which has no form.
func recordColumns(t ir.TypeRef, open map[*ir.Record]bool) bool {
	r, ok := t.Named.(*ir.Record)
	if !ok || open[r] {
		return false
	}
	open[r] = true
	defer delete(open, r)
	return slices.IndexFunc(r.Fields, func(f *ir.Field) bool { return !fieldColumns(f, open) }) < 0
}

// fieldColumns reports a record field that is a column value, or a record of them, and not @ts(bigint).
func fieldColumns(f *ir.Field, open map[*ir.Record]bool) bool {
	t := f.Type
	if t.Kind == types.Optional && t.Elem != nil {
		t = *t.Elem
	}
	if f.BigInt {
		return false
	}
	if t.Kind == types.Record {
		return recordColumns(t, open)
	}
	return columnType(t)
}

// columnType reports a scalar, enum or ref type of a column, a ref to a bigint key excepted.
func columnType(t ir.TypeRef) bool {
	if t.Kind == types.Ref {
		return t.Ref != nil && !t.Ref.BigInt
	}
	return slices.Contains(columnKinds, t.Kind)
}

// cellAt is the stage-E cell of a lookup's table at args, row-major with the first parameter slowest, and true; false when an argument lies outside its parameter's domain, the table has none or holds no cell (CODEGEN.md §5.10, DECISIONS 530, 593).
func cellAt(t *ir.LookupTable, args []value.Value) (value.Value, bool) {
	if t == nil || len(t.Cells) == 0 || len(args) != len(t.Domains) {
		return nil, false
	}
	at := 0
	for i, d := range t.Domains {
		pos, ok := position(d, args[i])
		if !ok {
			return nil, false
		}
		at = at*len(d) + pos
	}
	if at >= len(t.Cells) {
		return nil, false
	}
	return t.Cells[at], true
}

// position is v's place in domain, a parameter's values in CODEGEN.md §5.10's order: a member's index, false then true, an integer's x − lo; false outside it.
func position(domain []value.Value, v value.Value) (int, bool) {
	pos := -1
	switch x := v.(type) {
	case *value.Member:
		pos = x.Index
	case *value.Bool:
		pos = boolRank(x.V)
	case *value.Int:
		if len(domain) == 0 {
			return 0, false
		}
		lo, isLo := domain[0].(*value.Int)
		hi, isHi := domain[len(domain)-1].(*value.Int)
		if isLo && isHi && x.V >= lo.V && x.V <= hi.V {
			pos = int(x.V - lo.V)
		}
	}
	return pos, pos >= 0 && pos < len(domain)
}

// tsUnsafe reports an integer outside TypeScript's safe range, which a TypeScript entry check refuses first (CONFORMANCE.md §4, DECISIONS 530).
func tsUnsafe(v value.Value) bool {
	n, ok := v.(*value.Int)
	return ok && (n.V > tsSafeInt || n.V < -tsSafeInt)
}

// readKeys is the first and the last key, in entry order, of each value body reads by key, first read first; each candidate rule keeps those of its parameter's kind (CONFORMANCE.md §6.2, DECISIONS 531 (D-KEYREAD)).
func readKeys(body ir.PExpr) []value.Value {
	var read []*ir.Value
	var out []value.Value
	seen := map[ir.PExpr]bool{}
	ir.Inspect(body, func(n ir.PExpr) bool {
		if seen[n] {
			return false
		}
		seen[n] = true
		if k, isKey := n.(*ir.KeyRead); isKey && k.Value != nil && !slices.Contains(read, k.Value) {
			read = append(read, k.Value)
			out = append(out, keyEnds(k.Value.V)...)
		}
		return true
	})
	return out
}

// keyEnds is the first and the last key, in entry order, of a table (a String), a keyed list (its key field's value) or a map; none when it is empty.
func keyEnds(v value.Value) []value.Value {
	var keys []value.Value
	switch x := v.(type) {
	case *value.Table:
		if n := len(x.Entries); n > 0 {
			keys = []value.Value{entryKey(x.Entries[0]), entryKey(x.Entries[n-1])}
		}
	case *value.List:
		if n := len(x.Elems); n > 0 {
			keys = []value.Value{elementKey(x, x.Elems[0]), elementKey(x, x.Elems[n-1])}
		}
	case *value.Map:
		if n := len(x.Keys); n > 0 {
			keys = []value.Value{x.Keys[0], x.Keys[n-1]}
		}
	}
	return slices.DeleteFunc(keys, func(k value.Value) bool { return k == nil })
}

// entryKey is a table entry's key, a String; nil without an identity.
func entryKey(e *value.Record) value.Value {
	if e == nil || e.Ident == nil {
		return nil
	}
	return &value.Str{V: e.Ident.Key.Text(), T: types.StringType}
}

// elementKey is the value of a keyed list's element at its key field; nil for a plain list.
func elementKey(l *value.List, e value.Value) value.Value {
	lt, isList := l.T.Base().(*types.ListType)
	rec, isRec := e.(*value.Record)
	if !isList || !isRec || lt.KeyedBy == nil || lt.KeyedBy.Index >= len(rec.Fields) {
		return nil
	}
	return rec.Fields[lt.KeyedBy.Index]
}

// readsNothing reports a body with a key read `c[k]` of an enum with no member: the collection is empty, so every call signals E4002 with no value to carry on with, which aborts C++; the fn gets no vector (DECISIONS 594).
func readsNothing(body ir.PExpr) bool {
	found := false
	ir.Inspect(body, func(n ir.PExpr) bool {
		if k, isKey := n.(*ir.KeyRead); isKey && k.Form == ir.KeyIndex {
			e, isEnum := k.T.Named.(*ir.Enum)
			found = isEnum && len(e.Members) == 0
		}
		return !found
	})
	return found
}
