package tsgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// Generated text of two or more lines, read from text/.
var (
	//go:embed text/bin_checks.txt
	binChecksFormat string
	//go:embed text/bin_dependent.txt
	binDependentFormat string
	//go:embed text/bin_variant.txt
	binVariantFormat string
	//go:embed text/bin_case_arm.txt
	binCaseArmFormat string
	//go:embed text/bin_arm.txt
	binArmFormat string
)

// binMismatch is armMismatch of check's tag against the enum or Bool its discriminant path reads in c, "" when that path reads none or no such value.
func (g *gen) binMismatch(c *binClass, check binCheck) string {
	if check.disc == nil {
		return ""
	}
	expr, guards, f := c.pathTo(check.disc)
	if f == nil {
		return ""
	}
	if f.Optional {
		guards = append(guards, expr+notNullOp)
	}
	if f.Type.Kind == types.Bool {
		cond := strings.Join(append(guards, fmt.Sprintf(binBoolArmFormat, expr)), andSep)
		return g.binFail(cond, binCheckAt, binArmMismatch, check.site, fmt.Sprintf(callFormat, stringFn, expr))
	}
	e, ok := f.Type.Named.(*ir.Enum)
	if !ok || f.Type.Kind != types.Enum {
		return ""
	}
	cond := strings.Join(append(guards, fmt.Sprintf(binEnumArmFormat, g.membersConst(e), expr)), andSep)
	return g.binFail(cond, binCheckAt, binArmMismatch, check.site, fmt.Sprintf(indexOfFormat, g.enumConst(e, namesSuffix), expr))
}

// pathTo is the expression of the value at the wire path segs of c's fields, through records only, with the guards that it is reached (each optional record present), and its field; a nil field for a path that leaves the records.
func (c *binClass) pathTo(segs []string) (expr string, guards []string, f *ir.Field) {
	fields := c.fields
	for {
		f = wireField(fields, segs)
		if f == nil {
			return "", nil, nil
		}
		if expr == "" {
			expr = c.locals[f]
		} else {
			expr += dot + fieldProp(f)
		}
		segs = segs[len(f.WirePath):]
		if len(segs) == 0 {
			return expr, guards, f
		}
		rec, ok := f.Type.Named.(*ir.Record)
		if !ok || f.Type.Kind != types.Record {
			return "", nil, nil
		}
		if f.Optional {
			guards = append(guards, expr+notNullOp)
		}
		fields = rec.Fields
	}
}

// wireField is the non-input field of fields whose wire path starts segs, nil for none.
func wireField(fields []*ir.Field, segs []string) *ir.Field {
	for _, f := range fields {
		if n := len(f.WirePath); f.Input == nil && n > 0 && n <= len(segs) && slices.Equal(f.WirePath, segs[:n]) {
			return f
		}
	}
	return nil
}

// binBody is a reader's statements: its checks' mark when it has some, its reads, then its checks.
func (g *gen) binReaderBody(c *binClass, ret string) string {
	var b strings.Builder
	checks := g.binChecks(c)
	if checks != "" {
		b.WriteString(indent + binMarkStmt + newline)
	}
	for _, s := range c.stmts {
		b.WriteString(indent + s + newline)
	}
	b.WriteString(checks)
	fmt.Fprintf(&b, returnFormat, indent, ret)
	return b.String()
}

// binRecordReader is `function read<T>($c)`: the record's body (BINARY.md §4.5), then its frozen literal; a row record of this package also takes its row's id and retired flag, the literal holding them first, and, when it is also held plainly, writes a second literal without them (CODEGEN.md §5.4, §5.9).
func (g *gen) binRecordReader(r *ir.Record) string {
	name := g.declare(g.readerName(r), r.QName())
	c := newBinClass(r.Fields)
	g.binBody(c, r.Fields, r.Methods, g.binOwnerName(r.Pkg, r.Name))
	params := binCursorParam
	ret := binRecordLiteral(c)
	if g.entries[r] && r.Pkg == g.p.Name {
		mark := ""
		if g.loose[r] {
			mark = optionalMark
		}
		params += fmt.Sprintf(binRowParamsFormat, mark, g.idTypeOf(r), mark)
		row := binRecordLiteral(c, idProp+keyValueSep+rowIDLocal, retiredProp+keyValueSep+binRetiredParam)
		if g.loose[r] {
			row = fmt.Sprintf(condFormat, rowIDLocal+strictEq+tsUndefined, ret, row)
		}
		ret = row
	}
	return fmt.Sprintf(readerFormat, name, params, g.named(r), g.binReaderBody(c, ret))
}

