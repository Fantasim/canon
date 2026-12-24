package cgen

import (
	"fmt"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// run is a run of values written as a list's elements that a handle names: the parameter holding it, the place of its first byte, the type of its values, and whether they are a mask of its members' codes.
type run struct {
	handle, from string
	t            *ir.TypeRef
	mask         bool
}

// value is accessor x of value i of r: the value itself; a record's or a variant's view into *out; an optional one through a bool, *out as an absent field's when there is none, and no out for a record that holds nothing (CS-14, DECISIONS 780 (2)).
func (w *dataWalk) value(x word, r run) word {
	e := bare(r.t)
	class, optional := classOf(e), r.t.Kind == types.Optional
	bareValue := class != nil && w.d.r.g.pl.Viewless(class)
	typ := ""
	if !bareValue {
		typ = w.typeOf(e)
	}
	if (class != nil || optional) && !bareValue {
		x.params, x.args = fmt.Sprintf(outParam, x.params, typ), x.args+argSep+cruntime.CParamOut
	}
	switch {
	case optional:
		x.ret = boolType
	case class != nil:
		x.ret = voidType
	default:
		x.ret = typ
	}
	x.body = w.at(r, func(f *fill) {
		switch {
		case optional && bareValue:
			f.w.write(returned(trueText))
		case optional:
			f.load(1, outValue, "", e)
			f.w.write(returned(trueText))
		case class != nil:
			f.load(1, outValue, "", e)
		case r.mask:
			f.mask(e)
		case e.Kind == types.Bool:
			f.w.write(returned("canon_bin_bit(p, i)"))
		default:
			f.w.line(1, declFormat, typ, binLocalStem)
			f.load(1, binLocalStem, "", e)
			f.w.write(returned(binLocalStem))
		}
	})
	return x
}

// mask gives the member whose code is the i-th bit set of a list's mask, codes ascending (CS-14).
func (f *fill) mask(t *ir.TypeRef) {
	en, ok := t.Named.(*ir.Enum)
	if !ok || en.Codes == nil {
		f.r.fail(binStemFill)
		return
	}
	code := intType(width(*en.Codes), en.Codes.Signed)
	f.w.write(fmt.Sprintf(maskAtText, f.r.g.plan(en).EnumName(en), code, binGetUnsigned, cruntime.CParamIndex))
}

// at is the body of an accessor of value i of r: it traps past the count and on a handle outside the file (CBR-04), steps to the value, p at its first byte, and does what load writes; an optional one that is absent gives false, *out as zero.
func (w *dataWalk) at(r run, load func(f *fill)) string {
	f := &fill{r: w.d.r}
	f.w.line(1, "if (i >= %[1]s.n_ || !%[2]s(v, %[1]s.p_, 1u)) CANON_C_TRAP();", r.handle, w.within())
	f.w.line(1, binHereFormat, r.from)
	switch e := bare(r.t); {
	case r.t.Kind == types.Optional:
		f.w.text(1, "if (!canon_bin_bit(p, i)) {")
		f.absentOut(e)
		f.w.lines(1, returned(falseText))
		f.w.text(1, blockClose)
		if f.r.skip(1, e) != "" {
			f.w.line(1, assignFormat, cruntime.CParamIndex, f.r.present("p", cruntime.CParamIndex))
			f.w.line(1, binSkipSetFormat, fmt.Sprintf(handleCountFormat, r.handle))
			f.r.skipEach(&f.w, 1, e, cruntime.CParamIndex)
		}
	case r.mask || e.Kind == types.Bool:
	default:
		f.r.skipEach(&f.w, 1, e, cruntime.CParamIndex)
	}
	load(f)
	return withFile(f.w.String())
}

// absentOut writes *out as an absent value of type t's: every one of a dependent's At<Branch>, whose *out is its arm's, writes its own.
func (f *fill) absentOut(t *ir.TypeRef) {
	if c := classOf(t); c != nil && f.r.g.pl.Viewless(c) {
		return
	}
	f.r.zero(&f.w, nestedDepth, outValue, t)
}

// withFile declares b, the file's first byte, before a body that names it.
func withFile(body string) string {
	if _, names := usedIn(body, binFileParameter); names == "" {
		return body
	}
	return "    const uint8_t *const b = v->b_;\n" + body
}

// within is the function reporting that bytes lie in the file the container reads, written once: the one an element starts with, all of a canon_rec's, none for a collection of no element, whose place may be the file's end.
func (w *dataWalk) within() string {
	key := fnKey{word: "within", of: w.d.v}
	if name, ok := w.d.r.made[key]; ok {
		return name
	}
	name := w.d.r.name("within_" + w.d.root)
	w.d.r.made[key] = name
	ends := "canon_bin_directory(v->b_), 1u"
	if w.d.container() {
		ends = "v->dir_, v->rows_"
	}
	w.d.r.fns.blank()
	w.d.r.fns.write(fmt.Sprintf(binWithinText, name, w.d.typ, ends))
	return name
}

// find writes a map's, a keyed list's or a table field's Find: the keys in file order, each read and compared, *out the count and false for none (CS-14).
func (w *dataWalk) find(s *sequence) {
	var body writer
	key, from, depth := s.t.Key, s.keys().from, nestedDepth
	switch {
	case s.t.Kind == types.Table:
		key = &ir.TypeRef{Kind: types.String}
	case s.t.KeyedBy != nil:
		key, from = &keyField(s.t).Type, s.values().from
		w.toKey(&body, s.t)
	}
	typ, guard, want := w.d.param(key)
	same, wanted := w.sameKey(&body, key), wantType(w.d.r.g.keyOf(key).wire)
	if key.Kind == types.LitUnion {
		want = cruntime.CParamKey
	}
	body.textf(depth, binFoundText, same)
	if s.t.KeyedBy != nil {
		body.text(depth, "p = first;")
		body.write(w.d.r.skip(depth, s.t.Elem))
	}
	w.d.add(word{
		ret: boolType, name: w.d.r.g.pl.Accessor(s.q, cruntime.CFind), params: fmt.Sprintf(collFindParams, w.params(s), typ),
		args: selfName + argSep + s.param() + ", key, out", body: fmt.Sprintf(binFindInText, s.param(), guard, w.within(), wanted, want, from, body.String()),
	}, "")
}

// toKey steps from an element of keyed list t to its key.
func (w *dataWalk) toKey(body *writer, t *ir.TypeRef) {
	rec, _ := t.Elem.Named.(*ir.Record)
	plan := writtenOf(rec.Fields, rec.Methods)
	var steps writer
	at := 0
	for plan.order[at].Field != keyField(t) {
		at++
	}
	w.d.r.skipSlots(&steps, plan, at)
	body.text(nestedDepth, "const uint8_t *const first = p;")
	body.lines(1, fillArea(areaBytes(plan.Plan), steps.String())+steps.String())
}

// wantType is the C type a key is compared in, by what the file writes of it.
func wantType(wire ir.TypeRef) string {
	if wire.Kind == types.String || wire.Kind == types.LitUnion {
		return strType
	}
	return durationType
}

// sameKey is the test that the key of type t at p, read there, is the one wanted: a String or a literal union's wire text by its bytes, any other as the number the file writes (DECISIONS 782 (3)).
func (w *dataWalk) sameKey(body *writer, t *ir.TypeRef) string {
	switch wire := w.d.r.g.keyOf(t).wire; {
	case wire.Kind == types.LitUnion:
		f := &fill{r: w.d.r}
		f.w.line(nestedDepth, declFormat, strType, binLocalStem)
		f.load(nestedDepth, binLocalStem, "", &wire)
		body.write(f.w.String())
		return wantedText(binLocalStem)
	case wire.Kind == types.String:
		return wantedText(binGetStr)
	case wire.Kind == types.Int && (wire.Signed || wire.Bits == 0):
		return wantedNumber(binGetSigned)
	}
	return wantedNumber(fmt.Sprintf(castFormat, durationType, binGetUnsigned))
}

// wantedText and wantedNumber are the tests that x is the key wanted.
func wantedText(x string) string { return "canon_str_eq(" + x + ", want)" }

func wantedNumber(x string) string { return x + " == want" }

// cursor writes Begin and Next, which gives the elements, or a map's pairs, in order (CS-14).
func (w *dataWalk) cursor(s *sequence) {
	pl, h, vals := w.d.r.g.pl, s.param(), s.values()
	from, values, bits := vals.from, nullText, zeroRow
	if s.isMap() {
		from, values = s.keys().from, vals.from
	}
	if vals.t.Kind == types.Bool {
		bits = fmt.Sprintf("(uint32_t)(%s - v->b_)", vals.from) // a set is stepped through by its place in the file
		if s.isMap() {
			values = nullText
			bits = fmt.Sprintf("(uint32_t)(%[1]s.p_ - v->b_) + %[1]s.at_", h)
		}
	}
	w.d.add(word{
		ret: voidType, name: pl.Accessor(s.q, cruntime.CBegin), params: fmt.Sprintf(cursorParams, w.params(s)), args: selfName + argSep + h + ", cur",
		body: fmt.Sprintf(binBeginText, w.within(), h, from, values, bits),
	}, "")
	f := &fill{r: w.d.r}
	f.w.line(1, "if (!%s(v, cur->p_, cur->i_ < cur->n_ ? 1u : 0u)) CANON_C_TRAP();", w.within())
	f.w.text(1, "if (cur->i_ >= cur->n_) return false;")
	x, place := word{ret: boolType, name: pl.Accessor(s.q, cruntime.CNext), args: "v, cur, out"}, "cur->p_"
	if s.isMap() {
		x.params, x.args = fmt.Sprintf(nextPairParams, w.d.typ, w.typeOf(s.t.Key), w.typeOf(vals.t)), "v, cur, key, value"
		f.step(place, "(*key)", run{t: s.t.Key})
		f.step("cur->q_", "(*value)", vals)
	} else {
		x.params = fmt.Sprintf(nextParams, w.d.typ, w.typeOf(vals.t))
		f.step(place, outValue, vals)
	}
	f.w.text(1, "++cur->i_;")
	f.w.write(returned(trueText))
	x.body = withFile(f.w.String())
	w.d.add(x, "")
}

// step reads the cursor's value of r at place at into lv, and moves it past what it reads.
func (f *fill) step(at, lv string, r run) {
	switch {
	case r.t.Kind == types.Bool:
		f.w.line(1, assignFormat, lv, "canon_bin_bit(v->b_ + cur->at_, cur->i_)")
	case r.mask:
		en, _ := r.t.Named.(*ir.Enum)
		f.w.line(1, binHereFormat, at)
		f.w.line(1, "%s = (%s)(UINT64_C(1) << canon_c_select64(%s, cur->i_));", lv, f.r.g.plan(en).EnumName(en), binGetUnsigned)
	default:
		f.w.text(1, blockOpen)
		f.w.line(nestedDepth, binHereFormat, at)
		f.load(nestedDepth, lv, "", r.t)
		f.w.line(nestedDepth, assignFormat, at, "p")
		f.w.text(1, blockClose)
	}
}
