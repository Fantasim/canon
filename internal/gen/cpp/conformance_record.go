package cppgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// wantCol is one expected column of a record or optional result (ir.ResultColumns): its member, the path of fields to it, whether it is a presence; got reads it from the result through its getters, under guards, the presences of the optionals above it (got's, then the vector's).
type wantCol struct {
	input
	path     []string
	presence bool
	got      string
	guards   []string
}

// resultColumns are a record or optional result's columns, compared one by one (CONFORMANCE.md §7.2; DECISIONS 527, 528); nil for any other result, which is one value.
func (g *gen) resultColumns(fn *ir.ExportFn) []wantCol {
	cols := ir.ResultColumns(fn)
	if len(cols) == 1 && cols[0].Path == nil && !cols[0].Presence && !cols[0].Optional {
		return nil
	}
	t, optional := resultType(fn.Result)
	out := make([]wantCol, 0, len(cols))
	for _, c := range cols {
		col := wantCol{input: input{name: c.Name, field: c.Name, t: c.Type, optional: c.Optional}, path: c.Path, presence: c.Presence}
		g.reach(&col, t, optional, out)
		out = append(out, col)
	}
	return out
}

// reach sets where a column is read from got, a result of type t (optional when the result is), earlier holding the columns before it.
func (g *gen) reach(col *wantCol, t ir.TypeRef, optional bool, earlier []wantCol) {
	cur, sep := gotVar, memberAccess
	if optional {
		if col.presence && col.path == nil {
			col.got = fmt.Sprintf(hasValueFormat, gotVar)
			return
		}
		if len(earlier) == 0 || !earlier[0].presence {
			g.fail(fmt.Errorf("%w: an optional result without its presence column at %s", ErrMalformed, g.at))
			return
		}
		col.guards = append(col.guards, fmt.Sprintf(hasValueFormat, gotVar), vectorPrefix+earlier[0].field)
		cur, sep = fmt.Sprintf(derefFormat, gotVar), memberAccess
	}
	rec, _ := t.Named.(*ir.Record)
	if rec == nil {
		col.got = cur
		return
	}
	for i, name := range col.path {
		f := ir.FieldNamed(rec.Fields, name)
		if f == nil {
			g.malformed(unknownReads, name)
			col.got = cppInvalid
			return
		}
		expr := cur + sep + g.getterName(f) + callSuffix
		switch {
		case i == len(col.path)-1 && col.presence:
			col.got = fmt.Sprintf(notNullFormat, expr)
		case i == len(col.path)-1:
			col.got = expr
		case f.Optional:
			col.guards = append(col.guards, fmt.Sprintf(notNullFormat, expr), vectorPrefix+g.presenceOf(earlier, col.path[:i+1]))
			cur, sep = expr, arrow
		default:
			cur, sep = expr, memberAccess
		}
		rec, _ = f.Type.Named.(*ir.Record)
	}
}

// presenceOf is the field of the presence column of the optional sub-record at path.
func (g *gen) presenceOf(cols []wantCol, path []string) string {
	for _, c := range cols {
		if c.presence && slices.Equal(c.path, path) {
			return c.field
		}
	}
	g.fail(fmt.Errorf("%w: an optional sub-record without its presence column at %s", ErrMalformed, g.at))
	return cppInvalid
}

// columnCells are the columns' initializers for an expected result want: placeholders past an absent optional, or under an expected code (want nil).
func (g *gen) columnCells(cols []wantCol, want value.Value) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		v, present := columnValue(want, c.path)
		switch {
		case c.presence:
			out[i] = fmt.Sprint(present && !absent(v))
		case !present:
			out[i] = g.cell(c.input, nil)
		default:
			out[i] = g.cell(c.input, v)
		}
	}
	return out
}

// columnValue is the value at path in want, and false past an absent optional or without a value.
func columnValue(want value.Value, path []string) (value.Value, bool) {
	v := want
	for _, name := range path {
		r, ok := v.(*value.Record)
		if !ok {
			return nil, false
		}
		i := fieldIndex(r, name)
		if i < 0 {
			return nil, false
		}
		v = r.Fields[i]
	}
	return v, v != nil
}

// fieldIndex is the index of field name in a record value, its declaration's order.
func fieldIndex(r *value.Record, name string) int {
	switch d := r.T.Base().(type) {
	case *types.RecordType:
		return slices.IndexFunc(d.Fields, func(f *types.Field) bool { return f.Name == name })
	case *types.CaseType:
		return slices.IndexFunc(d.Fields, func(f *types.Field) bool { return f.Name == name })
	}
	return -1
}

