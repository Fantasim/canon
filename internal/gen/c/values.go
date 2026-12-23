package cgen

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// vblock is one value's block (CODEGEN.md §8a.3 CS-04, CS-05): its type block, the layout and IR value it reads, its container, whether accessors are inline in the header, and its prototypes and inline definitions, written in that order so that every accessor is declared before one calls it.
type vblock struct {
	*block
	g            *gen
	lv           *clayout.Value
	iv           *ir.Value
	container    string
	inline       bool
	protos, defs writer
}

// accessor is one function of a value (CS-10-CS-22): its result, name, parameters and, without a container, the arguments passing them on, whether it is defined in .gen.c in both header modes (Read, CS-22; a dependent field's view, which only C initialises), whether it takes no container (a lookup, CS-25; a constant's, CS-08), and its body.
type accessor struct {
	ret, name, params, args string
	outOfLine, bare         bool
	body                    writer
}

// header reports whether the accessor's body is written in the header: an inline accessor of an inline header.
func (vb *vblock) header(a *accessor) bool { return vb.inline && !a.outOfLine }

// add writes an accessor: inline, its definition in the header; else its prototype in the header and its definition in .gen.c (CS-05).
func (vb *vblock) add(a *accessor) {
	if a.bare || vb.container == "" {
		vb.addBare(a)
		return
	}
	var b writer
	if a.params != voidParams {
		b.line(1, voidFormat, cruntime.CParamView)
	}
	if strings.HasSuffix(a.params, rowParamEnd) || strings.Contains(a.params, rowParamEnd+listSep) {
		b.line(1, voidFormat, cruntime.CParamRow)
	}
	body := b.String() + a.body.String()
	if vb.header(a) {
		vb.defs.write(fmt.Sprintf(inlineFnFormat, a.ret, a.name, a.params, body))
		return
	}
	vb.protos.line(0, prototypeFormat, a.ret, a.name, a.params)
	vb.c.blank()
	vb.c.write(fmt.Sprintf(definedFnFormat, a.ret, a.name, a.params, body))
}

// values writes a data emit's readers (dataValues) and, in a baked emit, each selected value's block in declaration order, then each package fn: a precomputed result, a lookup (CODEGEN.md §2.7, §8a.3 CS-04, §8a.5, §8a.7 CS-24, CS-25).
func (g *gen) values() error {
	if g.e.Mode == ir.ModeData {
		return g.dataValues()
	}
	if g.e.Mode != ir.ModeBaked {
		return nil
	}
	for _, v := range g.p.Values {
		if g.e.Values != nil && !slices.Contains(g.e.Values, v.Name) {
			continue
		}
		if err := g.value(v, g.pl.RootPosition(v), g.pl.Container(v), g.pl.Acquire(v)); err != nil {
			return fmt.Errorf(fmtWrap, err, v.Name)
		}
	}
	for _, fn := range g.p.Fns {
		if err := g.fn(fn); err != nil {
			return fmt.Errorf(fmtWrap, err, fn.Name)
		}
	}
	return nil
}

// layValue is the layout of the value named name: a let's, or a fn's <fn>Result.
func (g *gen) layValue(name string) (*clayout.Value, error) {
	for _, lv := range slices.Concat(g.lay.Values, g.lay.Fns) {
		if lv.Name == name {
			return lv, nil
		}
	}
	return nil, fmt.Errorf(fmtWrap, errMalformed, name)
}

// value writes value v under its root position, container and acquisition (CS-04, CS-10): a scalar's acquisition alone, else its block.
func (g *gen) value(v *ir.Value, root, container, acquire string) error {
	return g.valueWith(v, root, container, acquire, (*walker).value)
}

// valueWith writes value v's block as value does, its body written by body: a let's root position, or a lookup's
// result position and the lookup (CS-25).
func (g *gen) valueWith(v *ir.Value, root, container, acquire string, body func(*walker) error) error {
	lv, err := g.layValue(v.Name)
	if err != nil {
		return err
	}
	if !containedKinds[bare(&v.Type).Kind] {
		return g.scalarValue(v, lv, acquire)
	}
	b := g.open(container)
	b.global = g.globalRef
	vb := &vblock{block: b, g: g, lv: lv, iv: v, container: container, inline: g.e.CHeader == ir.CHeaderInline}
	if err := g.ownValue(vb); err != nil {
		return err
	}
	_, none := v.V.(*value.None)
	b.h.doc(0, valueDoc(v))
	b.h.line(0, containerFormat, container)
	w := &walker{g: g, vb: vb, root: root, segs: map[ir.Type]bool{}}
	if err := body(w); err != nil {
		return err
	}
	externs, reads := g.stampReads(b.h.String() + vb.protos.String() + vb.defs.String())
	b.h.write(externs)
	if v.Type.Kind == types.Optional && !vb.inline {
		b.inl.write(g.stableAcquire(b, container, acquire, reads, none))
	} else {
		b.inl.write(acquireText(container, acquire, b.stampObject, reads, none && v.Type.Kind == types.Optional))
	}
	b.inl.write(vb.protos.String())
	b.inl.write(vb.defs.String())
	b.value = &valueStamp{container: container}
	g.close(b)
	return nil
}

