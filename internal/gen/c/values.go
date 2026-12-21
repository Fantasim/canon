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
)

// vblock is one value's block (CODEGEN.md §8a.3 CS-04, CS-05): its type block, the layout and IR value it reads, its container, whether accessors are inline in the header, and its prototypes and inline definitions, written in that order so that every accessor is declared before one calls it.
type vblock struct {
	*block
	lv           *clayout.Value
	iv           *ir.Value
	container    string
	inline       bool
	protos, defs writer
}

// accessor is one function of a value (CS-10-CS-22): its result, name and parameters, whether it is defined in .gen.c in both header modes (Read, CS-22; a dependent field's view, which only C initialises), and its body.
type accessor struct {
	ret, name, params string
	outOfLine         bool
	body              writer
}

// header reports whether the accessor's body is written in the header: an inline accessor of an inline header.
func (vb *vblock) header(a *accessor) bool { return vb.inline && !a.outOfLine }

// add writes an accessor: inline, its definition in the header; else its prototype in the header and its definition in .gen.c (CS-05).
func (vb *vblock) add(a *accessor) {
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

// values writes, in a baked emit, each selected value's block in declaration order, then each package fn's stored result (CODEGEN.md §2.7, §8a.3 CS-04, §8a.5, §8a.7 CS-24); a fn C writes as a function is GEN-C-FNS's, not built here.
func (g *gen) values() error {
	if g.e.Mode != ir.ModeBaked {
		return nil
	}
	for _, fn := range g.p.Fns {
		if ir.FnResult(fn) == nil || fn.Kind != ir.FnPrecomputed {
			return fmt.Errorf(fmtKind, ErrUnbuilt, fn.Name, fn.Result.Kind)
		}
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
		r := ir.FnResult(fn)
		if err := g.value(r, g.pl.ResultPosition(fn), g.pl.ResultContainer(fn), g.pl.ResultAcquire(fn)); err != nil {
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
	lv, err := g.layValue(v.Name)
	if err != nil {
		return err
	}
	if !containedKinds[bare(&v.Type).Kind] {
		return g.scalarValue(v, lv, acquire)
	}
	b := g.open(container)
	b.global = g.globalRef
	vb := &vblock{block: b, lv: lv, iv: v, container: container, inline: g.e.CHeader == ir.CHeaderInline}
	if err := g.ownValue(vb); err != nil {
		return err
	}
	b.h.doc(0, v.Doc)
	b.h.line(0, containerFormat, container)
	w := &walker{g: g, vb: vb, root: root, segs: map[ir.Type]bool{}}
	if err := w.value(); err != nil {
		return err
	}
	b.inl.line(0, acquireFormat, container, acquire, b.stampObject)
	b.inl.write(vb.protos.String())
	b.inl.write(vb.defs.String())
	b.value = &valueStamp{container: container}
	g.close(b)
	return nil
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
	w := &walker{g: g, vb: &vblock{block: b, lv: lv, iv: v}}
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
	h.line(0, wrapperFormat, a.ret, acquire, a.params, g.pl.Stamped(acquire, zeroStamp), args)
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
	for _, s := range g.stamps {
		text = strings.ReplaceAll(text, s.real, s.zero)
	}
	return text
}

// namedTypes are the texts of the type blocks whose names text holds, in declaration order (CS-04 rule 2): a type's
// blocks at its place among the package's types (a variant's kind before its view, a dependent type's branch before its
// view), then the tables' ids in the order of their lets.
func (g *gen) namedTypes(text string) string {
	words := map[string]bool{}
	for _, w := range wordPattern.FindAllString(text, -1) {
		words[w] = true
	}
	var named []typeText
	for _, t := range g.types {
		if slices.ContainsFunc(t.names, func(n string) bool { return words[n] }) {
			named = append(named, t)
		}
	}
	slices.SortStableFunc(named, func(a, b typeText) int { return a.rank - b.rank })
	var b strings.Builder
	for _, t := range named {
		b.WriteString(t.text)
	}
	return b.String()
}

// declRank is the declaration rank of the type block named owner: two per type of the package, in declaration order
// (a kind or branch enum first, a view second), then one per table let, after every type.
func (g *gen) declRank(owner string) int {
	for i, t := range g.p.Types {
		for j, name := range g.blockNames(t) {
			if name == owner {
				return i*blocksPerType + j
			}
		}
	}
	for i, v := range g.p.Values {
		if rec := tableRecordOf(v); rec != nil && g.pl.IDName(rec) == owner {
			return len(g.p.Types)*blocksPerType + i
		}
	}
	return len(g.p.Types)*blocksPerType + len(g.p.Values)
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