// columnChecks compare a result column by column (CONFORMANCE.md §7.2): the code first, then, no code expected, each column under its guards, floats bitwise.
func (g *gen) columnChecks(w *writer, s vectorSet) {
	names, args := g.inputPrints(s)
	w.linef(depthTwo, "if (g_code != std::string_view(v.code)) {")
	w.lineAt(depthThree, wrapCall(append([]string{stderrArg, quote(fmt.Sprintf("%s: %s(%s) [%%.*s], canon says [%%s]\n", g.p.Name, s.label, names))},
		append(args, codeArgs(codeGlobal), vectorPrefix+codeField)...)))
	w.linef(depthThree, failuresIncrement)
	w.linef(depthThree, continueStmt)
	w.linef(depthTwo, closeBrace)
	w.linef(depthTwo, "if (v.code[0] != '\\0') continue;")
	for _, c := range s.cols {
		cond := strings.Join(append(slices.Clone(c.guards), g.columnDiffers(c)), andSep)
		gotSpec, gotArg := g.columnGot(c)
		wantSpec, wantArg := g.columnWant(c)
		field := ""
		if len(c.path) > 0 {
			field = qnameSep + strings.Join(c.path, qnameSep)
		}
		format := fmt.Sprintf("%s: %s(%s)%s = %s, canon says %s\n", g.p.Name, s.label, names, field, gotSpec, wantSpec)
		w.linef(depthTwo, ifOpenFormat, cond)
		w.lineAt(depthThree, wrapCall(append([]string{stderrArg, quote(format)}, append(slices.Clone(args), gotArg, wantArg)...)))
		w.linef(depthThree, failuresIncrement)
		w.linef(depthTwo, closeBrace)
	}
}

// inputPrints are the inputs as a failure names them, and their printf arguments.
func (g *gen) inputPrints(s vectorSet) (names string, args []string) {
	var parts []string
	for _, in := range s.inputs {
		spec, arg := g.printInput(in)
		parts = append(parts, in.name+equals+spec)
		args = append(args, arg)
	}
	return strings.Join(parts, listSep), args
}

// columnDiffers is a column's comparison: a presence, an optional field's presence then value, or a value, floats bitwise.
func (g *gen) columnDiffers(c wantCol) string {
	m := vectorPrefix + c.field
	switch {
	case c.presence:
		return fmt.Sprintf(differsFormat, c.got, m)
	case c.optional:
		ok := fmt.Sprintf(okFormat, m)
		return fmt.Sprintf("(%s != %s || (%s && %s))", g.gotPresent(c), ok, ok, g.valueDiffers(c.t, g.gotValue(c), fmt.Sprintf(optionalValueFormat, m), m))
	}
	return g.valueDiffers(c.t, g.gotValue(c), m, m)
}

// valueDiffers compares a got value with the expected member want (text, the member holding a String's pointer and length).
func (g *gen) valueDiffers(t ir.TypeRef, got, want, text string) string {
	switch {
	case g.text(t):
		return fmt.Sprintf(differsFormat, fmt.Sprintf(helperFormat, cppStringView, got), fmt.Sprintf(viewPairFormat, text))
	case t.Kind == types.Float:
		return fmt.Sprintf("[&]() { const auto c = %s; return std::memcmp(&c, &%s, sizeof c) != 0; }()", got, want)
	}
	return fmt.Sprintf(differsFormat, got, want)
}

// gotPresent is an optional field's presence: a getter's std::optional, or its pointer for a String.
func (g *gen) gotPresent(c wantCol) string {
	if g.byValue(c.t) {
		return fmt.Sprintf(hasValueFormat, c.got)
	}
	return fmt.Sprintf(notNullFormat, c.got)
}

// gotValue is a column's value read from got: a present optional's, a Duration's count.
func (g *gen) gotValue(c wantCol) string {
	v := c.got
	if c.optional {
		v = fmt.Sprintf(derefFormat, v)
	}
	if len(c.path) == 0 {
		return v // a pure result is already at its pure type (CONFORMANCE.md §2.3)
	}
	return widened(c.t, v)
}

// columnGot is the printf conversion and argument of a column's got value.
func (g *gen) columnGot(c wantCol) (spec, arg string) {
	switch {
	case c.presence:
		return g.printArg(c.t, c.got)
	case c.optional:
		return specString, fmt.Sprintf(showOptionalFormat, g.gotPresent(c), g.showText(c.t, g.gotValue(c)))
	case c.t.Kind == types.Duration:
		return g.printArg(ir.TypeRef{Kind: types.Int, Bits: bits64, Signed: true}, g.gotValue(c))
	}
	return g.printArg(c.t, c.got)
}

// columnWant is the printf conversion and argument of a column's expected value.
func (g *gen) columnWant(c wantCol) (spec, arg string) {
	m := vectorPrefix + c.field
	if !c.optional {
		return g.printInput(c.input)
	}
	v := fmt.Sprintf(optionalValueFormat, m)
	if g.text(c.t) {
		v = fmt.Sprintf(viewPairFormat, m)
	}
	return specString, fmt.Sprintf(showOptionalFormat, fmt.Sprintf(okFormat, m), g.showText(c.t, v))
}
