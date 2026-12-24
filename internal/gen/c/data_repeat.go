package cgen

import (
	_ "embed"
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The repeated keys of the collections in a row (CODEGEN.md §8a.12 CBR-08; BINARY.md §6.3).
var (
	//go:embed text/bin/key_sort.txt
	binKeySortText string
	//go:embed text/bin/keyed_sort.txt
	binKeyedSortText string
	//go:embed text/bin/keyed_set.txt
	binKeyedSetText string
	//go:embed text/bin/set_none.txt
	binSetNoneText string
	//go:embed text/bin/set_repeat.txt
	binSetRepeatText string
	//go:embed text/bin/element.txt
	binElementText string
	//go:embed text/bin/present.txt
	binPresentText string
	//go:embed text/bin/seen.txt
	binSeenText string
	//go:embed text/bin/hold.txt
	binHoldText string
	//go:embed text/bin/compare_strs.txt
	binCompareStrsText string
	//go:embed text/bin/compare_varints.txt
	binCompareVarintsText string
)

// setOf is the enum whose members' set, a bit each on the stack, tells a repeat among keys of type t: one of at most binSetMembers; nil for a key sorted in the scratch.
func setOf(t *ir.TypeRef) *ir.Enum {
	if leaf := ir.RefLeaf(*t); leaf.Key != nil {
		t = leaf.Key
	}
	en, ok := t.Named.(*ir.Enum)
	if !ok || t.Kind != types.Enum || len(en.Members) > binSetMembers {
		return nil
	}
	return en
}

// keySet is setOf the keys of keyed list t: nil too in a class of a cycle, whose levels may hold any number of them (CBR-08).
func (j *judging) keySet(t *ir.TypeRef) *ir.Enum {
	if j.steps != nil {
		return nil
	}
	return setOf(&keyField(t).Type)
}

// repeats reports a collection whose keys are judged not to repeat: what is passed the scratch where the value has one.
func repeats(t *ir.TypeRef) bool {
	return t.Kind == types.Map || t.Kind == types.Table || t.Kind == types.List && t.KeyedBy != nil
}

// noneSeen declares the set of the members of en met so far, empty, and gives its name.
func (j *judging) noneSeen(depth int, en *ir.Enum) string {
	at, _ := j.local()
	words := (len(en.Members) + bits32 - 1) / bits32
	set := fmt.Sprintf(freshFormat, binSetStem, at)
	j.w.textf(depth, binSetNoneText, set, words)
	for i := range words {
		j.w.line(depth, assignFormat, fmt.Sprintf(hasFormat, set, i), zeroRow)
	}
	j.sets += words * binWordBytes
	return set
}

// seen refuses member x, at offset at, when set holds it already (`keyRepeat`), and puts it there; a scratch that only measures finds no repeat.
func (j *judging) seen(depth int, set, x, at string) {
	when := ""
	if j.of.scratch {
		when = "(s->words != NULL || s->size == 0u) && "
	}
	j.w.textf(depth, binSetRepeatText, when, j.r.use(binStemSeen), set, x, at)
}

// mapKeys checks n keys of type t, each read with its own checks, one level down, then not a repeat: a small enum's by a set of its members, any other's by sorting their positions in the scratch once the last is read or one is refused.
func (j *judging) mapKeys(depth int, t *ir.TypeRef, n string) {
	j.looped(func() {
		en := setOf(t)
		if en == nil {
			i, _ := j.local()
			decl, read := j.keyRead(t)
			j.w.textf(depth, binKeySortText, i, n, decl, read, j.r.compare(t))
			return
		}
		set := j.noneSeen(depth, en)
		i, _ := j.local()
		j.w.textf(depth, binLoopText, fmt.Sprintf(freshFormat, indexVar, i), n)
		at := j.at(depth+1, i, true)
		j.seen(depth+1, set, j.child(depth+1, t), at)
		j.w.text(depth, blockClose)
	})
}

// keyRead is the test that a key of type t does not read, with the declaration it needs: a String's in place, any other's through a function of its own, whose refusal the keys before it are judged after.
func (j *judging) keyRead(t *ir.TypeRef) (decl, read string) {
	if t.Kind == types.String && lengthOutside(t, "") == "" {
		n, x := j.local()
		read = fmt.Sprintf("!canon_bin_read_str(c, &%s)", x)
		if j.of.deep {
			read = "!canon_bin_leaf(c) || " + read
		}
		return fmt.Sprintf("        canon_str x%d;\n", n), read
	}
	o := j.r.underParts(j.of, []*ir.TypeRef{t})
	k := &judging{r: j.r, of: o, class: j.class, owner: j.owner, field: j.field, levels: j.levels, site: j.site, define: j.define}
	body := k.take(func() { k.child(1, t) })
	name := j.r.name(binStemJudge + underscore + j.class.qname + "_key")
	params, _ := o.params()
	j.r.fns.blank()
	j.r.fns.write(fmt.Sprintf(binJudgeText, name, params, body, ""))
	return "", fmt.Sprintf(binNotReadFormat, name, o.args(nil))
}

// keyedList checks n's elements, each read whole, then its key not a repeat of an earlier one's, told at the element's first byte.
func (j *judging) keyedList(depth int, t *ir.TypeRef, n tally) {
	j.looped(func() {
		key := &keyField(t).Type
		en := j.keySet(t)
		if en == nil {
			i, _ := j.local()
			element := j.r.element(t)
			j.w.textf(depth, binKeyedSortText, i, n.name(), j.elementRead(nestedDepth, t, i, "break;"), j.r.use(binStemHold), j.r.compare(key), element, n.at, j.r.above(element))
			return
		}
		set := j.noneSeen(depth, en)
		i, _ := j.local()
		j.w.textf(depth, binKeyedSetText, i, n.name(), j.elementRead(1, t, i, binLeaveFalse))
		j.seen(depth+1, set, fmt.Sprintf("(uint32_t)canon_bin_get_uvarint(&key%d)", i), atOf(i))
		j.w.text(depth, blockClose)
	})
}

// elementRead reads keyed list t's element whose key's first byte it keeps in key<i>, and leaves when it is refused.
func (j *judging) elementRead(depth int, t *ir.TypeRef, i int, leave string) string {
	o := j.r.under(j.of, t.Elem)
	o.key = keyField(t)
	refused := fmt.Sprintf(binNotReadFormat, j.r.judge(t.Elem, o), o.args(map[string]string{binFirstVar: fmt.Sprintf("&key%d", i)}))
	var w writer
	if j.of.deep {
		refused = "!canon_bin_enter(c) || " + refused
	}
	w.line(depth, "if (%s) %s", refused, leave)
	if j.of.deep {
		w.lines(depth, binLeaveText)
	}
	return w.String()
}

// compare is the function comparing two keys of type t at their offsets: Strings by their bytes, numbers and ordinals by theirs, a literal union's by its literal, then its base (CBR-08).
func (r *reader) compare(t *ir.TypeRef) string {
	key := r.g.keyOf(t).wire
	if key.Kind != types.LitUnion {
		if key.Kind == types.String {
			return "canon_bin_compare_strs"
		}
		return "canon_bin_compare_varints"
	}
	if r.g.keyOf(key.Elem).wire.Kind == types.String {
		return r.use(binStemCompareStrs)
	}
	return r.use(binStemCompareVarints)
}

// element is the function moving a repeat found at a key of keyed list t to the first byte of the element holding it, written once per element type.
func (r *reader) element(t *ir.TypeRef) string {
	key := fnKey{word: binStemElement, of: t.Elem.Named}
	if name, ok := r.made[key]; ok {
		return name
	}
	step := ""
	r.apart("return key;", func() { step = r.skip(nestedDepth, t.Elem) })
	name := r.name(binStemElement + underscore + t.Elem.Named.QName())
	r.made[key] = name
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binElementText, name, step, r.levelled(name, step+binEndVar)))
	return name
}
