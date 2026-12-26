package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The fill of a view (CODEGEN.md §8a.6 CS-20-CS-22, §8a.12 CBR-04): from a row's bytes, which its open checked, or from those of a handle, which may be another field's (DECISIONS 784).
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
	//go:embed text/bin/switch_leave.txt
	binSwitchLeaveText string
	//go:embed text/bin/fill_rec.txt
	binFillRecText string
)

// fill is one view being filled from a value's bytes: its reader, whether a handle may name them, its class, its bit area, and what its functions carry when they store zeros in a row (CBR-13).
type fill struct {
	r      *reader
	handed bool
	class  class
	plan   *written
	plain  string
	w      writer
}

// take is the read of an item as get reads a row's, which one of a handle's bytes makes with their end.
func (f *fill) take(get string) string {
	if !f.handed {
		return get
	}
	return binTakes[get]
}

// ordinal is the read of an ordinal below n.
func (f *fill) ordinal(n int) string {
	if !f.handed {
		return cruntime.BinGetOrdinal
	}
	return fmt.Sprintf(cruntime.BinTakeOrdinalFormat, n)
}

// find calls a search of what was read into a value, which a row's bytes cannot fail and a handle's may.
func (f *fill) find(depth int, call string) {
	if f.handed {
		f.w.text(depth, f.r.checked(call))
		return
	}
	f.w.line(depth, voidFormat, call)
}

// skipBytes is the step over n bytes, "" for none.
func (f *fill) skipBytes(n int) string {
	switch {
	case n == 0:
		return ""
	case f.handed:
		return f.r.passed(countText(n))
	}
	return skipBytes(n)
}

// hand notes the classes a handle's bytes hold in a value of type t: those of its collections' elements, and the recursive ones, whose records a canon_rec names; its own rows are none.
func (r *reader) hand(t *ir.TypeRef) {
	var roots []*ir.TypeRef
	for _, part := range inner(t) {
		holdAny([]*ir.TypeRef{part}, func(t *ir.TypeRef) bool {
			switch {
			case r.recursive(t):
				roots = append(roots, t)
			case t.Kind == types.List || t.Kind == types.Map || t.Kind == types.Table:
				roots = append(roots, t.Elem)
			}
			return false
		})
	}
	holdAny(roots, func(t *ir.TypeRef) bool {
		if c := classOf(t); c != nil {
			r.handed[c] = true
		}
		return false
	})
}

// filler is the function filling the view of class t, written once: a class some handle gives is read with the end of its bytes, wherever it is.
func (r *reader) filler(t ir.Type) string {
	key := fnKey{word: binStemFill, of: t}
	if name, ok := r.made[key]; ok {
		return name
	}
	switch x := t.(type) {
	case *ir.Record:
		r.made[key] = r.fillClass(recordClass(x), r.g.plan(x).ViewName(x), r.handed[t])
	case *ir.Variant:
		r.made[key] = r.fillVariant(x)
	default:
		r.fail(binStemFill)
	}
	return r.made[key]
}

// fillClass writes the fill of a record's or a case's view: its presence bits, then each field and stored result.
func (r *reader) fillClass(c class, view string, handed bool) string {
	f := &fill{r: r, handed: handed, class: c, plan: writtenOf(c.fields, c.fns)}
	units := []string{f.has()}
	for _, s := range f.plan.order {
		if slotType(s).Kind != types.Never {
			units = append(units, f.slot(s))
		}
	}
	return f.cut(view, units)
}

// fillVariant writes the fill of a variant's view: its kind, then its case's view (CS-20).
func (r *reader) fillVariant(x *ir.Variant) string {
	pl, f := r.g.plan(x), &fill{r: r, handed: r.handed[x]}
	var cases strings.Builder
	for i, c := range x.Cases {
		var step string
		if r.g.pl.Viewless(c) {
			step = f.skipBytes(viewlessBytes(c.Fields, c.Methods))
		} else {
			fill := r.fillClass(caseClass(x, c), pl.ViewName(c), f.handed)
			step = fmt.Sprintf(binFillCallFormat, fill, cruntime.CParamOut+arrow+cruntime.CMemberAs+dot+pl.ViewCaseMember(c), r.pass(fill))
		}
		if step != "" {
			fmt.Fprintf(&cases, binFillCaseText, i, step)
		}
	}
	name, kind := r.name(binStemFill+underscore+x.QName()), f.ordinal(len(x.Cases))
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binFillVariantText, name, pl.ViewName(x), pl.KindName(x), cases.String(), r.levelled(name, kind+cases.String()), kind))
	return name
}

// skipBytes is the step over n checked bytes, "" for none.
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
		w.line(1, binHasSetFormat, cruntime.CMemberHas, i/bitsPerByte, hasByte(bits[i:min(i+bitsPerByte, len(bits))]))
	}
	return w.String()
}

// bitRun is bits of one byte of a bit area that move by one distance: the byte, the distance to the right, negative to the left, and their mask.
type bitRun struct{ from, right, mask int }

// text is the bits of r at the places they move to.
func (r bitRun) text() string {
	masked := fmt.Sprintf(binMaskedFormat, r.from, r.mask)
	switch {
	case r.right > 0:
		return fmt.Sprintf(binRightFormat, masked, r.right)
	case r.right < 0:
		return fmt.Sprintf(binLeftFormat, masked, -r.right)
	}
	return masked
}

