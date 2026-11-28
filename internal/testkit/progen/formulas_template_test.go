package progen_test

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/progen"
)

// prodTemplate interpolates one to three values of the scope (String, integer, enum, Duration,
// Float, Float32) between fixed fragments, an integer or a float now and then with a format spec.
func prodTemplate(g *fgen, t ftype, depth int) *fnode {
	var kids []*fnode
	var more []string
	format := progen.Pick(g.r, templateFrags)
	for range 1 + g.r.Intn(maxInterpolations) {
		pt := ftype{kind: progen.Pick(g.r, templateKinds)}
		if pt.kind == fkEnum {
			pt.enum = g.r.Intn(len(g.p.enums))
		}
		part := g.varOf(pt)
		if part == nil && pt.kind != fkString {
			part = g.anchor(g.expr(pt, depth-1))
		}
		if part == nil {
			continue
		}
		spec, tags := g.spec(pt.kind, "")
		kids, more = append(kids, part), append(more, tags...)
		format += "{%s" + spec + "}" + progen.Pick(g.r, templateFrags)
	}
	if len(kids) == 0 {
		return nil
	}
	n := g.node(t, tagTemplate, `"`+format+`"`, kids...)
	n.more = more
	return n
}

// spec is a format spec for an interpolated value of kind k, or none, and the constructs it is:
// `[+][[0]width][,][.N][x|X]`, x and X on integers only and with neither , nor .N, 0 without ,.
// want forces a spec (tagTemplateSpec) or a hexadecimal one (tagTemplateHex).
func (g *fgen) spec(k fkind, want string) (string, []string) {
	tags := map[fkind][]string{fkFloat: {tagTemplateFloat}, fkF32: {tagTemplateF32}}[k]
	if k != fkInt && k != fkFloat && k != fkF32 || want == "" && !g.r.OneIn(specOneIn) {
		return "", tags
	}
	var b strings.Builder
	b.WriteString(":")
	if g.r.OneIn(2) {
		b.WriteString("+")
	}
	zero := false
	if g.r.OneIn(2) {
		zero = g.r.OneIn(2)
		fmt.Fprintf(&b, "%s%d", map[bool]string{true: "0", false: ""}[zero], 1+g.r.Intn(maxSpecWidth))
	}
	if k == fkInt && (want == tagTemplateHex || want == "" && g.r.OneIn(hexOneIn)) {
		b.WriteString(progen.Pick(g.r, []string{"x", "X"}))
		return b.String(), append(tags, tagTemplateHex)
	}
	if !zero && g.r.OneIn(2) {
		b.WriteString(",")
	}
	if g.r.OneIn(2) {
		fmt.Fprintf(&b, ".%d", g.r.Intn(maxSpecDigits+1))
	}
	if b.Len() == 1 {
		b.WriteString("+")
	}
	if k == fkInt {
		return b.String(), append(tags, tagTemplateSpec)
	}
	return b.String(), append(tags, tagTemplateSpecFloat)
}

// partTemplate is a template of one value of kind k, typed by itself, its spec as want says.
func (g *fgen) partTemplate(k fkind, want string, depth int) *fnode {
	spec, tags := g.spec(k, want)
	n := g.node(ftype{kind: fkString}, tagTemplate, `"{%s`+spec+`}"`, g.anchor(g.expr(ftype{kind: k}, depth-1)))
	n.more = tags
	return n
}

// specTemplate is a template of one integer with a format spec, hexadecimal when want says so.
func (g *fgen) specTemplate(want string, depth int) *fnode {
	spec, tags := g.spec(fkInt, want)
	n := g.node(ftype{kind: fkString}, tagTemplate, `"{%s`+spec+`}"`, g.anchor(g.expr(intType, depth-1)))
	n.more = tags
	return n
}
