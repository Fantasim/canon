package cgen

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The fill of a view from checked bytes (CODEGEN.md §8a.6 CS-20-CS-22, §8a.12 CBR-04).
var (
	//go:embed text/bin/fill.txt
	binFillText string
	//go:embed text/bin/fill_variant.txt
	binFillVariantText string
	//go:embed text/bin/fill_case.txt
	binFillCaseText string
	//go:embed text/bin/else.txt
	binElseText string
	//go:embed text/bin/fill_union.txt
	binFillUnionText string
	//go:embed text/bin/fill_held.txt
	binFillHeldText string
	//go:embed text/bin/fill_rec.txt
	binFillRecText string
)

// fill is one view being filled from a checked value's bytes: its reader, its class, its bit area, and what its functions carry when they store zeros in a row (CBR-13).
type fill struct {
	r     *reader
	class class
	plan  *written
	plain string
	w     writer
}

// filler is the function filling the view of class t from a checked value, written once.
func (r *reader) filler(t ir.Type) string {
	key := fnKey{word: binStemFill, of: t}
	if name, ok := r.made[key]; ok {
		return name
	}
	switch x := t.(type) {
	case *ir.Record:
		r.made[key] = r.fillClass(recordClass(x), r.g.plan(x).ViewName(x))
	case *ir.Variant:
		r.made[key] = r.fillVariant(x)
	default:
		r.fail(binStemFill)
	}
	return r.made[key]
}

// fillClass writes the fill of a record's or a case's view: its presence bits, then each field and stored result.
func (r *reader) fillClass(c class, view string) string {
	f := &fill{r: r, class: c, plan: writtenOf(c.fields, c.fns)}
	units := []string{f.has()}
	for _, s := range f.plan.order {
		if slotType(s).Kind != types.Never {
			units = append(units, f.slot(s))
		}
	}
	return r.cutFill(binStemFill+underscore+c.qname, view, f.plain, areaBytes(f.plan.Plan), units)
}

// fillVariant writes the fill of a variant's view: its kind, then its case's view (CS-20).
func (r *reader) fillVariant(x *ir.Variant) string {
	pl := r.g.plan(x)
	var cases strings.Builder
	for i, c := range x.Cases {
		var step string
		if r.g.pl.Viewless(c) {
			step = skipBytes(viewlessBytes(c.Fields, c.Methods))
		} else {
			fill := r.fillClass(caseClass(x, c), pl.ViewName(c))
			step = fmt.Sprintf(binFillCallFormat, fill, cruntime.CParamOut+arrow+cruntime.CMemberAs+dot+pl.ViewCaseMember(c), r.pass(fill))
		}
		if step != "" {
			fmt.Fprintf(&cases, binFillCaseText, i, step)
		}
	}
	name := r.name(binStemFill + underscore + x.QName())
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binFillVariantText, name, pl.ViewName(x), pl.KindName(x), cases.String(), r.levelled(name, cases.String())))
	return name
}

// skipBytes is the step over n bytes, "" for none.
func skipBytes(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(binSkipBytesFormat, n)
}

// viewlessBytes is the size of a checked value of a class without a view (DECISIONS 780 (1)): its bit area, whose bits are all 0, and those of the records its fields and stored results hold.
func viewlessBytes(fields []*ir.Field, fns []*ir.ExportFn) int {
	n := areaBytes(binwire.PlanOf(fields, fns))
	for _, part := range classParts(fields, fns) {
		if rec, ok := part.Named.(*ir.Record); ok {
			n += viewlessBytes(rec.Fields, rec.Methods)
		}
	}
	return n
}

// has copies the presence bits of the optional members, one store per byte, in the view's order: the optional fields, then the optional stored results, a Never? one having none (CS-21).
func (f *fill) has() string {
	var bits []int
	for _, s := range f.plan.Slots {
		if s.Presence >= 0 && slotType(s).Kind != types.Never {
			bits = append(bits, s.Presence)
		}
	}
	var w writer
	for i := 0; i < len(bits); i += bitsPerByte {
		var terms []string
		for j, b := range bits[i:min(i+bitsPerByte, len(bits))] {
			terms = append(terms, fmt.Sprintf(ternaryFormat, bitText(b), countText(1<<j), zeroRow))
		}
		byte := strings.Join(terms, binBitOr)
		if len(terms) > 1 {
			byte = paren(byte)
		}
		w.line(1, binHasSetFormat, cruntime.CMemberHas, i/bitsPerByte, byte)
	}
	return w.String()
}

