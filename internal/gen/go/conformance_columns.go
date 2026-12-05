package gogen

import (
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// Templates embedded from text/ (ADR-0028 §15.1 rule 1a).
var (
	//go:embed text/column_code_format.txt
	columnCodeFormat string
	//go:embed text/column_pair_format.txt
	columnPairFormat string
	//go:embed text/lookup_opt_ref_format.txt
	lookupOptRefFormat string
)

// columnsView is the shape of text/conformance.txt's test of a result that is its own columns: Run is the loop body.
type columnsView struct {
	Name, T, Testing, Run string
	Fields, Rows          []string
}

// colRead is how a column is read off the result: the guards that its optional sub-records and an optional result are present, the expression of the column (a presence's test), and for an optional scalar field the call returning its value and presence.
type colRead struct {
	guards      []string
	value, pair string
}

// scalarResult reports a result the one `want` field holds: anything but an optional scalar, a record or an optional record (CONFORMANCE.md §7.2).
func scalarResult(t ir.TypeRef) bool {
	return !pairOptional(t) && t.Kind != types.Record && t.Kind != types.Optional
}

// columnsView is one fn's table of vectors whose expected value is a column per scalar of the result (CONFORMANCE.md §7.2; DECISIONS 527 (D-RECRESULT), 528 (D-STRUCTVEC)), and the loop comparing them one by one.
func (g *gen) columnsView(p *pure) (view columnsView, optional bool) {
	inputs := g.inputs(p)
	parts := g.inputParts(inputs)
	cols := ir.ResultColumns(p.fn)
	view = columnsView{Name: p.plan.Test, T: p.plan.TestLocal, Testing: g.use(testingPkg, testingPkg), Fields: parts.fields}
	for k, c := range cols {
		view.Fields = append(view.Fields, p.plan.Wants[k]+space+g.pureType(c.Type))
		if p.plan.WantOKs[k] != "" {
			view.Fields = append(view.Fields, p.plan.WantOKs[k]+space+goBool)
		}
	}
	for _, v := range p.fn.Vectors {
		cells := append(g.inputCells(inputs, v), g.wantCells(p, cols, v)...)
		view.Rows = append(view.Rows, lbrace+strings.Join(append(cells, strconv.Quote(string(v.Code))), listSep)+rbrace)
	}
	view.Run = g.columnsRun(p, cols, parts)
	return view, parts.optional
}

// columnsRun is the loop body: the call, its error code, then each column of the result against its expected value.
func (g *gen) columnsRun(p *pure, cols []ir.ResultColumn, parts inputPieces) string {
	var b lines
	call := g.callOf(p, fieldArgs(parts))
	res := p.fn.Result
	if pairOptional(res) {
		b.add(columnPairFormat, gotOK, g.pureType(*res.Elem), call)
	} else {
		b.add(columnCallFormat, g.goType(res), call)
	}
	label := p.label + lparen + strings.Join(parts.names, listSep) + rparen
	shown := strings.Join(parts.shown, listSep)
	if shown != "" {
		shown += listSep
	}
	b.add(columnCodeFormat, p.plan.TestLocal, strconv.Quote(label+codeMessage), shown)
	for k, c := range cols {
		b.put(g.columnCheck(p, k, c, label, shown))
	}
	return strings.Join(b.l, "")
}

// columnCheck compares column c with the result, under the guards that the optional sub-records above it are present; a mismatch names the column, the value got and the value canon says (CONFORMANCE.md §7.2).
func (g *gen) columnCheck(p *pure, k int, c ir.ResultColumn, label, shown string) string {
	want, wantOK := vectorLocal+dot+p.plan.Wants[k], ""
	if p.plan.WantOKs[k] != "" {
		wantOK = vectorLocal + dot + p.plan.WantOKs[k]
	}
	r := g.columnRead(p, c)
	var b lines
	switch {
	case c.Optional:
		msg := strconv.Quote(columnLabel(label, c))
		cond := tempOK + differs + wantOK + orSep + tempOK + andSep + g.mismatch(c.Type, g.toPure(c.Type, tempElem), want)
		b.add(ifPairFormat, tempElem, tempOK, r.pair, cond)
		b.add(columnReportFormat, p.plan.TestLocal, msg, shown, tempElem, tempOK, want, wantOK)
	default:
		msg := strconv.Quote(columnLabel(label, c))
		cond := g.mismatch(c.Type, r.value, want)
		b.add(ifOpenFormat, cond)
		b.add(columnWrongFormat, p.plan.TestLocal, msg, shown, r.value, want)
	}
	b.add(closeBrace)
	if len(r.guards) == 0 {
		return strings.Join(b.l, "")
	}
	return fmt.Sprintf(ifOpenFormat, strings.Join(r.guards, andSep)) + strings.Join(b.l, "") + closeBrace
}

// columnLabel is the message of column c: the call, the path of its field, and what is compared.
func columnLabel(label string, c ir.ResultColumn) string {
	path, text := "", columnMessage
	if len(c.Path) > 0 {
		path = dot + strings.Join(c.Path, dot)
	}
	switch {
	case c.Presence:
		text = presenceMessage
	case c.Optional:
		text = optionalMessage
	}
	return label + path + text
}

// mismatch is the test that a got value and an expected one differ: floats by their bits (CONFORMANCE.md §5).
func (g *gen) mismatch(t ir.TypeRef, got, want string) string {
	if t.Kind == types.Float {
		m := g.use(mathPkg, mathPkg)
		return fmt.Sprintf(bitsDiffFormat, m, bitsFn(t), got, m, bitsFn(t), want)
	}
	return got + differs + want
}

// columnRead is column c read off the result, through the public getters.
func (g *gen) columnRead(p *pure, c ir.ResultColumn) colRead {
	res := p.fn.Result
	var r colRead
	if res.Kind == types.Optional && !pairOptional(res) {
		r.guards = append(r.guards, gotName+nilTest)
	}
	switch {
	case len(c.Path) == 0 && c.Presence && pairOptional(res):
		r.value = gotOK
	case len(c.Path) == 0 && c.Presence:
		r.guards, r.value = nil, lparen+gotName+nilTest+rparen
	case len(c.Path) == 0:
		r.value = gotName
		if pairOptional(res) {
			r.guards = append(r.guards, gotOK)
		}
	default:
		g.pathRead(&r, g.getterSteps(res, c.Path), c, p.lookup)
	}
	return r
}

// pathRead walks a column's steps from got: an optional step above the column is a guard, the last step the column itself.
func (g *gen) pathRead(r *colRead, steps []getStep, c ir.ResultColumn, lookup bool) {
	cur := gotName
	for j, st := range steps {
		last := j == len(steps)-1
		switch {
		case last && c.Presence:
			r.value = lparen + cur + st.call + nilTest + rparen
		case last && c.Optional:
			r.pair = columnPair(cur, st, lookup)
		case last:
			r.value = g.stepValue(c.Type, cur, st, lookup)
		case st.kind == stepNilable:
			r.guards = append(r.guards, cur+st.call+nilTest)
		}
		cur += st.call
	}
}

// wantCells are the expected-value cells of vector v, one per column and a presence beside each optional scalar field: placeholders for an error code or an absent sub-record (CONFORMANCE.md §7.2).
func (g *gen) wantCells(p *pure, cols []ir.ResultColumn, v *ir.Vector) []string {
	var out []string
	for _, c := range cols {
		leaf, ok := value.Value(nil), false
		if v.Code == "" {
			leaf, ok = g.leaf(p.fn.Result, v.Want, c)
		}
		out = append(out, g.columnCells(c, leaf, ok)...)
	}
	return out
}

// leaf is the value column c holds in w, the expected result, and whether the record holding it is present.
func (g *gen) leaf(res ir.TypeRef, w value.Value, c ir.ResultColumn) (value.Value, bool) {
	if len(c.Path) == 0 && c.Presence {
		return &value.Bool{V: !isNone(w)}, true
	}
	if isNone(w) {
		return nil, false
	}
	rec, _ := ir.PresentType(res).Named.(*ir.Record)
	cur := w
	for n, seg := range c.Path {
		r, isRec := cur.(*value.Record)
		i := -1
		if rec != nil {
			i = slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == seg })
		}
		if !isRec || i < 0 || i >= len(r.Fields) {
			g.failf(ErrMalformed, wantPathFormat, strings.Join(c.Path, dot), g.at)
			return nil, false
		}
		cur = r.Fields[i]
		if isNone(cur) && n < len(c.Path)-1 {
			return nil, false
		}
		rec, _ = rec.Fields[i].Type.Named.(*ir.Record)
	}
	if c.Presence {
		return &value.Bool{V: !isNone(cur)}, true
	}
	return cur, true
}

