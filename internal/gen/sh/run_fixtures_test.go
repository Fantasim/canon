package shgen_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"unicode/utf8"

	shgen "github.com/fantasim/canonlang/internal/gen/sh"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// recordsPkg is every record shape of SH-08 with a none at each level (SH-10): a none leaf, a none record, a none inside a present optional record, an input field left out, a record that writes nothing.
func recordsPkg() *ir.Package {
	z := newRecord("Z", fld("flag", optOf(tBool)), fld("level", tInt))
	deep := newRecord("Deep", fld("x", tInt), fld("maxHp", optOf(tInt)).at("nMaxHp"), fld("z", optOf(z.typ())))
	style := newRecord("Style", fld("bold", tBool), fld("size", optOf(tFloat)))
	c := newRecord("Cfg", fld("title", tString), fld("secret", tString).in(), fld("style", style.typ()), fld("deep", optOf(deep.typ())), fld("note", optOf(tString)))
	hidden := newRecord("Hidden", fld("token", tString).in())
	return pkg("a", nil,
		let("full", c.typ(), c.rec(str("T"), nil, style.rec(boolean(true), flt(1.5, tFloat)), deep.rec(num(1), num(2), z.rec(boolean(false), num(3))), str("n"))),
		let("half", c.typ(), c.rec(str("it's"), nil, style.rec(boolean(false), none()), deep.rec(num(-1), none(), none()), none())),
		let("bare", c.typ(), c.rec(str(""), nil, style.rec(boolean(false), none()), none(), none())),
		let("zedOnly", c.typ(), c.rec(str("z"), nil, style.rec(boolean(true), none()), deep.rec(num(0), none(), z.rec(none(), num(9))), none())),
		let("hidden", hidden.typ(), hidden.rec(nil)))
}

// scalarListsPkg is a list of every scalar form (SH-09, SH-11): sparse, all none, empty, and a list of enum members and refs.
func scalarListsPkg() *ir.Package {
	color := newEnum("Color", "red=crimson", "blue")
	flags, floats, waits := listOf(tBool), listOf(tFloat), listOf(tDuration)
	colors, refs, texts := listOf(color.typ()), listOf(refType("items")), listOf(optOf(tString))
	allNone, empty, nums := listOf(optOf(tInt)), listOf(tInt), listOf(tInt)
	return pkg("a", nil,
		let("flags", flags, list(flags, boolean(true), boolean(false))),
		let("floats", floats, list(floats, flt(0.1, tFloat), flt(1e21, tFloat), flt(5e-324, tFloat), flt(negZero(), tFloat))),
		let("waits", waits, list(waits, dur(0), dur(90000))),
		let("colors", colors, list(colors, color.m("red"), color.m("blue"))),
		let("refs", refs, list(refs, ref("sword"), refInt(7))),
		let("texts", texts, list(texts, none(), str("x"), none(), str("it's"), none())),
		let("allNone", allNone, list(allNone, none(), none())),
		let("empty", empty, list(empty)),
		let("nums", nums, list(nums, num(-5), num(0), num(7))))
}

// renamed is the first let of p under name.
func renamed(p *ir.Package, name string) *ir.Value {
	v := p.Values[0]
	v.Name = name
	return v
}

// recordListsPkg is lists of records (SH-11): none leaves, none record elements, a keyed list with a string key, an empty one, and ADR-0029 §4.2's worked case in its three states.
func recordListsPkg() *ir.Package {
	row := newRecord("Row", fld("a", tInt), fld("b", optOf(tString)), fld("flag", tBool))
	item := newRecord("Item", fld("id", tString), fld("label", optOf(tString)))
	rows, maybe := listOf(row.typ()), listOf(optOf(row.typ()))
	items, noItems := keyedListOf(item, "id"), keyedListOf(item, "id")
	cfgNone := cfg(func(recDef, recDef) value.Value { return none() })
	cfgEmpty := cfg(func(host, _ recDef) value.Value { return list(listOf(host.typ())) })
	cfgFull := cfg(func(host, tls recDef) value.Value {
		return list(listOf(host.typ()), host.rec(str("a"), none()), host.rec(str("b"), tls.rec(str("c"))))
	})
	return pkg("a", nil,
		let("rows", rows, list(rows, row.rec(num(1), none(), boolean(true)), row.rec(num(2), str("x"), boolean(false)))),
		let("maybe", maybe, list(maybe, none(), row.rec(num(3), str("y"), boolean(true)), none())),
		let("items", items, list(items, item.entry(skey("s"), false, str("s"), none()), item.entry(skey("it's"), false, str("it's"), str("L")))),
		let("noItems", noItems, list(noItems)),
		renamed(cfgNone, "cfgNone"), renamed(cfgEmpty, "cfgEmpty"), renamed(cfgFull, "cfgFull"))
}