// stableAcquire is an optional value's Get<V>() under header: stable (DECISIONS 764; CS-05): in the header the prototype
// of its definition under the block's stamp and a static inline wrapper reading the stamps and calling it; in .gen.c the
// definition, the container's address, or NULL when the value is none.
func (g *gen) stableAcquire(b *block, container, acquire, reads string, none bool) string {
	ret, stamped := fmt.Sprintf(constPointerFormat, container), g.stamped(b, acquire)
	result := fmt.Sprintf(addressFormat, b.stampObject)
	if none {
		result = nullText
	}
	var own, h writer
	own.line(1, volatileReadFormat, b.stampObject)
	h.line(0, prototypeFormat, ret, stamped, voidParams)
	h.write(wrapper{ret, acquire, voidParams, stamped, ""}.text(own.String() + reads))
	b.c.blank()
	b.c.write(fmt.Sprintf(definedFnFormat, ret, stamped, voidParams, returned(result)))
	return h.String()
}

// valueDoc is a value's doc; an optional value with a container's adds that its acquisition is NULL when it is none and
// that its getters take a non-NULL container (DECISIONS 764).
func valueDoc(v *ir.Value) string {
	if v.Type.Kind != types.Optional || !containedKinds[bare(&v.Type).Kind] {
		return v.Doc
	}
	if v.Doc == "" {
		return optionalValueDoc
	}
	return v.Doc + newline + optionalValueDoc
}

// ownValue numbers the value's arrays in emission order, segment by segment, then its collections' and its own lookups (CN-03, CL-21), and writes its float arrays' literals (CL-12); a table's id block owns its keys and retired bits (CL-18).
func (g *gen) ownValue(vb *vblock) error {
	var arrays []*clayout.Array
	var lookups []*clayout.Lookup
	for _, s := range vb.lv.Segments {
		for _, c := range s.Columns {
			if vb.lv.IDs == nil || c != vb.lv.IDs.Retired {
				arrays = append(arrays, c.Arrays...)
			}
		}
		lookups = append(lookups, s.Find)
	}
	g.own(vb.block, append(arrays, arraysOf(nil, append(lookups, vb.lv.Lookups...)...)...))
	for _, ca := range vb.arrays {
		if !floatArrays[ca.a.Kind] {
			continue
		}
		texts, err := floatTexts(ca.a)
		if err != nil {
			return err
		}
		ca.floats = texts
	}
	return nil
}

// scalarValue is a value with no container (CS-10, CS-04's container-less rule; DECISIONS 750 (3)): T pfx_Get<V>(void),
// an optional one's bool pfx_Get<V>(T *out), false and *out zero when absent, defined in .gen.c under its stamped name
// behind a static inline wrapper, its stamp hashing the wrapper with the type blocks it names.
func (g *gen) scalarValue(v *ir.Value, lv *clayout.Value, acquire string) error {
	b := &block{byName: map[string]*cArray{}, global: g.globalRef}
	w := &walker{g: g, vb: &vblock{block: b, g: g, lv: lv, iv: v}}
	a := &accessor{params: voidParams, outOfLine: true}
	if err := w.slot(a, &v.Type, false, slotAt{site{}, zeroRow, ""}); err != nil {
		return err
	}
	args := ""
	if v.Type.Kind == types.Optional {
		a.params, args = strings.TrimPrefix(a.params, voidParams+listSep+space), cruntime.CParamOut
	}
	var h writer
	h.line(0, prototypeFormat, a.ret, g.pl.Stamped(acquire, zeroStamp), a.params)
	externs, reads := g.stampReads(h.String())
	h.write(externs)
	h.write(wrapper{a.ret, acquire, a.params, g.pl.Stamped(acquire, zeroStamp), args}.text(reads))
	real := g.pl.Stamped(acquire, stampOf(g.zeroed(h.String())+g.namedTypes(h.String())))
	g.h.doc(0, v.Doc)
	g.h.write(strings.ReplaceAll(h.String(), g.pl.Stamped(acquire, zeroStamp), real))
	g.h.blank()
	g.c.blank()
	g.c.write(fmt.Sprintf(definedFnFormat, a.ret, real, a.params, a.body.String()))
	return nil
}

