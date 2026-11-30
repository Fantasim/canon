package tsgen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// resultColumns are the expected-value columns of a fn whose result is a record or an optional, nil for any other result (CONFORMANCE.md §7.2; DECISIONS 527 (D-RECRESULT), 528 (D-STRUCTVEC)).
func (g *gen) resultColumns(p *pureFn) []ir.ResultColumn {
	t := p.site.fn.Result
	if t.Kind != types.Optional && t.Kind != types.Record {
		return nil
	}
	return ir.ResultColumns(p.site.fn)
}

// columnNames are the names of the columns, in order.
func columnNames(cols []ir.ResultColumn) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.Name
	}
	return out
}

// resultRecord is the record a fn's result holds, nil for an optional scalar.
func resultRecord(fn *ir.ExportFn) *ir.Record {
	t := fn.Result
	if t.Kind == types.Optional && t.Elem != nil {
		t = *t.Elem
	}
	rec, _ := t.Named.(*ir.Record)
	return rec
}

// columnType is the type of a column: boolean for a presence, a primitive spelled out, anything else read off the function's own result, with undefined for the placeholder.
func (g *gen) columnType(p *pureFn, c ir.ResultColumn) string {
	if c.Presence {
		return tsBoolean
	}
	if prim, ok := primitive(c.Type, c.Optional, columnBig(p.site.fn, c)); ok {
		return prim
	}
	typ := fmt.Sprintf(returnedType, p.pure)
	rec := resultRecord(p.site.fn)
	for i, name := range c.Path {
		f := ir.FieldNamed(rec.Fields, name)
		if f == nil {
			g.failf(ErrMalformed, malformedRead, strings.Join(c.Path, dot), g.at)
			return tsUndefined
		}
		typ = fmt.Sprintf(indexedTypeFormat, typ, fieldProp(f))
		if f.Optional && i < len(c.Path)-1 {
			typ = fmt.Sprintf(nonNullableFormat, typ)
		}
		rec, _ = f.Type.Named.(*ir.Record)
	}
	return fmt.Sprintf(columnTypeFormat, typ)
}

// columnBig reports a column whose integers are bigints: the result's own of a fn with @ts(bigint), a field's by its own @ts(bigint) (DECISIONS 540, 581).
func columnBig(fn *ir.ExportFn, c ir.ResultColumn) bool {
	if len(c.Path) == 0 {
		return fn.BigInt
	}
	rec := resultRecord(fn)
	var f *ir.Field
	for _, name := range c.Path {
		if rec == nil {
			return false
		}
		f = ir.FieldNamed(rec.Fields, name)
		if f == nil {
			return false
		}
		rec, _ = f.Type.Named.(*ir.Record)
	}
	return f.BigInt
}

// columnCells are a vector's expected-value cells, one per column: the evaluator's values, or the placeholders when TypeScript expects an error code.
func (g *gen) columnCells(fn *ir.ExportFn, cols []ir.ResultColumn, v *ir.Vector) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		want := v.TSWant
		if v.TSCode != "" {
			want = nil
		}
		out[i] = g.columnCell(fn, c, want)
	}
	return out
}

// columnCell is one column of the expected value: walks the column's path down the value, absent once an optional sub-record or the optional result is none (or when there is no value, a code expected).
func (g *gen) columnCell(fn *ir.ExportFn, c ir.ResultColumn, want value.Value) string {
	v, present, rec := want, want != nil, resultRecord(fn)
	if _, none := v.(*value.None); none {
		present = false
	}
	if c.Presence && len(c.Path) == 0 {
		return strconv.FormatBool(present)
	}
	for _, name := range c.Path {
		if !present {
			break
		}
		r, isRec := v.(*value.Record)
		idx := fieldIndex(rec, name)
		if !isRec || idx < 0 || idx >= len(r.Fields) {
			g.failf(ErrMalformed, malformedVectorValue, v, name, g.at)
			return tsUndefined
		}
		v = r.Fields[idx]
		if _, none := v.(*value.None); none {
			present = false
		}
		rec, _ = rec.Fields[idx].Type.Named.(*ir.Record)
	}
	switch {
	case c.Presence:
		return strconv.FormatBool(present)
	case !present && c.Optional:
		return tsNull
	case !present:
		return g.placeholder(c.Type, columnBig(fn, c))
	}
	return g.vectorLit(c.Type, v, columnBig(fn, c))
}

// fieldIndex is the position of the field called name in rec, -1 when it has none.
func fieldIndex(rec *ir.Record, name string) int {
	if rec != nil {
		for i, f := range rec.Fields {
			if f.Name == name {
				return i
			}
		}
	}
	return -1
}

// columnChecks are the statements comparing each column with the result: one `assert.ok(Object.is(got…, column), message)` per column, a value column only when the result and every optional sub-record above it are present (CONFORMANCE.md §7.2).
func (g *gen) columnChecks(p *pureFn, cols []ir.ResultColumn, label, args string) string {
	presence := map[string]string{}
	resultOk := ""
	for _, c := range cols {
		switch {
		case c.Presence && len(c.Path) == 0:
			resultOk = c.Name
		case c.Presence:
			presence[strings.Join(c.Path, dot)] = c.Name
		}
	}
	var b strings.Builder
	for _, c := range cols {
		guards := g.columnGuards(c, resultOk, presence)
		got, field := g.columnGot(p.site.fn, c)
		message := fmt.Sprintf(columnMessageFormat, label+"(", args+")"+field, got, c.Name)
		check := fmt.Sprintf(columnCheckFormat, g.guardText(guards), got, c.Name, message)
		b.WriteString(check)
	}
	return b.String()
}

// guardText is the `if (…) ` before a check, "" for none.
func (g *gen) guardText(guards []string) string {
	if len(guards) == 0 {
		return ""
	}
	return fmt.Sprintf(columnIfFormat, strings.Join(guards, andSep))
}

// columnGuards are the presence columns a column's check waits for: the result's, and each optional sub-record on its path (a presence column itself waits only for the ones above it).
func (g *gen) columnGuards(c ir.ResultColumn, resultOk string, presence map[string]string) []string {
	var out []string
	if resultOk != "" && c.Name != resultOk {
		out = append(out, resultOk)
	}
	for i := 1; i < len(c.Path); i++ {
		if name, ok := presence[strings.Join(c.Path[:i], dot)]; ok {
			out = append(out, name)
		}
	}
	return out
}

// columnGot is the expression a column reads off the result, and the field the failure message names (`.stats.atk`, "" for the result itself): an optional sub-record on the way is asserted present.
func (g *gen) columnGot(fn *ir.ExportFn, c ir.ResultColumn) (got, field string) {
	rec := resultRecord(fn)
	text := vectorGot
	if rec != nil {
		text = fmt.Sprintf(unwrapFormat, vectorGot)
	}
	for i, name := range c.Path {
		f := ir.FieldNamed(rec.Fields, name)
		if f == nil {
			g.failf(ErrMalformed, malformedRead, strings.Join(c.Path, dot), g.at)
			return tsUndefined, ""
		}
		text += dot + fieldProp(f)
		if f.Optional && i < len(c.Path)-1 {
			text = fmt.Sprintf(unwrapFormat, text)
		}
		field += dot + name
		rec, _ = f.Type.Named.(*ir.Record)
	}
	if c.Presence {
		text += notNullOp
		if len(c.Path) == 0 {
			text = vectorGot + notNullOp
		}
	}
	return text, field
}