// mapsPkg is maps of every key type and record values (SH-11): a record value with a none leaf, an Int key, an enum key, a Float32 value, an empty one.
func mapsPkg() *ir.Package {
	color := newEnum("Color", "red=crimson", "blue")
	rec := newRecord("Rec", fld("a", tInt), fld("b", optOf(tString)))
	byName, byNum, byColor := mapOf(tString, rec.typ()), mapOf(tInt, rec.typ()), mapOf(color.typ(), tDuration)
	singles, empty := mapOf(tString, tFloat32), mapOf(tString, rec.typ())
	return pkg("a", nil,
		let("byName", byName, mapv(byName, str("z"), rec.rec(num(1), none()), str("a b"), rec.rec(num(2), str("x")))),
		let("byNum", byNum, mapv(byNum, num(-3), rec.rec(num(1), str("neg")), num(10), rec.rec(num(2), none()))),
		let("byColor", byColor, mapv(byColor, color.m("blue"), dur(5), color.m("red"), dur(6))),
		let("singles", singles, mapv(singles, str("p"), flt(float64(float32(0.1)), tFloat32))),
		let("empty", empty, mapv(empty)))
}

// tablesPkg is tables (SH-11, SH-12): retired entries, a none leaf, a none nested record, an Int key, all entries retired, no entry, no retired entry.
func tablesPkg() *ir.Package {
	color := newEnum("Color", "red=crimson", "blue")
	style := newRecord("Style", fld("bold", tBool))
	row := newRecord("Row", fld("label", tString), fld("rank", optOf(tInt)), fld("style", optOf(style.typ())), fld("color", color.typ()))
	tt := tableOf(row)
	e := func(key value.Key, retired bool, label string, rank, st value.Value) *value.Record {
		return row.entry(key, retired, str(label), rank, st, color.m("red"))
	}
	return pkg("a", nil,
		let("rows", tt, table(tt, e(skey("open"), false, "Open", num(1), style.rec(boolean(true))), e(skey("stale"), true, "Stale", none(), none()),
			e(skey("it's"), false, "It's", num(3), none()))),
		let("byId", tt, table(tt, e(value.Key{I: 7, IsInt: true}, true, "Seven", none(), none()), e(value.Key{I: -2, IsInt: true}, true, "Minus", num(1), none()))),
		let("none", tt, table(tt)),
		let("plain", tt, table(tt, e(skey("only"), false, "Only", none(), style.rec(boolean(false))))))
}

// constsPkg is consts of every scalar form beside a let (SH-04: consts then lets; emit json writes no const).
func constsPkg() *ir.Package {
	color := newEnum("Color", "red=crimson", "blue")
	consts := []*ir.Const{
		constant("JWT_CLOCK_SKEW", tDuration, dur(30000)), constant("BEARER_PREFIX", tString, str("Bearer ")),
		constant("maxRetries", tInt, num(5)), constant("strictMode", tBool, boolean(true)), constant("ratio", tFloat, flt(0.25, tFloat)),
		constant("defaultColor", color.typ(), color.m("red")), constant("maybe", optOf(tInt), none()),
	}
	return pkg("a", consts, let("late", tString, str("$late")))
}

