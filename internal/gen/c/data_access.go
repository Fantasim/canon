package cgen

import (
	_ "embed"
	"fmt"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The accessors that take a handle or a cursor (DECISIONS 784): whatever it holds, they read inside the container's file and end.
var (
	//go:embed text/bin/end.txt
	binEndText string
	//go:embed text/bin/begin_in.txt
	binBeginText string
	//go:embed text/bin/find_in.txt
	binFindInText string
	//go:embed text/bin/found.txt
	binFoundText string
	//go:embed text/bin/read_rec.txt
	binReadRecText string
	//go:embed text/bin/set_at.txt
	binSetAtText string
	//go:embed text/bin/next_union.txt
	binNextUnionText string
)

// run is a run of values written as a list's elements that a handle names: the parameter holding it, how far after its place the first one starts, the type of its values, and whether they are a mask of its members' codes.
type run struct {
	handle, from string
	t            *ir.TypeRef
	mask         bool
}

// place is the first byte of r, NULL when it lies outside the file.
func (r run) place() string { return placeIn(placeOf(r.handle), r.from) }

// placeIn is the byte from after the place p, NULL when it lies outside the file.
func placeIn(p, from string) string { return fmt.Sprintf(cruntime.BinPlaceFormat, p, from) }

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
			f.w.write(returned(f.mask(e, cruntime.CParamIndex)))
		case e.Kind == types.Bool:
			f.w.write(returned(fmt.Sprintf(cruntime.BinTakeBitFormat, cruntime.CParamIndex)))
		default:
			f.w.line(1, declFormat, typ, binLocalStem)
			f.load(1, binLocalStem, "", e)
			f.w.write(returned(binLocalStem))
		}
	})
	return x
}

// mask is the member whose code is the i-th bit set of the list's mask at p, codes ascending (CS-14); one that sets another bit, or no more than i, is no mask of this list and traps.
func (f *fill) mask(t *ir.TypeRef, i string) string {
	en, ok := t.Named.(*ir.Enum)
	if !ok || en.Codes == nil {
		f.r.fail(binStemFill)
		return ""
	}
	f.w.textf(1, binSetAtText, cruntime.BinTakeUnsigned, fmt.Sprintf(hexWordFormat, maskOf(en)), i)
	code := intType(width(*en.Codes), en.Codes.Signed)
	return fmt.Sprintf(binSetMemberFormat, f.r.g.plan(en).EnumName(en), code, i)
}

// at is the body of an accessor of value i of r: it traps past the count and on a handle outside the file (CBR-04), steps to the value, p at its first byte, and does what load writes; an optional one that is absent gives false, *out as zero.
func (w *dataWalk) at(r run, load func(f *fill)) string {
	f := &fill{r: w.d.r, handed: true}
	f.w.line(1, binHereFormat, r.place())
	f.w.line(1, binUnlostFormat, "i >= "+fmt.Sprintf(handleCountFormat, r.handle)+orText+binLost)
	switch e := bare(r.t); {
	case r.t.Kind == types.Optional:
		f.w.line(1, "if (!%s) {", fmt.Sprintf(cruntime.BinTakeBitFormat, cruntime.CParamIndex))
		f.absentOut(e)
		f.w.lines(1, returned(falseText))
		f.w.text(1, blockClose)
		if f.r.skip(1, e) != "" {
			f.w.line(1, assignFormat, cruntime.CParamIndex, f.r.present("p", cruntime.CParamIndex))
			f.r.skipSet(&f.w, 1, fmt.Sprintf(handleCountFormat, r.handle))
			f.r.skipEach(&f.w, 1, e, cruntime.CParamIndex)
		}
	case r.mask || e.Kind == types.Bool:
	default:
		f.r.skipEach(&f.w, 1, e, cruntime.CParamIndex)
	}
	load(f)
	return w.inFile(f.w.String())
}

// absentOut writes *out as an absent value of type t's: every one of a dependent's At<Branch>, whose *out is its arm's, writes its own.
func (f *fill) absentOut(t *ir.TypeRef) {
	if c := classOf(t); c != nil && f.r.g.pl.Viewless(c) {
		return
	}
	f.r.zero(&f.w, nestedDepth, outValue, t)
}

// inFile declares b and end, the file's first byte and the end of its last, before a body that names them.
func (w *dataWalk) inFile(body string) string {
	var decls writer
	if _, names := usedIn(body, binFileParameter); names != "" {
		decls.line(1, "const uint8_t *const b = v->b_;")
	}
	if _, names := usedIn(body, binEndParameter); names != "" {
		decls.line(1, "const uint8_t *const end = %s(v);", w.end())
	}
	return decls.String() + once(body)
}

