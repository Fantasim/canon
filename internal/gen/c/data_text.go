package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/diag"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

// The source a data emit's functions need before them (CODEGEN.md §8a.12 CBR-09, CBR-13): its texts, its refusals, the functions that refuse, a Float's bounds, its literals and the search of a define.
var (
	//go:embed text/bin/plain.txt
	binPlainText string
	//go:embed text/bin/texts.txt
	binTextsText string
	//go:embed text/bin/refusals.txt
	binRefusalsText string
	//go:embed text/bin/refuse.txt
	binRefuseText string
	//go:embed text/bin/refuse_text.txt
	binRefuseTextText string
	//go:embed text/bin/refuse_number.txt
	binRefuseNumberText string
	//go:embed text/bin/refuse_arm.txt
	binRefuseArmText string
	//go:embed text/bin/refuse_row.txt
	binRefuseRowText string
	//go:embed text/bin/outside.txt
	binOutsideText string
	//go:embed text/bin/literals.txt
	binLiteralsText string
	//go:embed text/bin/is_literal.txt
	binIsLiteralText string
	//go:embed text/bin/define.txt
	binDefineText string
	//go:embed text/bin/define_table.txt
	binDefineTableText string
)

// refusal is one refusal of the file's functions: E8154's variant by its enumerator, the site it names ("" for none) and its last text, a bound or a type ("" for none).
type refusal struct{ code, site, what string }

// text is where s starts in the file's text object, its bytes and a NUL (CBR-13); 0 for "".
func (r *reader) text(s string) int {
	at, ok := r.textAt[s]
	if !ok {
		at = r.textBytes
		r.textAt[s], r.texts = at, append(r.texts, s)
		r.textBytes += len(s) + 1
	}
	return at
}

// textExpr is the C expression of the file's text s, NULL where CANON_BIN_NO_TEXT compiles it out.
func (r *reader) textExpr(s string) string {
	return fmt.Sprintf(binTextFormat, r.use(binStemText), r.text(s))
}

// refusal is the number of refusal x among the file's.
func (r *reader) refusal(code, site, what string) int {
	x := refusal{code, site, what}
	i := slices.Index(r.refusals, x)
	if i < 0 {
		i = len(r.refusals)
		r.refusals = append(r.refusals, x)
	}
	return i
}

// variant is E8154's variant whose canon_bin_code enumerator is code (CBR-09), from the catalogue (DECISIONS 27).
func (r *reader) variant(code string) diag.Variant {
	vs := diag.E8154.Def().Variants
	i := slices.IndexFunc(vs, func(v diag.Variant) bool { return ir.TSUpperSnake(v.Name) == code })
	var found diag.Variant
	if i >= 0 {
		found = vs[i]
	} else {
		r.fail(code)
	}
	return found
}

// template is the template of code's variant when a generated reader writes it, which is when it names a site; "" for one the runtime writes.
func (r *reader) template(code string) string {
	if text := r.variant(code).Template; strings.Contains(text, binSitePlace) {
		return text
	}
	return ""
}

// fail records IR no valid program gives.
func (g *gen) fail(what string) {
	if g.err == nil {
		g.err = fmt.Errorf(fmtWrap, errMalformed, what)
	}
}

// fail is the generation's.
func (r *reader) fail(what string) { r.g.fail(what) }

// helpers is the source the file's functions need before them, each part written when one uses it.
func (r *reader) helpers() string {
	var w writer
	refusals := r.refusalRows()
	for _, h := range binHelpers {
		if r.uses[h.stem] {
			w.blank()
			w.write(h.write(r, refusals))
		}
	}
	return w.String()
}

// refusalRows are the rows of the refusal table, whose texts it puts in the text object first.
func (r *reader) refusalRows() string {
	var w writer
	for _, x := range r.refusals {
		w.line(1, binRefusalFormat, x.code, r.text(r.template(x.code)), r.text(x.site), r.text(x.what))
	}
	if len(r.refusals) > 0 {
		r.use(binStemText)
	}
	return w.String()
}

// plainSource is the attribute of a function whose stores of zero stay stores (CBR-13).
func plainSource(r *reader, _ string) string { return fmt.Sprintf(binPlainText, r.use(binStemPlain)) }

// textsSource is the text object and the function giving a text's address in it.
func textsSource(r *reader, _ string) string {
	var members, values writer
	for i, s := range r.texts {
		members.line(1, binTextMemberFormat, i, len(s)+1)
		values.line(1, binTextValueFormat, quote(s, true))
	}
	return fmt.Sprintf(binTextsText, members.String(), r.name(binStemTexts), values.String(), r.use(binStemText))
}

// refuseSource is the refusal table and the function refusing with its static texts alone.
func refuseSource(r *reader, rows string) string {
	width := bits16
	if r.textBytes > binWideTexts {
		width = bits32
	}
	return fmt.Sprintf(binRefusalsText, intType(width, false), r.use(binStemRefusals), rows)
}

