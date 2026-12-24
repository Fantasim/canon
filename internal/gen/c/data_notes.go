package cgen

import (
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// What a record judges once its fields are read (CODEGEN.md §8a.12 CBR-02; BINARY.md §6.3).
var (
	//go:embed text/bin/peeked.txt
	binPeekedText string
	//go:embed text/bin/peek.txt
	binPeekText string
	//go:embed text/bin/keep_word.txt
	binKeepWordText string
	//go:embed text/bin/keep_first.txt
	binKeepFirstText string
	//go:embed text/bin/keep_tag.txt
	binKeepTagText string
)

// note is a value read in the record whose type reads arguments in it (BINARY.md §6.3): its site, the word n[word] of its first byte's offset, 0 when it was not read; the arguments that make its type Never when one reads none; and, for a dependent value whose discriminant is in the record, that discriminant, beside its tag in n[word+1]. For the elements of a collection, one of whose arguments all share, those are the first one's, and n[word+2] is the offset of the first whose tag is another, 0 for none.
type note struct {
	site   string
	word   int
	nones  []fieldPath
	disc   fieldPath
	dep    *ir.Dependent
	looped bool
}

// fieldPath is a path in the record to a field it holds, through records alone: the slot of each step in its record's bit plan. It is empty for a path that leaves them.
type fieldPath []pathStep

// pathStep is one field of a path: its record's fields and stored results, its slot among them and its place there.
type pathStep struct {
	class class
	slot  binwire.Slot
	at    int
}

// last is a path's last field.
func (p fieldPath) last() *ir.Field { return p[len(p)-1].slot.Field }

// savedSlots are what the class's reads keep for its notes: for each slot a note reads, the word of n holding its ordinal, or the offset of its record's first byte; and, for each slot of an enum or a record, what its read gives, at the depth of its mark.
type savedSlots struct {
	at    map[int]int
	reads map[int]savedRead
}

// savedRead is what a slot's read gives, x, and the depth of the line that would keep it.
type savedRead struct {
	depth int
	x     string
}

// keepPattern finds the marks where a slot's read may keep its place.
var keepPattern = regexp.MustCompile(keepRE)

// keep is the word that keeps what slot i's read gives, which a note reads.
func (j *judging) keep(i int) int {
	at, ok := j.saved.at[i]
	if !ok {
		at = j.words
		j.saved.at[i] = at
		j.words++
	}
	return at
}

// mark leaves a mark where slot i's read gives x, a line of its own: the notes, judged after every read, tell whether one reads it (settled).
func (j *judging) mark(depth, i int, x string) {
	j.saved.reads[i] = savedRead{depth, x}
	j.w.line(0, binKeepMarkFormat, i)
}

// settled is unit with each mark the line keeping its slot's word when a note reads the slot, and nothing else.
func (j *judging) settled(unit string) string {
	return keepPattern.ReplaceAllStringFunc(unit, func(mark string) string {
		var i int
		_, err := fmt.Sscanf(mark, binKeepMarkFormat, &i)
		at, ok := j.saved.at[i]
		if err != nil || !ok {
			return ""
		}
		var w writer
		w.textf(j.saved.reads[i].depth, binKeepWordText, at, j.saved.reads[i].x)
		return w.String()
	})
}

// noteNones notes a value at offset at whose type the sources srcs, read in the current record, make Never when one reads none (TYPES.md §11.6, BINARY.md §6.3): those that can.
func (j *judging) noteNones(depth int, srcs []*ir.Source, at string) {
	if nones := j.nonePaths(srcs); len(nones) > 0 {
		j.note(depth, note{nones: nones}, at)
	}
}

// noteOf is what the record judges of a dependent value of type t: its arguments that can read none, and its discriminant when that is in the record; nothing when it holds neither.
func (j *judging) noteOf(t *ir.TypeRef, dep *ir.Dependent) note {
	nt := note{nones: j.nonePaths(t.Args)}
	if path, inside := argPath(t.Args, dep.DiscParam); inside && len(dep.ByMember) > 1 { // the tag of one member is that member
		nt.disc, nt.dep = j.discPath(resolve(j.class, slices.Concat(path, dep.DiscPath))), dep
	}
	return nt
}

// judges reports a note that holds something to judge.
func (nt *note) judges() bool { return len(nt.nones)+len(nt.disc) > 0 }

// noteDependent notes nt of a dependent value whose tag x was read at offset at.
func (j *judging) noteDependent(depth int, nt note, at, x string) {
	if !nt.judges() {
		return
	}
	if len(nt.disc) == 0 {
		j.note(depth, nt, at)
		return
	}
	nt.word = j.words
	if j.loops > 0 {
		j.w.textf(depth, binKeepTagText, nt.word, nt.word+1, nt.word+binDifferWord, at, x)
		j.words += binDifferWord + 1
	} else {
		j.w.textf(depth, binKeepWordText, nt.word, at)
		j.w.textf(depth, binKeepWordText, nt.word+1, x)
		j.words += binDifferWord
	}
	j.keepNote(nt)
}

// note adds nt, its value's first byte at offset at.
func (j *judging) note(depth int, nt note, at string) {
	nt.word = j.words
	keep := binKeepWordText
	if j.loops > 0 {
		keep = binKeepFirstText
	}
	j.w.textf(depth, keep, j.words, at)
	j.words++
	j.keepNote(nt)
}

// keepNote adds nt at the site met.
func (j *judging) keepNote(nt note) {
	nt.site, nt.looped = j.site, j.loops > 0
	j.notes = append(j.notes, nt)
}

// nonePaths are the paths in the current record that srcs read and that can read none, in order.
func (j *judging) nonePaths(srcs []*ir.Source) []fieldPath {
	var out []fieldPath
	for i := range srcs {
		path, inside := argPath(srcs, i)
		if p := resolve(j.class, path); inside && len(p) > 0 && p.last().Optional {
			out = append(out, p)
		}
	}
	return out
}

// argPath is the wire path in the current record that argument i of args reads (BINARY.md §6.3): a field's; a record parameter, a map key or no binding is not one, and no arm is a dependent type of its own (E8017), whose arguments would be its parameters.
func argPath(args []*ir.Source, i int) ([]string, bool) {
	if i < 0 || i >= len(args) || args[i].From != types.ArgField {
		return nil, false
	}
	return args[i].WirePath, true
}

// resolve is wire path segs from a record or case c, nil when it crosses a ref or another value that is no record (BINARY.md §6.3); none crosses an optional (E3803).
func resolve(c class, segs []string) fieldPath {
	var out fieldPath
	for len(segs) > 0 {
		order := writtenOf(c.fields, c.fns).order
		at := slices.IndexFunc(order, func(s binwire.Slot) bool { return s.Field != nil && startsPath(s.Field, segs) })
		if at < 0 {
			return nil
		}
		slot := order[at]
		out, segs = append(out, pathStep{c, slot, at}), segs[len(slot.Field.WirePath):]
		if len(segs) == 0 {
			break
		}
		rec, ok := slot.Field.Type.Named.(*ir.Record)
		if !ok || slot.Field.Type.Kind != types.Record {
			return nil
		}
		c = recordClass(rec)
	}
	return out
}

// discPath is a discriminant's path p, nil when what it names is no enum and no Bool, a ref or a union, which is not judged; stage E refuses C an optional one (E8019, CODEGEN.md §8a.9).
func (j *judging) discPath(p fieldPath) fieldPath {
	switch {
	case len(p) == 0 || p.last().Type.Kind != types.Enum && p.last().Type.Kind != types.Bool:
		return nil
	case p.last().Optional:
		j.r.fail(j.site)
	}
	return p
}

// startsPath reports a field whose wire path starts segs.
func startsPath(f *ir.Field, segs []string) bool {
	n := len(f.WirePath)
	return n > 0 && n <= len(segs) && slices.Equal(f.WirePath, segs[:n])
}

// judgeNote refuses a noted value: `noneArg` when an argument read none, then `armMismatch` when its tag is not the member its discriminant holds, both at its first byte (BINARY.md §6.3).
func (j *judging) judgeNote(nt *note) {
	at := fmt.Sprintf(binWordFormat, nt.word)
	body := j.take(func() {
		if len(nt.nones) > 0 {
			var conds []string
			for _, p := range nt.nones {
				conds = append(conds, j.readsNone(p))
			}
			j.refuse(nestedDepth, strings.Join(conds, orText), at, j.r.refusal(cruntime.BinVariantNoneArg, nt.site, ""))
		}
		if len(nt.disc) > 0 {
			j.judgeTag(nt, at)
		}
	})
	j.w.textf(1, binWhenText, fmt.Sprintf(binDiffersFormat, at, zeroRow))
	j.w.write(body)
	j.w.text(1, blockClose)
}

// readsNone is the test that the field path p names is none: its presence bit, or what a look into its record finds.
func (j *judging) readsNone(p fieldPath) string {
	if len(p) == 1 {
		return binNot + bitText(p[0].slot.Presence)
	}
	return fmt.Sprintf(binSameFormat, j.peeked(p), binPeekNone)
}

// peeked is what a look finds at path p below its first field's record: an ordinal, or none.
func (j *judging) peeked(p fieldPath) string {
	name := j.r.peek(p[1:])
	return fmt.Sprintf("%s(c->file + n[%d]%s)", name, j.keep(p[0].at), j.r.above(name))
}

// judgeTag refuses a dependent value's tag that is not the member its discriminant holds, naming that member (`armMismatch`).
func (j *judging) judgeTag(nt *note, at string) {
	n, x := j.local()
	differs := fmt.Sprintf(binDiffersFormat, x, fmt.Sprintf(binWordFormat, nt.word+1))
	j.w.textf(nestedDepth, binPeekedText, n, j.peekedDisc(nt.disc))
	refuser, d, name := j.r.refuser(binStemRefuseText), j.r.refusal(cruntime.BinVariantArmMismatch, nt.site, ""), j.r.memberName(nt.dep, x)
	j.w.textf(nestedDepth, binRefuseNamedText, differs, refuser, at, d, name)
	if nt.looped {
		other := fmt.Sprintf(binWordFormat, nt.word+binDifferWord)
		j.w.textf(nestedDepth, binRefuseNamedText, fmt.Sprintf(binDiffersFormat, other, zeroRow), refuser, other, d, name)
	}
}

// peekedDisc is the ordinal the discriminant at path p holds: a Bool's bit, the ordinal its read kept, or a look into its record.
func (j *judging) peekedDisc(p fieldPath) string {
	s := p[0].slot
	switch {
	case len(p) > 1:
		return j.peeked(p)
	case s.Value >= 0:
		return fmt.Sprintf(ternaryFormat, bitText(s.Value), countText(1), zeroRow)
	}
	return fmt.Sprintf(binWordFormat, j.keep(p[0].at))
}

// memberName is the name of discriminant member x of dep: an enum member's, or false or true (BINARY.md §6.5).
func (r *reader) memberName(dep *ir.Dependent, x string) string {
	en, ok := dep.Disc.Named.(*ir.Enum)
	if !ok {
		return fmt.Sprintf(cruntime.BinBoolNameFormat, x)
	}
	pl := r.g.plan(en)
	return fmt.Sprintf(callFormat, pl.Helper(pl.EnumName(en), cruntime.CToName), r.member(en, x))
}

// peek is the function looking path p up in a checked record: the ordinal of the enum or the Bool there, or none for an optional field that holds none.
func (r *reader) peek(p fieldPath) string {
	places := make([]int, len(p))
	for i, s := range p {
		places[i] = s.at
	}
	key := fnKey{word: binStemPeek, of: p[0].class.of, also: fmt.Sprint(places)}
	if name, ok := r.made[key]; ok {
		return name
	}
	plan := writtenOf(p[0].class.fields, p[0].class.fns)
	body := ""
	r.apart(binLeavePeek, func() { body = r.peekAt(plan, p) })
	name := r.name(binStemPeek + underscore + p[0].class.qname)
	r.made[key] = name
	r.fns.blank()
	head := fillArea(areaBytes(plan.Plan), body)
	if _, names := usedIn(body, parameter{name: cruntime.CParamPos}); names == "" {
		head = binBitsHere // the record is not read past its bits
	}
	r.fns.write(fmt.Sprintf(binPeekText, name, head+body, r.levelled(name, body)))
	return name
}

// peekAt is the look into a record of plan, p past its bits, at path p.
func (r *reader) peekAt(plan *written, p fieldPath) string {
	var w writer
	s := p[0].slot
	if s.Presence >= 0 {
		w.line(1, binUnlessFormat, bitText(s.Presence), binPeekNone)
	}
	switch {
	case len(p) > 1:
		r.skipSlots(&w, plan, p[0].at)
		below := r.peek(p[1:])
		w.write(returned(fmt.Sprintf(callFormat, below, cruntime.CParamPos+r.pass(below))))
	case s.Value >= 0:
		w.write(returned(fmt.Sprintf(ternaryFormat, bitText(s.Value), countText(1), zeroRow)))
	case s.Field.Type.Kind == types.Enum:
		r.skipSlots(&w, plan, p[0].at)
		w.write(returned(cruntime.BinGetOrdinal))
	default:
		w.write(returned(zeroRow)) // present, and read for that alone
	}
	return w.String()
}