// binVariantReader reads a variant's case ordinal (case), then that case's body through its reader; a case without fields is its kind alone (BINARY.md §4.6).
func (g *gen) binVariantReader(v *ir.Variant) string {
	name := g.declare(g.readerName(v), v.QName())
	var arms strings.Builder
	var cases []string
	for i, c := range v.Cases {
		label := fmt.Sprintf(binCaseLabel, i)
		if i == len(v.Cases)-1 {
			label = binDefault
		}
		read := fmt.Sprintf(binFrozenFormat, fmt.Sprintf(bareLitFormat, quote(c.Wire)))
		if hasInterface(c) {
			read = fmt.Sprintf(binReadFormat, g.caseReaderName(v, c))
			cases = append(cases, g.binCaseReader(v, c))
		}
		fmt.Fprintf(&arms, binCaseArmFormat, label, read)
	}
	ord := fmt.Sprintf(binOrdFormat, len(v.Cases), binCaseKind, quote(binTypeName(ir.TypeRef{Kind: types.Variant, Named: v})))
	body := fmt.Sprintf(binVariantFormat, ord, arms.String())
	return strings.Join(append([]string{fmt.Sprintf(readerFormat, name, binCursorParam, g.named(v), body)}, cases...), newline)
}

// binCaseReader is `function read<V><Case>($c)`: the case's body, its owner `<Variant>.<case>` in a site, then its frozen literal, its kind first.
func (g *gen) binCaseReader(v *ir.Variant, c *ir.Case) string {
	g.temps = 0
	name := g.declare(g.caseReaderName(v, c), v.QName()+dot+c.Name)
	body := newBinClass(c.Fields)
	g.binBody(body, c.Fields, c.Methods, g.binOwnerName(v.Pkg, v.Name)+dot+c.Name)
	ret := binRecordLiteral(body, kindProp+keyValueSep+quote(c.Wire))
	return fmt.Sprintf(readerFormat, name, binCursorParam, g.caseType(ir.TypeRef{Kind: types.Case, Named: v, Case: c}), g.binReaderBody(body, ret))
}

// binDependentReader is `function read<D>($c, $s)`: the tag, an ordinal naming an arm that holds a value (arm), then that arm's value one level down, its site $s, the value's; the tag is left in $c.tag for the record holding the value (BINARY.md §4.11, §6.3).
func (g *gen) binDependentReader(d *ir.Dependent) string {
	name := g.declare(g.readerName(d), d.QName())
	var never []string
	for m, b := range d.ByMember {
		if b < 0 || b >= len(d.Branches) {
			never = append(never, strconv.Itoa(m))
		}
	}
	typ := quote(binTypeName(ir.TypeRef{Kind: types.TypeApp, Named: d}))
	var arms strings.Builder
	nest := &binNest{}
	last := len(d.Branches) - 1
	for i, br := range d.Branches {
		if i == last {
			arms.WriteString(binDefaultLine)
		}
		for _, m := range br.Members {
			if i < last {
				fmt.Fprintf(&arms, binCaseFormat, m)
			}
		}
		g.binArm(&arms, br, nest)
	}
	var neverArg string
	if len(never) > 0 {
		neverArg = listSep + lbracket + joinArgs(never) + rbracket
	}
	body := fmt.Sprintf(binDependentFormat, len(d.ByMember), typ, neverArg, g.named(d), arms.String())
	params := binCursorParam + binSiteParamDecl
	if binNestSize(d) > 0 {
		params += binNestParamDecl
	}
	return fmt.Sprintf(readerFormat, name, params, g.named(d), body)
}

// binArm writes one arm's read: its value one level down, `{ branch, value }` frozen, the values its record judges numbered by nest.
func (g *gen) binArm(b *strings.Builder, br *ir.Branch, nest *binNest) {
	code := g.binDeep(br.Type, g.binValue(br.Type, binSite{owner: binSiteParam, nest: nest}))
	var stmts strings.Builder
	for _, s := range code.stmts {
		stmts.WriteString(indent + indent + indent + s + newline)
	}
	fmt.Fprintf(b, binArmFormat, stmts.String(), fmt.Sprintf(binFrozenFormat, fmt.Sprintf(branchValueFormat, quote(br.Name), code.expr)))
}