// slot fills a field's or a stored result's member: a Bool from its bit, which is 0 when absent; an optional one from its value or as zero, member by member (CS-21).
func (f *fill) slot(s binwire.Slot) string {
	lv, value := f.member(s)
	outer := f.w
	f.w = writer{}
	defer func() { f.w = outer }()
	switch {
	case s.Value >= 0:
		f.w.line(1, assignFormat, lv, bitText(s.Value))
	case isCells(s):
		(&sweep{r: f.r, w: &f.w, depth: 1, lv: lv}).loadCells(s.Fn)
	case s.Presence < 0:
		f.present(1, lv, value, s)
	default:
		f.present(nestedDepth, lv, value, s)
		f.absent(lv, value, s)
		if body := f.w.String(); body != "" {
			return indented(fmt.Sprintf(binWhenText, bitText(s.Presence)), 1) + body + indent + blockClose + newline
		}
	}
	return f.w.String()
}

// present reads a slot's value into lv, and its define's value into value unless that is "".
func (f *fill) present(depth int, lv, value string, s binwire.Slot) {
	if isMask(s) {
		(&sweep{r: f.r, w: &f.w, depth: depth, lv: lv}).loadMask()
		return
	}
	if s.Field != nil && f.r.g.cutClass(f.class.qname, s.Field) {
		name := f.r.skipper(classOf(bare(&s.Field.Type)))
		f.w.textf(depth, binFillRecText, lv, name, f.r.pass(name))
		return
	}
	f.load(depth, lv, value, slotType(s))
}

// member is the lvalue of a slot's member and that of its define's value, "" for none (CS-20).
func (f *fill) member(s binwire.Slot) (lv, value string) {
	pl := f.r.g.pl
	if s.Fn != nil {
		return cruntime.CParamOut + arrow + pl.ViewResultMember(s.Fn), ""
	}
	if ir.DefinesRef(s.Field.Type) {
		value = cruntime.CParamOut + arrow + pl.ViewValueMember(s.Field)
	}
	return cruntime.CParamOut + arrow + pl.ViewMember(s.Field), value
}

// absent writes an absent member as zero; an absent record without a view has no member (DECISIONS 780 (1)).
func (f *fill) absent(lv, value string, s binwire.Slot) {
	t := slotType(s)
	if c := classOf(t); c != nil && f.r.g.pl.Viewless(c) {
		return
	}
	f.w.lines(1, binElseText)
	f.r.zeroMember(&f.w, nestedDepth, lv, t, s.Field != nil && f.r.g.cutClass(f.class.qname, s.Field))
	if value != "" {
		f.w.line(nestedDepth, assignFormat, value, zeroText)
	}
}

// load reads a checked value of type t into lv, and its define's value into value unless that is "".
func (f *fill) load(depth int, lv, value string, t *ir.TypeRef) {
	write, ok := loads[t.Kind]
	if !ok {
		f.r.fail(lv)
		return
	}
	write(f, depth, lv, t)
	if d := ir.DefinesOf(f.r.g.p, ir.DefineTarget(*t)); value != "" && d != nil {
		f.w.line(depth, binDefineSetFormat, f.r.use(binStemDefine), lv, f.r.definedIn(d), value)
	}
}

// loadBool is a byte that is not 0.
func loadBool(f *fill, depth int, lv string, _ *ir.TypeRef) {
	f.w.line(depth, assignFormat, lv, binNextBool)
}

// loadInt is an integer or a Duration in its member's type.
func loadInt(f *fill, depth int, lv string, t *ir.TypeRef) {
	typ, read := durationType, binGetSigned
	if t.Kind == types.Int {
		typ, _ = numberCType(*t)
		if t.Bits != 0 && !t.Signed {
			read = binGetUnsigned
		}
	}
	f.w.line(depth, assignFormat, lv, fmt.Sprintf(castFormat, typ, read))
}