// constsCollectionsPkg is consts of a list, a record and a map (SH-04, SH-11) beside a let.
func constsCollectionsPkg() *ir.Package {
	limits := newRecord("Limits", fld("cpu", tInt), fld("mem", optOf(tInt)))
	langs, byCode := listOf(tString), mapOf(tString, tInt)
	consts := []*ir.Const{
		constant("LANGS", langs, list(langs, str("en"), str("fr"))), constant("LIMITS", limits.typ(), limits.rec(num(2), none())),
		constant("CODES", byCode, mapv(byCode, str("ok"), num(200))),
	}
	return pkg("a", consts, let("count", tInt, num(3)))
}

// Hostile text (ADR-0029 §5.2, P1's fuzzq): how a string is drawn.
const (
	seedStream  = 1
	maxFragment = 8
	longOneIn   = 40
	longShort   = 1 << 10
	longLong    = 1 << 16
	longHuge    = 1 << 20
	maxRunes    = 32
	maxRune     = 0x10FFFF
	surrogateLo = 0xD800
	surrogateHi = 0xDFFF
	keyTries    = 1000
	fallbackPad = "x"
	maxFragLen  = 256
	letFmt      = "s%03d"
	memberFmt   = "m%d=%s"
)

// pool draws hostile strings from a seeded generator: the same seed, the same strings, on every run.
type pool struct {
	rng   *rand.Rand
	dir   string
	seen  map[string]bool
	frags []string
}

func newPool(seed uint64, dir string) *pool {
	p := &pool{rng: rand.New(rand.NewPCG(seed, seedStream)), dir: dir, seen: map[string]bool{}}
	p.frags = p.fragments()
	return p
}

// fragments is P1's pool, quote_test.go's, with the sentinel directory in place, the pieces too long to be fragments and the empty string left out (a long run is draw's), and every C0 control but U+0000 in a fragment of its own.
func (p *pool) fragments() []string {
	var out []string
	for _, f := range shgen.Hostile() {
		if f != "" && len(f) <= maxFragLen && utf8.ValidString(f) {
			out = append(out, strings.ReplaceAll(f, shgen.SentinelMark, p.dir))
		}
	}
	for c := byte(1); c < ' '; c++ {
		out = append(out, string([]byte{'a', c, 'b'}))
	}
	return out
}

// draw is one string: one in longOneIn a long run of a fragment, one in longOneIn random code points, else 1 to maxFragment fragments joined.
func (p *pool) draw() string {
	frags := p.frags
	switch p.rng.IntN(longOneIn) {
	case 0:
		f := frags[p.rng.IntN(len(frags))]
		return strings.Repeat(f, [...]int{longShort, longLong}[p.rng.IntN(2)]/len(f))
	case 1:
		var b strings.Builder
		for range 1 + p.rng.IntN(maxRunes) {
			r := rune(1 + p.rng.IntN(maxRune))
			if r >= surrogateLo && r <= surrogateHi || !utf8.ValidRune(r) {
				r = '?'
			}
			b.WriteRune(r)
		}
		return b.String()
	}
	var b strings.Builder
	for range 1 + p.rng.IntN(maxFragment) {
		b.WriteString(frags[p.rng.IntN(len(frags))])
	}
	return b.String()
}

// key is a string no earlier key was and that is not empty (SH-25: an empty key is refused).
func (p *pool) key() string {
	for range keyTries {
		if k := p.draw(); k != "" && !p.seen[k] {
			p.seen[k] = true
			return k
		}
	}
	k := fmt.Sprint(len(p.seen))
	for p.seen[k] {
		k += fallbackPad
	}
	p.seen[k] = true
	return k
}

// hostileEnum is an enum whose wire values are hostile strings (a member's wire is written as a string and as a map's key).
func (p *pool) hostileEnum() enumDef {
	members := make([]string, 3)
	for i := range members {
		members[i] = fmt.Sprintf(memberFmt, i, p.key())
	}
	return newEnum("Hostile", members...)
}