// hasByte is the C expression of a byte of has_ (CS-21): its bit j is the area's bit bits[j], of at most eight. Each run of them that moves by one distance is one masked term.
func hasByte(bits []int) string {
	var runs []bitRun
	for to, b := range bits {
		r := bitRun{from: b / bitsPerByte, right: b%bitsPerByte - to, mask: 1 << (b % bitsPerByte)}
		if n := len(runs) - 1; n >= 0 && runs[n].from == r.from && runs[n].right == r.right {
			runs[n].mask |= r.mask
			continue
		}
		runs = append(runs, r)
	}
	terms := make([]string, len(runs))
	for i, r := range runs {
		terms[i] = r.text()
	}
	if len(terms) == 1 {
		return terms[0]
	}
	return paren(strings.Join(terms, binBitOr))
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
		(&sweep{r: f.r, w: &f.w, depth: depth, lv: lv}).loadMask(f.take(cruntime.BinGetUnsigned))
		return
	}
	if s.Field != nil && f.r.g.cutClass(f.class.qname, s.Field) {
		name := f.r.skipper(classOf(bare(&s.Field.Type)))
		f.w.textf(depth, binFillRecText, lv, f.r.checked(fmt.Sprintf(binSkipCallFormat, name, f.r.pass(name))))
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
		f.find(depth, fmt.Sprintf(binDefineCallFormat, f.r.use(binStemDefine), lv, f.r.definedIn(d), value))
	}
}

// loadBool is a byte that is not 0.
func loadBool(f *fill, depth int, lv string, _ *ir.TypeRef) {
	f.w.line(depth, assignFormat, lv, f.take(cruntime.BinGetBool))
}

// numberRead is the read of a signed or an unsigned number of a row.
func numberRead(signed bool) string {
	if signed {
		return cruntime.BinGetSigned
	}
	return cruntime.BinGetUnsigned
}

// loadInt is an integer or a Duration in its member's type.
func loadInt(f *fill, depth int, lv string, t *ir.TypeRef) {
	typ, signed := durationType, true
	if t.Kind == types.Int {
		typ, _ = numberCType(*t)
		signed = t.Signed || t.Bits == 0
	}
	f.w.line(depth, assignFormat, lv, fmt.Sprintf(castFormat, typ, f.take(numberRead(signed))))
}

// loadFloat is a Float's bytes, copied into its member.
func loadFloat(f *fill, depth int, lv string, t *ir.TypeRef) {
	f.w.line(depth, f.take(cruntime.BinGetFloatFormat), width(*t), lv)
}

// loadString is a String in place, in the caller's bytes.
func loadString(f *fill, depth int, lv string, _ *ir.TypeRef) {
	f.w.line(depth, assignFormat, lv, f.take(cruntime.BinGetStr))
}

// loadEnum is a member's value from its ordinal: a position, or a code under @codes.
func loadEnum(f *fill, depth int, lv string, t *ir.TypeRef) {
	en, _ := t.Named.(*ir.Enum)
	f.w.line(depth, assignFormat, lv, f.enum(en))
}

// enum is the value of en whose ordinal is read.
func (f *fill) enum(en *ir.Enum) string {
	if !f.handed || en == nil {
		return f.r.member(en, cruntime.BinGetUnsigned)
	}
	return f.r.member(en, f.ordinal(len(en.Members)))
}

// loadClass fills a nested view; a record without one has its bytes stepped over (DECISIONS 780 (1)).
func loadClass(f *fill, depth int, lv string, t *ir.TypeRef) {
	if rec, ok := t.Named.(*ir.Record); ok && f.r.g.pl.Viewless(rec) {
		if step := f.skipBytes(viewlessBytes(rec.Fields, rec.Methods)); step != "" {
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
		f.w.line(depth, assignFormat, lv, k.idOf(f.take(numberRead(k.set.Signed))))
	case k.rec != nil:
		f.find(depth, fmt.Sprintf(binFoundCallFormat, k.helper(cruntime.CFromWire), f.take(cruntime.BinGetStr), lv))
	default:
		f.load(depth, lv, "", &k.wire)
	}
}

// loadUnion is a literal union's string: its literal's, or its base's wire (CS-14).
func loadUnion(f *fill, depth int, lv string, t *ir.TypeRef) {
	k := f.r.g.keyOf(t.Elem)
	base := f.take(cruntime.BinGetStr)
	switch en, _ := k.wire.Named.(*ir.Enum); {
	case k.set != nil:
		base = fmt.Sprintf(callFormat, k.helper(cruntime.CToWire), k.idOf(f.take(numberRead(k.set.Signed))))
	case en != nil:
		base = f.r.enumWire(en, f.enum(en))
	}
	f.w.textf(depth, binFillUnionText, lv, base, f.r.literalAt(t), f.ordinal(len(t.Literals)+1))
}

// literalAt is the string literal union t's selector s names, 1 its first.
func (r *reader) literalAt(t *ir.TypeRef) string {
	return fmt.Sprintf(binLiteralAtFormat, r.use(binStemLiteral), r.literalsAt(t.Literals))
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
	f.w.textf(depth, binSwitchOpenText, f.ordinal(len(dep.ByMember)))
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
	f.w.lines(depth, f.r.others(dep, f.handed))
}

// others closes the switch over dep's tag: one that names no arm holding a value leaves the function where a handle may have given it.
func (r *reader) others(dep *ir.Dependent, handed bool) string {
	if handed && slices.ContainsFunc(dep.ByMember, func(b int) bool { return b < 0 }) {
		return fmt.Sprintf(binSwitchLeaveText, r.leaves())
	}
	return binSwitchAllText
}