// columnCells is the vector cells of column c holding leaf: its value (its placeholder when absent) and, for an optional scalar, its presence.
func (g *gen) columnCells(c ir.ResultColumn, leaf value.Value, ok bool) []string {
	text := g.zeroOf(c.Type)
	if ok && leaf != nil && !isNone(leaf) {
		g.widthVector(resultName, c.Type, leaf)
		text = g.vectorLit(c.Type, leaf)
	}
	if !c.Optional {
		return []string{text}
	}
	return []string{text, strconv.FormatBool(ok && leaf != nil && !isNone(leaf))}
}

// isNone reports an absent optional.
func isNone(v value.Value) bool {
	_, none := v.(*value.None)
	return none || v == nil
}

// stepValue is the column a step reads: its pure value, or for a lookup's ref its key, through the key getter the record writes (CONFORMANCE.md §2.1: `ref T` as its key; CODEGEN.md §5.8).
func (g *gen) stepValue(t ir.TypeRef, cur string, st getStep, lookup bool) string {
	if lookup && st.key != "" {
		return cur + st.key
	}
	return g.toPure(t, cur+st.call)
}

// columnPair is an optional column as its value and presence: a lookup's optional ref is its key getter's pair, the zero key and false for none (CODEGEN.md §5.8).
func columnPair(cur string, st getStep, lookup bool) string {
	if lookup && st.key != "" {
		return cur + st.key
	}
	return cur + st.call
}

// optRefPair is a call returning an optional ref's entry as the pair of its key and its presence.
func (g *gen) optRefPair(call string, t ir.TypeRef, ref *ir.RefTarget) string {
	key := t
	return fmt.Sprintf(lookupOptRefFormat, g.pureType(key), call, keyStepValue, g.zeroOf(key), keyStepValue+dot+g.targetKey(ref))
}