// hostileScalarsPkg is a let per fragment and per drawn string, a record, an enum and a ref of hostile text: no collection, so POSIX sh (SH-21). The huge string is in the first batch only.
func hostileScalarsPkg(p *pool, drawn int, huge bool) *ir.Package {
	var lets []*ir.Value
	texts := append(slices.Clone(p.frags), "", "'", "''")
	for range drawn {
		texts = append(texts, p.draw())
	}
	if huge {
		texts = append(texts, strings.Repeat("ab'", longHuge/len("ab'")))
	}
	for i, s := range texts {
		lets = append(lets, let(fmt.Sprintf(letFmt, i), tString, str(s)))
	}
	box := newRecord("Box", fld("a", tString), fld("b", optOf(tString)), fld("c", tString))
	en := p.hostileEnum()
	lets = append(lets,
		let("box", box.typ(), box.rec(str(p.draw()), none(), str(p.draw()))),
		let("boxFull", box.typ(), box.rec(str(p.draw()), str(p.draw()), str(p.draw()))),
		let("member", en.typ(), en.m("m1")), let("target", refType("items"), ref(p.draw())))
	return pkg("a", nil, lets...)
}

// hostileCollectionsPkg is every collection of SH-11 filled with hostile keys and values, none leaves and retired entries among them (bash only).
func hostileCollectionsPkg(p *pool, n int) *ir.Package {
	en := p.hostileEnum()
	row := newRecord("Row", fld("label", tString), fld("note", optOf(tString)))
	item := newRecord("Item", fld("id", tString), fld("label", tString))
	strs, opts, byKey, byEnum := listOf(tString), listOf(optOf(tString)), mapOf(tString, tString), mapOf(en.typ(), tBool)
	byRow, tt, items, recs := mapOf(tString, row.typ()), tableOf(row), keyedListOf(item, "id"), listOf(row.typ())
	sv, ov, kv, rv := list(strs), list(opts), mapv(byKey), mapv(byRow)
	tv, iv, lv := table(tt), list(items), list(recs)
	optional := func(i int) value.Value {
		if i%3 == 0 {
			return none()
		}
		return str(p.draw())
	}
	for i := range n {
		sv.Elems = append(sv.Elems, str(p.draw()))
		ov.Elems = append(ov.Elems, optional(i))
		kv.Keys, kv.Vals = append(kv.Keys, str(p.key())), append(kv.Vals, str(p.draw()))
		rv.Keys, rv.Vals = append(rv.Keys, str(p.key())), append(rv.Vals, row.rec(str(p.draw()), optional(i)))
		tv.Entries = append(tv.Entries, row.entry(skey(p.key()), i%5 == 0, str(p.draw()), optional(i)))
		k := p.key()
		iv.Elems = append(iv.Elems, item.entry(skey(k), false, str(k), str(p.draw())))
		lv.Elems = append(lv.Elems, row.rec(str(p.draw()), optional(i)))
	}
	return pkg("a", nil, let("strs", strs, sv), let("opts", opts, ov), let("byKey", byKey, kv),
		let("byEnum", byEnum, mapv(byEnum, en.m("m2"), boolean(true), en.m("m0"), boolean(false))),
		let("byRow", byRow, rv), let("rows", tt, tv), let("items", items, iv), let("recs", recs, lv))
}

// baitPkg is two strings an unescaped single quote reads as other bytes or a command: the mutant of ADR-0029 §5.3 must fail on them.
func baitPkg(dir string) *ir.Package {
	return pkg("a", nil, let("quoted", tString, str("a'b'c")), let("injected", tString, str("'; : > "+dir+"/h; X='")))
}

// depMapOf is `{e in coll: val}`, keyed by refs of type key into coll (SH-11, TYPES.md §11.5).
func depMapOf(coll *types.Collection, key, val ftype) ftype {
	k := key.ir
	return ftype{&types.DepMapType{Binder: "e", Coll: coll, Value: val.t}, ir.TypeRef{Kind: types.DepMap, Key: &k, Elem: &val.ir}}
}

