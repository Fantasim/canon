package cgen

import (
	_ "embed"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The checks of the collections a row holds (CODEGEN.md §8a.12 CBR-02; BINARY.md §4.7, §4.8, §4.12, §6.3).
var (
	//go:embed text/bin/read_count.txt
	binReadCountText string
	//go:embed text/bin/read_set.txt
	binReadSetText string
	//go:embed text/bin/read_mask.txt
	binReadMaskText string
	//go:embed text/bin/loop.txt
	binLoopText string
)

// tally is a collection's count once read: the local that holds it, the offset of its first byte, "" when no check names it, and, for one whose elements are levels below, the word that keeps that offset when the count is outside its refinement, else 0.
type tally struct {
	n        int
	at, late string
}

// name is the local holding the count.
func (n tally) name() string { return fmt.Sprintf(freshFormat, nestedVar, n.n) }

// judgeList is a list or a keyed list: its count, its elements, a keyed list's repeats, then its count's refinement (BINARY.md §4.7, §6.3).
func judgeList(j *judging, depth int, t *ir.TypeRef) string {
	j.block(depth, func(depth int) {
		n := j.count(depth, t, perByte(t.Elem))
		if t.KeyedBy != nil && j.steps.holds(t.Elem) {
			j.keyedSteps(depth, t, n)
			return
		}
		j.below(binwire.LevelElem, func() {
			if t.KeyedBy != nil {
				j.keyedList(depth, t, n)
			} else {
				j.run(depth, t.Elem, n.name())
			}
		})
		j.outside(depth, t, n)
	})
	return ""
}

// judgeMap is a map: its count, its keys and their repeats, its values as list elements, then its count's refinement (BINARY.md §4.8, §6.3).
func judgeMap(j *judging, depth int, t *ir.TypeRef) string {
	j.block(depth, func(depth int) {
		n := j.count(depth, t, 1)
		j.below(binwire.LevelKey, func() { j.mapKeys(depth, t.Key, n.name()) })
		j.below(binwire.LevelValue, func() { j.run(depth, t.Elem, n.name()) })
		j.outside(depth, t, n)
	})
	return ""
}

// judgeTable is a table field: its count, its retired bits, its String keys and their repeats, then its records (BINARY.md §4.7).
func judgeTable(j *judging, depth int, t *ir.TypeRef) string {
	j.block(depth, func(depth int) {
		n := j.count(depth, t, 1)
		j.bitSet(depth, n.name())
		j.below(binwire.LevelElem, func() {
			j.mapKeys(depth, &ir.TypeRef{Kind: types.String}, n.name())
			j.run(depth, t.Elem, n.name())
		})
	})
	return ""
}

// block is what write writes inside braces, the words of a level it takes free after it.
func (j *judging) block(depth int, write func(depth int)) {
	words := j.steps.held()
	j.w.text(depth, blockOpen)
	write(depth + 1)
	j.w.text(depth, blockClose)
	j.steps.back(words)
}

// perByte is how many elements of type t one byte may hold: 8 of those written as bits (BINARY.md §6.3).
func perByte(t *ir.TypeRef) int {
	if t.Kind == types.Bool || t.Kind == types.Optional {
		return bitsPerByte
	}
	return 1
}

// count reads collection t's count, its offset kept when a check after it names it.
func (j *judging) count(depth int, t *ir.TypeRef, perByte int) tally {
	n, _ := j.local()
	out := tally{n: n}
	cond := lengthOutside(t, out.name())
	if t.KeyedBy != nil && j.keySet(t) == nil || cond != "" {
		out.at = j.at(depth, n, true)
	}
	j.w.textf(depth, binReadCountText, n, perByte)
	if cond != "" && t.KeyedBy == nil && j.steps.holds(t.Elem) {
		out.late = j.steps.word()
		j.w.line(depth, assignFormat, out.late, fmt.Sprintf(ternaryFormat, cond, out.at, zeroRow))
	}
	return out
}

// outside refuses a count outside t's refinement, at the count's own offset (`elementCount`).
func (j *judging) outside(depth int, t *ir.TypeRef, n tally) {
	cond := lengthOutside(t, n.name())
	if cond == "" {
		return
	}
	if n.late != "" {
		cond, n.at = fmt.Sprintf(binDiffersFormat, n.late, zeroRow), n.late
	}
	j.refuse(depth, cond, n.at, j.r.refusal(cruntime.BinVariantElementCount, j.site, ir.RangeText(t)))
}

// bitSet reads a set of n bits in place and gives the local that holds its place.
func (j *judging) bitSet(depth int, n string) string {
	at, _ := j.local()
	j.w.textf(depth, binReadSetText, at, n)
	return fmt.Sprintf(freshFormat, binSetStem, at)
}

// run checks n values of type t written as a list's elements (BINARY.md §4.7): a Bool's bit set, noted at its first byte when it holds one; for `T?` the presence bits, then each value there; else each value, one level down.
func (j *judging) run(depth int, t *ir.TypeRef, n string) {
	switch t.Kind {
	case types.Bool:
		if notes := j.take(func() { j.noteNones(depth+1, t.NoneArgs, cruntime.BinOffsetCall) }); notes != "" {
			j.w.textf(depth, binWhenText, fmt.Sprintf(binDiffersFormat, n, zeroRow))
			j.w.write(notes)
			j.w.text(depth, blockClose)
		}
		j.bitSet(depth, n)
	case types.Optional:
		set := j.bitSet(depth, n)
		j.loop(depth, t.Elem, func() string { return j.r.present(set, n) })
	default:
		j.loop(depth, t, func() string { return n })
	}
}

// present is the number of the first n bits set at bits.
func (r *reader) present(bits, n string) string {
	return fmt.Sprintf("%s(%s, %s)", r.use(binStemPresent), bits, n)
}

// loop checks count values of type t one after the other, nothing for one that writes no byte.
func (j *judging) loop(depth int, t *ir.TypeRef, count func() string) {
	j.looped(func() {
		at, _ := j.local()
		left, open := fmt.Sprintf(freshFormat, indexVar, at), binLoopText
		if j.steps.holds(t) {
			left, open = j.steps.word(), binStepLoopText
		}
		body := j.take(func() { j.child(depth+1, t) })
		if body == "" {
			return
		}
		j.w.textf(depth, open, left, count())
		j.w.write(body)
		j.w.text(depth, blockClose)
	})
}

// looped is what write writes inside a loop more.
func (j *judging) looped(write func()) {
	j.loops++
	j.deepest = max(j.deepest, j.loops)
	write()
	j.loops--
}

// cells checks a finite method's cells (BINARY.md §4.12): the product of its domains as list elements of its result, one level below the lookup, whose enum and Bool domains the file does not write.
func (j *judging) cells(depth int, fn *ir.ExportFn) {
	j.counted(depth, nil, func() { j.run(depth, &fn.Result, countText(cellCount(fn))) })
}

// cellCount is the product of a finite method's domains.
func cellCount(fn *ir.ExportFn) int {
	n := 1
	for _, d := range fn.Domains {
		n *= len(d)
	}
	return n
}

// mask checks an `enc=bits` list: the uvarint of its members' codes, each one bit, no other set (`bitsMask`), then its count's refinement (BINARY.md §4.2).
func (j *judging) mask(depth int, t *ir.TypeRef) {
	en, ok := t.Elem.Named.(*ir.Enum)
	if !ok {
		j.r.fail(j.site)
		return
	}
	n, x := j.local()
	j.w.textf(depth, binReadMaskText, n, fmt.Sprintf(hexWordFormat, maskOf(en)))
	if cond := lengthOutside(t, fmt.Sprintf(binMaskCountFormat, x)); cond != "" {
		j.refuse(depth, cond, atOf(n), j.r.refusal(cruntime.BinVariantElementCount, j.site, ir.RangeText(t)))
	}
}

// maskOf are the bits of an `enc=bits` enum's members, retired ones included.
func maskOf(en *ir.Enum) uint64 {
	all := uint64(0)
	for _, m := range en.Members {
		all |= uint64(max(m.Code, 0))
	}
	return all
}

// inner are the types a value of type t holds itself: a collection's keys and elements, an optional's or a literal union's base, a named type's parts; none for a scalar and a ref.
func inner(t *ir.TypeRef) []*ir.TypeRef {
	switch {
	case t.Kind == types.Map:
		return []*ir.TypeRef{t.Key, t.Elem}
	case t.Kind == types.Ref:
		return nil
	case t.Elem != nil:
		return []*ir.TypeRef{t.Elem}
	}
	return partsOf(t.Named)
}

// holdAny reports one of parts whose values hold, at any depth, a type test accepts.
func holdAny(parts []*ir.TypeRef, test func(*ir.TypeRef) bool) bool {
	met := map[ir.Type]bool{}
	var holds func(t *ir.TypeRef) bool
	holds = func(t *ir.TypeRef) bool {
		if test(t) {
			return true
		}
		if t.Named != nil && met[t.Named] {
			return false
		}
		met[t.Named] = t.Named != nil
		return slices.ContainsFunc(inner(t), holds)
	}
	return slices.ContainsFunc(parts, holds)
}

// written is what a class's values write: a bit area, then, in order, its fields, its stored results and its finite methods' cells, a method's slot holding no bit (BINARY.md §4.5, §4.12).
type written struct {
	*binwire.Plan
	order []binwire.Slot
}

// writtenOf is what the values of a class of these fields and export fns write.
func writtenOf(fields []*ir.Field, fns []*ir.ExportFn) *written {
	out := &written{Plan: binwire.PlanOf(fields, fns)}
	at := slices.IndexFunc(out.Slots, func(s binwire.Slot) bool { return s.Fn != nil })
	if at < 0 {
		at = len(out.Slots)
	}
	out.order = slices.Clone(out.Slots[:at])
	for _, fn := range fns {
		switch {
		case fn.Kind == ir.FnTranslated:
		case len(fn.Params) > 0:
			out.order = append(out.order, binwire.Slot{Fn: fn, Presence: -1, Value: -1})
		default:
			out.order, at = append(out.order, out.Slots[at]), at+1
		}
	}
	return out
}

// isCells reports the slot of a finite method.
func isCells(s binwire.Slot) bool { return s.Fn != nil && len(s.Fn.Params) > 0 }

// keyField is the field keying the keyed list t.
func keyField(t *ir.TypeRef) *ir.Field {
	rec, _ := t.Elem.Named.(*ir.Record)
	i := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == t.KeyedBy.Name })
	return rec.Fields[i]
}