// end is the function giving the end of the file the container reads, written once.
func (w *dataWalk) end() string {
	key := fnKey{word: binEndVar, of: w.d.v}
	if name, ok := w.d.r.made[key]; ok {
		return name
	}
	name := w.d.r.name(binEndVar + underscore + w.d.root)
	w.d.r.made[key] = name
	ends := "canon_bin_directory(v->b_), 1u"
	if w.d.container() {
		ends = "v->dir_, v->rows_"
	}
	w.d.r.fns.blank()
	w.d.r.fns.write(fmt.Sprintf(binEndText, name, w.d.typ, ends))
	return name
}

// find writes a map's, a keyed list's or a table field's Find: the keys in file order, each read and compared, *out the count and false for none (CS-14), and for a handle whose bytes hold no such keys (DECISIONS 784).
func (w *dataWalk) find(s *sequence) {
	key, keys := s.t.Key, s.keys()
	switch {
	case s.t.Kind == types.Table:
		key = &ir.TypeRef{Kind: types.String}
	case s.t.KeyedBy != nil:
		key, keys = &keyField(s.t).Type, s.values()
	}
	typ, guard, want := w.d.param(key)
	if key.Kind == types.LitUnion {
		want = cruntime.CParamKey
	}
	var body writer
	w.d.r.apart(binLeaveFalse, func() {
		if s.t.KeyedBy != nil {
			w.toKey(&body, s.t)
		}
		body.textf(nestedDepth, binFoundText, w.sameKey(&body, key))
		if s.t.KeyedBy != nil {
			body.text(nestedDepth, "p = first;")
			body.write(w.d.r.skip(nestedDepth, s.t.Elem))
		}
	})
	text := fmt.Sprintf(binFindInText, s.param(), guard, keys.place(), wantType(w.d.r.g.keyOf(key).wire), want, body.String())
	w.d.add(word{
		ret: boolType, name: w.d.r.g.pl.Accessor(s.q, cruntime.CFind), params: fmt.Sprintf(collFindParams, w.params(s), typ),
		args: selfName + argSep + s.param() + ", key, out", body: w.inFile(text),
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
	body.lines(1, w.d.r.passArea(areaBytes(plan.Plan), steps.String())+steps.String())
}

// wantType is the C type a key is compared in, by what the file writes of it.
func wantType(wire ir.TypeRef) string {
	if wire.Kind == types.String || wire.Kind == types.LitUnion {
		return strType
	}
	return durationType
}

// sameKey reads the key of type t at p and is the test that it is the one wanted: a String or a literal union's wire text by its bytes, any other as the number the file writes (DECISIONS 782 (3)).
func (w *dataWalk) sameKey(body *writer, t *ir.TypeRef) string {
	r, wire := w.d.r, w.d.r.g.keyOf(t).wire
	switch wire.Kind {
	case types.LitUnion:
		body.line(nestedDepth, declFormat, strType, binLocalStem)
		body.textf(nestedDepth, binNextUnionText, r.checked(fmt.Sprintf(cruntime.BinNextOrdinalFormat, len(wire.Literals)+1, binSelectorVar)), r.literalAt(&wire), r.nextBase(wire.Elem))
		return wantedText(binLocalStem)
	case types.String:
		body.line(nestedDepth, declFormat, strType, binLocalStem)
		body.text(nestedDepth, r.checked(fmt.Sprintf(cruntime.BinNextFormat, cruntime.BinNextStr, binLocalStem)))
		return wantedText(binLocalStem)
	default:
		return wantedNumber(r.nextNumber(body, binLocalStem, wire.Kind == types.Int && (wire.Signed || wire.Bits == 0)))
	}
}

// nextNumber reads a number into x and gives it as an int64_t.
func (r *reader) nextNumber(w *writer, x string, signed bool) string {
	typ, next, read := durationType, cruntime.BinNextSvarint, x
	if !signed {
		typ, next, read = uint64Type, cruntime.BinNextUvarint, fmt.Sprintf(castFormat, durationType, x)
	}
	w.line(nestedDepth, declFormat, typ, x)
	w.text(nestedDepth, r.checked(fmt.Sprintf(cruntime.BinNextFormat, next, x)))
	return read
}

// nextBase reads the base of a literal union of type t into its string x: a code or an ordinal no member has is refused before it is turned into its key.
func (r *reader) nextBase(t *ir.TypeRef) string {
	k := r.g.keyOf(t)
	var body writer
	switch en, _ := k.wire.Named.(*ir.Enum); {
	case k.set != nil:
		code := r.nextNumber(&body, keyVar, k.set.Signed)
		body.text(nestedDepth, r.checked(fmt.Sprintf(callFormat, r.held(k), code)))
		body.line(nestedDepth, assignFormat, binLocalStem, fmt.Sprintf(callFormat, k.helper(cruntime.CToWire), k.idOf(keyVar)))
	case en != nil:
		body.line(nestedDepth, declFormat, countType, keyVar)
		body.text(nestedDepth, r.checked(fmt.Sprintf(cruntime.BinNextOrdinalFormat, len(en.Members), keyVar)))
		body.line(nestedDepth, assignFormat, binLocalStem, r.enumWire(en, r.member(en, keyVar)))
	default:
		body.text(nestedDepth, r.checked(fmt.Sprintf(cruntime.BinNextFormat, cruntime.BinNextStr, binLocalStem)))
	}
	return body.String()
}

// wantedText and wantedNumber are the tests that x is the key wanted.
func wantedText(x string) string { return "canon_str_eq(" + x + ", want)" }

func wantedNumber(x string) string { return x + " == want" }

// cursor writes Begin and Next, which gives the elements, or a map's pairs, in order (CS-14).
func (w *dataWalk) cursor(s *sequence) {
	pl, h, vals := w.d.r.g.pl, s.param(), s.values()
	first, second, lost, values, bits := vals, "", binLost, nullText, zeroRow
	if vals.t.Kind == types.Bool {
		bits = "(uint32_t)(p - v->b_)" // a set is stepped through by its place in the file
	}
	if s.isMap() {
		first, second, lost, values = s.keys(), fmt.Sprintf("    const uint8_t *const q = %s;\n", vals.place()), binLost+orText+"q == NULL", "q"
		if vals.t.Kind == types.Bool {
			values, bits = nullText, "(uint32_t)(q - v->b_)"
		}
	}
	w.d.add(word{
		ret: voidType, name: pl.Accessor(s.q, cruntime.CBegin), params: fmt.Sprintf(cursorParams, w.params(s)), args: selfName + argSep + h + ", cur",
		body: w.inFile(fmt.Sprintf(binBeginText, h, first.place(), second, lost, values, bits)),
	}, "")
	f := &fill{r: w.d.r, handed: true}
	f.w.line(1, binHereFormat, placeIn(binCursorPlace, zeroRow))
	f.w.line(1, binUnlostFormat, binLost)
	f.w.text(1, "if (cur->i_ >= cur->n_) return false;")
	x := word{ret: boolType, name: pl.Accessor(s.q, cruntime.CNext), args: "v, cur, out"}
	if s.isMap() {
		x.params, x.args = fmt.Sprintf(nextPairParams, w.d.typ, w.typeOf(s.t.Key), w.typeOf(vals.t)), "v, cur, key, value"
		f.step(binCursorPlace, "(*key)", run{t: s.t.Key})
		if vals.t.Kind != types.Bool {
			f.goTo(binCursorValues, zeroRow)
		}
		f.step(binCursorValues, "(*value)", vals)
	} else {
		x.params = fmt.Sprintf(nextParams, w.d.typ, w.typeOf(vals.t))
		f.step(binCursorPlace, outValue, vals)
	}
	f.w.text(1, "++cur->i_;")
	f.w.write(returned(trueText))
	x.body = w.inFile(f.w.String())
	w.d.add(x, "")
}

// goTo moves p to the byte from after place at, a trap where that lies outside the file.
func (f *fill) goTo(at, from string) {
	f.w.line(1, assignFormat, "p", placeIn(at, from))
	f.w.line(1, binUnlostFormat, binLost)
}

// step reads the cursor's value of r at p into lv, and moves the place at past what it reads; a Bool's is a bit of the set the cursor's offset names.
func (f *fill) step(at, lv string, r run) {
	switch {
	case r.t.Kind == types.Bool:
		f.goTo("v->b_", "cur->at_")
		f.w.line(1, assignFormat, lv, fmt.Sprintf(cruntime.BinTakeBitFormat, cursorIndex))
	case r.mask:
		member := f.mask(r.t, cursorIndex)
		f.w.line(1, assignFormat, lv, member)
	default:
		f.load(1, lv, "", r.t)
		f.w.line(1, assignFormat, at, "p")
	}
}