// depMapPkg is dependent maps (SH-11's {e in t: D(e)} and {e in t: R(e)} rows) keyed by refs into a keyed list whose key chain ends at an enum with a wire value: scalar values, a Never branch (a none, an absent key), and record values.
func depMapPkg() *ir.Package {
	color := newEnum("Color", "red=crimson", "blue")
	item := newRecord("Item", fld("kind", color.typ()), fld("label", tString))
	items := keyedListOf(item, "kind")
	coll := &types.Collection{Kind: types.CollLet, Pkg: fixturePkg, Name: "items", Elem: item.t, KeyedBy: item.t.Fields[0]}
	toItem := ftype{&types.RefType{Target: coll}, ir.TypeRef{Kind: types.Ref}}
	refTo := func(member string) *value.Ref { return &value.Ref{T: toItem.t, Key: value.Key{S: member}} }
	stat := newRecord("Stat", fld("hp", tInt), fld("note", optOf(tString)))
	applied := &types.AppliedRecord{Rec: stat.t}
	dep := ftype{&types.TypeAppType{Fn: &types.TypeFunc{Name: "D"}}, ir.TypeRef{Kind: types.TypeApp}} // D(e): a String branch, a Never branch
	byHp, byNote, byStat := depMapOf(coll, toItem, tInt), depMapOf(coll, toItem, dep), depMapOf(coll, toItem, ftype{applied, stat.typ().ir})
	appliedRec := func(fields ...value.Value) *value.Record { // R(e): its record value carries the applied type
		return &value.Record{T: applied, Fields: fields, Set: make([]bool, len(fields))}
	}
	return pkg("a", nil,
		let("items", items, list(items, item.entry(skey("red"), false, color.m("red"), str("R")), item.entry(skey("blue"), false, color.m("blue"), str("B")))),
		let("byHp", byHp, mapv(byHp, refTo("red"), num(3), refTo("blue"), num(4))),
		let("byNote", byNote, mapv(byNote, refTo("red"), none(), refTo("blue"), str("it's"))),
		let("byStat", byStat, mapv(byStat, refTo("blue"), appliedRec(num(1), none()), refTo("red"), appliedRec(num(2), str("n")))))
}

// stableRefsPkg is a stable table with a code field, refs into it (written as the entry key, never a code) and a list of them.
func stableRefsPkg() *ir.Package {
	row := newRecord("Row", fld("code", tInt), fld("label", tString))
	row.t.Fields[0].Stable = true
	elem := row.typ()
	rows := ftype{&types.TableType{Elem: row.t, Stable: true}, ir.TypeRef{Kind: types.Table, Elem: &elem.ir}}
	coll := &types.Collection{Kind: types.CollLet, Pkg: fixturePkg, Name: "rows", Elem: row.t}
	toRow := ftype{&types.RefType{Target: coll}, ir.TypeRef{Kind: types.Ref}}
	refTo := func(key string) *value.Ref { return &value.Ref{T: toRow.t, Key: skey(key)} }
	refs := listOf(toRow)
	return pkg("a", nil,
		let("rows", rows, table(rows, row.entry(skey("open"), false, num(10), str("Open")), row.entry(skey("stale"), true, num(20), str("Stale")))),
		let("best", toRow, refTo("open")), let("all", refs, list(refs, refTo("stale"), refTo("open"))))
}

// floatEdgesPkg is the edges of WIRE.md §7.2's n: float32 1e-6 (a decimal), 1e-7 and 1e21 (exponents), 1e20 (a decimal), in a scalar and a list.
func floatEdgesPkg() *ir.Package {
	fs := listOf(tFloat32)
	return pkg("a", nil,
		let("small32", tFloat32, flt(float64(float32(1e-6)), tFloat32)), let("small64", tFloat, flt(1e-6, tFloat)),
		let("tiny", tFloat, flt(1e-7, tFloat)), let("big", tFloat, flt(1e21, tFloat)), let("high", tFloat, flt(1e20, tFloat)),
		let("mixed", tFloat, flt(123456.789, tFloat)), let("fs", fs, list(fs, flt(float64(float32(1e-6)), tFloat32), flt(float64(float32(1e-7)), tFloat32))))
}