// refuseWith is the source of a function refusing with the refusal table's row d.
func refuseWith(stem string, text *string) func(*reader, string) string {
	return func(r *reader, _ string) string {
		return fmt.Sprintf(*text, r.use(stem), r.use(binStemRefusals), r.use(binStemText))
	}
}

// refuseAlone is the source of a function refusing with a template of the runtime's.
func refuseAlone(stem string, text *string) func(*reader, string) string {
	return func(r *reader, _ string) string { return fmt.Sprintf(*text, r.use(stem)) }
}

// isLiteralSource is the test of a string against a run of the file's literals.
func isLiteralSource(r *reader, _ string) string {
	return fmt.Sprintf(binIsLiteralText, r.use(binStemIsLiteral), r.use(binStemLiteral))
}

// outsideSource is the test of a Float's bits against two bounds, for a Float or a Float32.
func outsideSource(stem string, bits int) func(*reader, string) string {
	return func(r *reader, _ string) string { return fmt.Sprintf(binOutsideText, r.use(stem), bits, bits-1) }
}

// literalsSource are the literals of the file's literal unions, their bytes and their ends, and the function giving one.
func literalsSource(r *reader, _ string) string {
	var bytes, ends []string
	at := 0
	for _, l := range r.literals {
		for i := range len(l) {
			bytes = append(bytes, fmt.Sprintf(byteFormat, l[i]))
		}
		at += len(l)
		ends = append(ends, countText(at))
	}
	if at == 0 {
		bytes = append(bytes, zeroRow) // the one literal is ""
	}
	return fmt.Sprintf(binLiteralsText, r.name(binStemLiteralBytes), valueLines(bytes), r.name(binStemLiteralEnds), valueLines(ends), r.use(binStemLiteral))
}

// valueLines are an initialiser's values, valuesPerLine on a line.
func valueLines(vals []string) string {
	var w writer
	for i := 0; i < len(vals); i += valuesPerLine {
		w.text(1, strings.Join(vals[i:min(i+valuesPerLine, len(vals))], listSep+space)+listSep)
	}
	return w.String()
}

// literalsAt is where literal union literals ls start among the file's literals.
func (r *reader) literalsAt(ls []string) int {
	for i := 0; i+len(ls) <= len(r.literals); i++ {
		if slices.Equal(r.literals[i:i+len(ls)], ls) {
			return i
		}
	}
	r.literals = append(r.literals, ls...)
	return len(r.literals) - len(ls)
}

// owner is a class's name in a site: bare in this package, else qualified (BINARY.md §6.5).
func (r *reader) owner(pkg, name string) string {
	if pkg == r.g.p.Name || pkg == "" {
		return name
	}
	return pkg + qnameSep + name
}

// fnSite is a stored result's field in a site, $ and its name (BINARY.md §6.5).
func fnSite(fn *ir.ExportFn) string { return binFnMark + fn.Name }

// definedIn is the arguments naming define table d to the search of a define: its values, its names' ends, its names and their count.
func (r *reader) definedIn(d *ir.DefineTable) string {
	r.uses[r.g.pl.DefinesName(d)] = true
	return fmt.Sprintf(binDefineArgs, r.g.pl.DefinesName(d), len(d.Names))
}

// definesSource are the define tables the file's refs name, then the search of one by its name.
func definesSource(r *reader, _ string) string {
	var w writer
	for _, d := range ir.EmitDefines(r.g.p, r.g.e) {
		if !r.uses[r.g.pl.DefinesName(d)] {
			continue
		}
		w.write(r.defineTable(d))
		w.blank()
	}
	w.write(fmt.Sprintf(binDefineText, r.use(binStemDefine), cruntime.CParamKey))
	return w.String()
}

// defineTable is define table d as the search reads it (CBR-13): the names' values, where each name ends, and the names one after the other, sorted by bytes as p.Defines has them.
func (r *reader) defineTable(d *ir.DefineTable) string {
	values, ends := make([]string, len(d.Names)), make([]string, len(d.Names))
	var names []string
	at := 0
	for i, name := range d.Names {
		at += len(name)
		values[i], ends[i] = intMacro(bits64, true, d.Values[i]), countText(at)
		for j := range len(name) {
			names = append(names, fmt.Sprintf(byteFormat, name[j]))
		}
	}
	if len(values) == 0 {
		values, ends = []string{zeroText}, []string{zeroRow}
	}
	if at == 0 {
		names = []string{zeroRow}
	}
	return fmt.Sprintf(binDefineTableText, r.g.pl.DefinesName(d), len(values), len(names),
		indented(valueLines(values), 1), indented(valueLines(ends), 1), indented(valueLines(names), 1))
}