// loadFloat is a Float's bytes, copied into its member.
func loadFloat(f *fill, depth int, lv string, t *ir.TypeRef) {
	f.w.line(depth, binGetFloatFormat, width(*t), lv)
}

// loadString is a String in place, in the caller's bytes.
func loadString(f *fill, depth int, lv string, _ *ir.TypeRef) {
	f.w.line(depth, assignFormat, lv, binGetStr)
}

// loadEnum is a member's value from its ordinal: a position, or a code under @codes.
func loadEnum(f *fill, depth int, lv string, t *ir.TypeRef) {
	en, _ := t.Named.(*ir.Enum)
	f.w.line(depth, assignFormat, lv, f.r.member(en, binGetUnsigned))
}

// loadClass fills a nested view; a record without one has its bytes stepped over (DECISIONS 780 (1)).
func loadClass(f *fill, depth int, lv string, t *ir.TypeRef) {
	if rec, ok := t.Named.(*ir.Record); ok && f.r.g.pl.Viewless(rec) {
		if step := skipBytes(viewlessBytes(rec.Fields, rec.Methods)); step != "" {
			f.w.text(depth, step)
		}
		return
	}
	name := f.r.filler(t.Named)
	f.w.line(depth, binFillCallFormat, name, lv, f.r.pass(name))
}

// loadRef is a ref's key: a coded table's id from its code, another package's id from its wire key, else the key (CS-15).
func loadRef(f *fill, depth int, lv string, t *ir.TypeRef) {
	k := f.r.g.keyOf(t)
	switch {
	case k.set != nil:
		read := binGetUnsigned
		if k.set.Signed {
			read = binGetSigned
		}
		f.w.line(depth, assignFormat, lv, k.idOf(read))
	case k.rec != nil:
		f.w.textf(depth, binFillHeldText, k.helper(cruntime.CFromWire), lv)
	default:
		f.load(depth, lv, "", &k.wire)
	}
}

// loadUnion is a literal union's string: its literal's, or its base's wire (CS-14).
func loadUnion(f *fill, depth int, lv string, t *ir.TypeRef) {
	k := f.r.g.keyOf(t.Elem)
	base := binGetStr
	switch en, _ := k.wire.Named.(*ir.Enum); {
	case k.set != nil:
		read := binGetUnsigned
		if k.set.Signed {
			read = binGetSigned
		}
		base = fmt.Sprintf(callFormat, k.helper(cruntime.CToWire), k.idOf(read))
	case en != nil:
		base = f.r.enumWire(en, f.r.member(en, binGetUnsigned))
	}
	f.w.textf(depth, binFillUnionText, lv, base, fmt.Sprintf(binLiteralAtFormat, f.r.use(binStemLiteral), f.r.literalsAt(t.Literals)))
}

// loadDependent fills a dependent view: every define arm's value 0, its branch, then the arm that holds, with its define's value (CS-20; DECISIONS 747 (3)).
func loadDependent(f *fill, depth int, lv string, t *ir.TypeRef) {
	dep, ok := t.Named.(*ir.Dependent)
	if !ok {
		f.r.fail(lv)
		return
	}
	pl := f.r.g.plan(dep)
	for _, br := range dep.Branches {
		if ir.DefinesRef(br.Type) {
			f.plain = f.r.use(binStemPlain) + space // as many zeros as arms, here and when it is absent
			f.w.line(depth, assignFormat, lv+dot+pl.ViewBranchValueMember(br), zeroText)
		}
	}
	f.w.textf(depth, binSwitchOpenText, binOrdinalCall)
	for b, br := range dep.Branches {
		f.w.textf(depth, binSwitchArmText, caseLabels(dep, b))
		f.w.line(depth+1, assignFormat, lv+dot+cruntime.CMemberBranch, fmt.Sprintf(castFormat, pl.BranchName(dep), strconv.Itoa(b)))
		value := ""
		if ir.DefinesRef(br.Type) {
			value = lv + dot + pl.ViewBranchValueMember(br)
		}
		f.load(depth+1, lv+dot+cruntime.CMemberAs+dot+pl.ViewBranchMember(br), value, &br.Type)
		f.w.lines(depth, binSwitchBreakText)
	}
	f.w.lines(depth, binSwitchAllText)
}
