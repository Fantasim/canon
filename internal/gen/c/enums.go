package cgen

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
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

// enumType is a C enum to write: its name and doc, its members, and the code type of a @codes enum or a coded id, nil for one of positions.
type enumType struct {
	name, doc string
	members   []enumerator
	codes     *ir.TypeRef
}

// enums writes the declared enums in declaration order, each a type block with its helpers (CODEGEN.md §2.7, §8a.4 CS-08, §8a.3 CS-04 rules 1 and 3).
func (g *gen) enums() error {
	for _, e := range typesOf[*ir.Enum](g.p) {
		if err := g.enum(e); err != nil {
			return fmt.Errorf(fmtWrap, err, e.Name)
		}
	}
	return nil
}

// kindEnums writes each variant's kind enum, its cases at their ordinals, a fieldless case's doc on its member, with ToName, ToWire and FromWire (CODEGEN.md §2.6, §8a.4 CS-08; DECISIONS 744 (4)).
func (g *gen) kindEnums() error {
	for _, v := range typesOf[*ir.Variant](g.p) {
		t := enumType{name: g.pl.KindName(v)}
		for i, c := range v.Cases {
			m := enumerator{name: g.pl.KindMember(v, c), value: int64(i)}
			if len(c.Fields) == 0 {
				m.doc = c.Doc
			}
			t.members = append(t.members, m)
		}
		le, err := g.enumLayout(v.QName())
		if err != nil {
			return err
		}
		b := g.open(t.name)
		g.enumDecl(&b.h, t)
		tab := &table{typ: t.name, n: len(v.Cases), names: le.Names, wires: le.Wires, find: le.FromWire}
		g.own(b, arraysOf([]*clayout.Column{le.Names, le.Wires, le.Retired}, le.FromWire))
		if err := g.stringHelpers(b, tab); err != nil {
			return err
		}
		if err := g.fromWire(b, tab); err != nil {
			return err
		}
		g.close(b)
	}
	return nil
}

// branchEnums writes each dependent type's branch enum, its branches at their ordinals, a type block with no helper (CODEGEN.md §5.6, §8a.4 CS-08).
func (g *gen) branchEnums() {
	for _, d := range typesOf[*ir.Dependent](g.p) {
		t := enumType{name: g.pl.BranchName(d)}
		for i, br := range d.Branches {
			t.members = append(t.members, enumerator{name: g.pl.BranchMember(d, br), value: int64(i)})
		}
		b := g.open(t.name)
		g.enumDecl(&b.h, t)
		g.close(b)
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

// enumLayout is the tables clayout laid out for an enum or a variant kind (CS-08).
func (g *gen) enumLayout(qname string) (*clayout.Enum, error) {
	for _, e := range g.lay.Enums {
		if e.Name == qname {
			return e, nil
		}
	}
	return nil, fmt.Errorf(fmtWrap, errMalformed, qname)
}

// enum writes a declared enum's type block: its C++ values, positions or @codes codes, its count and live count, its code-to-position, Member and helpers (CS-08).
func (g *gen) enum(e *ir.Enum) error {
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
	le, err := g.enumLayout(e.QName())
	if err != nil {
		return err
	}
	b := g.open(t.name)
	g.enumDecl(&b.h, t)
	b.h.line(0, countFormat, g.pl.EnumCount(e), len(e.Members))
	if live < len(e.Members) {
		b.h.line(0, countFormat, g.pl.EnumLiveCount(e), live)
	}
	tab := &table{typ: t.name, n: len(e.Members), codes: e.Codes, codeCol: le.Codes, names: le.Names, wires: le.Wires}
	tab.retired, tab.find, tab.ofCode = le.Retired, le.FromWire, le.OfCode
	if e.Codes != nil {
		tab.ordinal = g.pl.EnumOrdinalOfCode(e)
	}
	// The codes first: the header reads them, and a string edit may add or drop a names' or wires' array (CL-15, DECISIONS 766 (4)).
	g.own(b, arraysOf([]*clayout.Column{le.Codes}, le.OfCode))
	g.own(b, arraysOf([]*clayout.Column{le.Names, le.Wires, le.Retired}, le.FromWire))
	if err := g.tableHelpers(b, tab, live); err != nil {
		return err
	}
	g.close(b)
	return nil
}

// tableHelpers writes an enum's or a coded id's helpers: the code-to-position and ToPosition under @codes, Member for an enum, then ToName, ToWire, FromWire, IsRetired, FromCode and LiveMember as the table has them (CS-08, CS-09).
func (g *gen) tableHelpers(b *block, t *table, live int) error {
	if t.codes != nil {
		if err := g.ordinalFn(b, t); err != nil {
			return err
		}
	}
	if t.names != nil {
		if err := g.memberFn(b, t); err != nil {
			return err
		}
	}
	for _, step := range []func(*block, *table) error{g.stringHelpers, g.fromWire, g.isRetired} {
		if err := step(b, t); err != nil {
			return err
		}
	}
	if t.codes != nil {
		g.fromCode(b, t)
	}
	if t.names != nil && live < t.n {
		return g.liveMember(b, t, live)
	}
	return nil
}

// enumDecl writes t's doc and declaration (CS-08): typedef enum, or a typedef of its code type, then one INT64_C macro per member (UINT64_C above INT64_MAX), when a code lies outside int32_t or it has no member, which no C enum holds (log-2026-12-21).
func (g *gen) enumDecl(w *writer, t enumType) {
	w.doc(0, t.doc)
	if len(t.members) == 0 || wide(t) {
		w.line(0, typedefFormat, codeType(t), t.name)
		for _, m := range t.members {
			w.doc(0, m.doc)
			w.line(0, cppruntime.DefineFormat, m.name, intMacro(bits64, t.codes.Signed || m.value >= 0, m.value))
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
	w.write(fmt.Sprintf(enumText, t.name, body.String()))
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
