package cgen

import (
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

// A function over the bound on a generated body's lines, and its parts (CODEGEN.md §2.11, DECISIONS 435).
var (
	//go:embed text/bin/fill_area.txt
	binFillAreaText string
	//go:embed text/bin/fill_part.txt
	binFillPartText string
)

// namePattern finds the names a body holds, a member with the . or -> before it.
var namePattern = regexp.MustCompile(nameRE)

// parameter is one parameter a function's parts may take: its declaration and its name, given to those that use it.
type parameter struct{ decl, name string }

// usedIn are the parameters of ps the text holds, a member of the same name aside: their declarations and their names, each after a separator.
func usedIn(text string, ps ...parameter) (decls, names string) {
	words := namePattern.FindAllString(text, -1)
	for _, p := range ps {
		if slices.Contains(words, p.name) {
			decls, names = decls+argSep+p.decl, names+argSep+p.name
		}
	}
	return decls, names
}

// countPattern finds the declaration of a count or a tag a step reads into.
var countPattern = regexp.MustCompile(countRE)

// once is body with each count and tag its steps read into declared once, before it: under a trap gcc -Os keeps each declaration's own place, so that a view of a hundred collections would take as many (CBR-07).
func once(body string) string {
	var decls writer
	met := map[string]bool{}
	rest := countPattern.ReplaceAllStringFunc(body, func(line string) string {
		if decl := strings.TrimSpace(line); !met[decl] {
			met[decl] = true
			decls.text(1, decl)
		}
		return ""
	})
	return decls.String() + rest
}

// parts are units cut into parts, own the lines the uncut body holds outside them; nil for a body that fits.
func (r *reader) parts(units []string, own string) [][]string {
	lines := make([]int, len(units))
	for i, u := range units {
		lines[i] = strings.Count(u, newline)
	}
	var out [][]string
	start := 0
	for _, end := range ir.PartEnds(lines, r.g.partOver, strings.Count(own, newline)+binPartLines, binPartLines) {
		out = append(out, units[start:end])
		start = end
	}
	return out
}

// cutJudge writes the function of stem checking j's class from its units, the first its bit area's, cut into parts when it is too long; what its notes keep is its own.
func (r *reader) cutJudge(j *judging, stem string, units []string) string {
	name := r.name(stem)
	params, _ := j.of.params()
	head := noteState(j.words) + units[0]
	shared := []parameter{binScratchParameter, binKeysParameter, binHeadsParameter, binFirstParameter, binBitsParameter, binWordsParameter}
	var calls strings.Builder
	parts := r.parts(units[1:], head)
	r.frames[j.class.qname] = max(r.frames[j.class.qname], frameBytes(j, j.words, parts != nil))
	for i, p := range parts {
		body := strings.Join(p, "")
		decls, names := usedIn(body, shared...)
		part := r.name(fmt.Sprintf(numberedFormat, stem, i+1))
		r.fns.blank()
		r.fns.write(fmt.Sprintf(binJudgeText, part, decls, body, ""))
		calls.WriteString(indented(fmt.Sprintf(binJudgeCallText, part, names), 1))
	}
	if parts == nil {
		calls.WriteString(strings.Join(units[1:], ""))
	}
	plain := ""
	if binWordBytes*j.words > cruntime.BinPlainBytes {
		plain = r.use(binStemPlain) + space
	}
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binJudgeText, name, params, head+calls.String(), plain))
	return name
}

// noteState declares the words a record's notes keep, all 0.
func noteState(words int) string {
	var w writer
	if words > 0 {
		w.line(1, binWordsDeclFormat, words)
	}
	for i := range words {
		w.line(1, assignFormat, fmt.Sprintf(binWordFormat, i), zeroRow)
	}
	return w.String()
}

// fillArea passes a bit area of n checked bytes, "" for none, its first one kept for a body that reads it.
func fillArea(n int, body string) string {
	if n == 0 {
		return ""
	}
	if _, names := usedIn(body, binBitsParameter); names == "" {
		return indent + skipBytes(n) + newline
	}
	return fmt.Sprintf(binFillAreaText, n)
}

// cut writes the function filling f's view from its units, cut into parts when it is too long, f.plain before each one's type.
func (f *fill) cut(view string, units []string) string {
	r, stem, area := f.r, binStemFill+underscore+f.class.qname, fillArea
	if f.handed {
		area = r.passArea
	}
	name, head := r.name(stem), area(areaBytes(f.plan.Plan), strings.Join(units, ""))
	var calls strings.Builder
	parts := r.parts(units, head)
	for i, p := range parts {
		body := once(strings.Join(p, ""))
		decls, names := usedIn(body, slices.Concat([]parameter{binFileParameter, binBitsParameter}, binCarried)...)
		part := r.name(fmt.Sprintf(numberedFormat, stem, i+1))
		r.fns.blank()
		r.fns.write(fmt.Sprintf(binFillPartText, part, view, decls, body, f.plain))
		fmt.Fprintf(&calls, binFillPartCallFormat, part, names)
	}
	if parts == nil {
		calls.WriteString(strings.Join(units, ""))
	}
	body := once(calls.String())
	if _, names := usedIn(body, binFileParameter); names == "" {
		head += binUnusedFile
	}
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binFillText, name, view, head, body, f.plain, r.levelled(name, head+body)))
	return name
}
