package cgen

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"
	"strings"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

//go:embed text/enum.txt
var enumText string

// enumerator is one member of a C enum: its name, its value, its doc.
type enumerator struct {
	name, doc string
	value     int64
}

// enumType is a C enum to write: its name and doc, its members, and the code type of a @codes enum or a coded id,
// nil for one of positions.
type enumType struct {
	name, doc string
	members   []enumerator
	codes     *ir.TypeRef
}

// enums writes the declared enums in declaration order (CODEGEN.md §2.7, §8a.4 CS-08).
func (g *gen) enums() {
	for _, e := range typesOf[*ir.Enum](g.p) {
		g.enum(e)
	}
}

// kindEnums writes each variant's kind enum, its cases at their ordinals; a fieldless case's doc goes on its member (CODEGEN.md §2.6, §8a.4 CS-08).
func (g *gen) kindEnums() {
	for _, v := range typesOf[*ir.Variant](g.p) {
		t := enumType{name: g.pl.KindName(v)}
		for i, c := range v.Cases {
			m := enumerator{name: g.pl.KindMember(v, c), value: int64(i)}
			if len(c.Fields) == 0 {
				m.doc = c.Doc
			}
			t.members = append(t.members, m)
		}
		g.enumBlock(t)
		g.h.blank()
	}
}

// branchEnums writes each dependent type's branch enum, its branches at their ordinals (CODEGEN.md §5.6, §8a.4 CS-08).
func (g *gen) branchEnums() {
	for _, d := range typesOf[*ir.Dependent](g.p) {
		t := enumType{name: g.pl.BranchName(d)}
		for i, b := range d.Branches {
			t.members = append(t.members, enumerator{name: g.pl.BranchMember(d, b), value: int64(i)})
		}
		g.enumBlock(t)
		g.h.blank()
	}
}

// typesOf are p's types of Go type T, in declaration order.
func typesOf[T ir.Type](p *ir.Package) []T {
	var out []T
	for _, t := range p.Types {
		if x, ok := t.(T); ok {
			out = append(out, x)
		}
	}
	return out
}

// enum writes a declared enum with C++'s values, positions or @codes codes, its count, and its live count when a member is retired (CS-08).
func (g *gen) enum(e *ir.Enum) {
	t := enumType{name: g.pl.EnumName(e), doc: e.Doc, codes: e.Codes}
	live := 0
	for i, m := range e.Members {
		v := int64(i)
		if e.Codes != nil {
			v = m.Code
		}
		t.members = append(t.members, enumerator{name: g.pl.Enumerator(e, m), doc: m.Doc, value: v})
		if !m.Retired {
			live++
		}
	}
	g.enumBlock(t)
	g.h.line(0, countFormat, g.pl.EnumCount(e), len(e.Members))
	if live < len(e.Members) {
		g.h.line(0, countFormat, g.pl.EnumLiveCount(e), live)
	}
	g.h.blank()
}

// enumBlock writes t's doc and declaration (CS-08): typedef enum, or a typedef of its code type, then one INT64_C macro per member (UINT64_C above INT64_MAX), when a code lies outside int32_t or it has no member, which no C enum holds (log-2026-12-21).
func (g *gen) enumBlock(t enumType) {
	g.h.doc(0, t.doc)
	if len(t.members) == 0 || wide(t) {
		g.h.line(0, typedefFormat, codeType(t), t.name)
		for _, m := range t.members {
			g.h.doc(0, m.doc)
			g.h.line(0, cppruntime.DefineFormat, m.name, intMacro(bits64, t.codes.Signed || m.value >= 0, m.value))
		}
		return
	}
	var body writer
	for i, m := range t.members {
		body.doc(1, m.doc)
		sep := listSep
		if i == len(t.members)-1 {
			sep = ""
		}
		body.line(1, enumeratorFormat+sep, m.name, strconv.FormatInt(m.value, decimalBase))
	}
	g.h.write(fmt.Sprintf(enumText, t.name, body.String()))
}

// codeType is the C type of an enum written as a typedef: its code type, or for one of positions the narrowest that holds them, as C++'s underlying type (§5.2).
func codeType(t enumType) string {
	if t.codes == nil {
		return intType(positionBits, false)
	}
	return intType(width(*t.codes), t.codes.Signed)
}

// wide reports a code outside int32_t, which no C enumerator holds (CS-08).
func wide(t enumType) bool {
	if t.codes == nil {
		return false
	}
	for _, m := range t.members {
		if m.value < math.MinInt32 || m.value > math.MaxInt32 || !t.codes.Signed && m.value < 0 {
			return true
		}
	}
	return false
}

// lastSegment is the last segment of a package path.
func lastSegment(path string) string { return path[strings.LastIndex(path, qnameSep)+1:] }