// globalRef is the C name of an array of a block closed before, which a value reads: a table's id block, its code table (CL-18).
func (g *gen) globalRef(name string, inline bool) (string, error) {
	ca, ok := g.arrays[name]
	if !ok || !ca.used || inline && !ca.extern {
		return "", fmt.Errorf(fmtWrap, errMalformed, name)
	}
	return ca.name, nil
}

// expose marks the arrays of b that a value's accessors read as written, extern under an inline header (CL-18).
func (g *gen) expose(b *block, arrays []*clayout.Array) {
	for _, a := range arrays {
		if ca, ok := b.byName[a.Name]; ok {
			ca.used, ca.extern = true, ca.extern || g.e.CHeader == ir.CHeaderInline
		}
	}
}

// real is name with its block's sixteen zeros replaced by its stamp, once the block is closed.
func (g *gen) real(name string) string {
	for _, s := range g.stamps {
		if s.zero == name {
			return s.real
		}
	}
	return name
}

// zeroed is text with every stamp of a block closed before written as sixteen zeros (CS-04).
func (g *gen) zeroed(text string) string {
	for _, s := range slices.Concat(g.stamps, g.foreignStamps()) {
		text = strings.ReplaceAll(text, s.real, s.zero)
	}
	return text
}

// namedTypes are the texts of the type blocks text names, this package's and its imports', in package-path order, then
// declaration order (CS-04 rule 2; DECISIONS 751 (3), 752 (2)).
func (g *gen) namedTypes(text string) string {
	var b strings.Builder
	for _, t := range g.named(text) {
		b.WriteString(t.text)
	}
	return b.String()
}

// declRank is the declaration rank of the type block named owner: its declaration's source position, types and tables
// together, a kind or branch enum before its type's view (CS-04 rule 2; DECISIONS 751 (3), 752 (2)).
func (g *gen) declRank(owner string) int {
	for _, t := range g.p.Types {
		for j, name := range g.blockNames(t) {
			if name == owner {
				return orderOf(t)*blocksPerType + j
			}
		}
	}
	for _, v := range g.p.Values {
		if rec := tableRecordOf(v); rec != nil && g.pl.IDName(rec) == owner {
			return v.Order * blocksPerType
		}
	}
	return 0
}

// orderOf is a type's declaration order in its package (DECISIONS 752 (2)).
func orderOf(t ir.Type) int {
	switch x := t.(type) {
	case *ir.Enum:
		return x.Order
	case *ir.Record:
		return x.Order
	case *ir.Variant:
		return x.Order
	case *ir.Dependent:
		return x.Order
	}
	return 0
}

// blockNames are the owners of a type's blocks in their order: an enum's; a record's view; a variant's kind, then its
// view; a dependent type's branch, then its view.
func (g *gen) blockNames(t ir.Type) []string {
	switch x := t.(type) {
	case *ir.Enum:
		return []string{g.pl.EnumName(x)}
	case *ir.Variant:
		return []string{g.pl.KindName(x), g.pl.ViewName(x)}
	case *ir.Dependent:
		return []string{g.pl.BranchName(x), g.pl.ViewName(x)}
	}
	return []string{"", g.pl.ViewName(t)}
}

// tableRecordOf is the record of a table let, nil for any other value.
func tableRecordOf(v *ir.Value) *ir.Record {
	if v.Type.Kind != types.Table || v.Type.Elem == nil {
		return nil
	}
	rec, _ := v.Type.Elem.Named.(*ir.Record)
	return rec
}

// typedefPattern finds the C names a type block declares: a typedef's last word (CS-04 rule 1).
var typedefPattern = regexp.MustCompile(typedefNameRE)

// wordPattern finds the words a block's text holds, each tokenised once: its C names.
var wordPattern = regexp.MustCompile(wordRE)

// names are the C type names the block declares.
func (b *block) names() []string {
	var out []string
	for _, m := range typedefPattern.FindAllStringSubmatch(b.h.String(), -1) {
		out = append(out, m[1])
	}
	return append(out, b.owner)
}
