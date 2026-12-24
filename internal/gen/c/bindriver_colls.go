package cgen

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// A collection inside a row (CODEGEN.md §8a.6 CS-14, §8a.12 CBS-06): its cursor, and each accessor by index, which gives what the cursor gave.
var (
	//go:embed text/bindriver/seq.txt
	bdSeqText string
	//go:embed text/bindriver/seq_cursor.txt
	bdSeqCursorText string
	//go:embed text/bindriver/seq_key.txt
	bdSeqKeyText string
	//go:embed text/bindriver/seq_next.txt
	bdSeqNextText string
	//go:embed text/bindriver/seq_past.txt
	bdSeqPastText string
	//go:embed text/bindriver/pair_table.txt
	bdPairTableText string
	//go:embed text/bindriver/pair_map.txt
	bdPairMapText string
	//go:embed text/bindriver/pair_map_at.txt
	bdPairMapAtText string
	//go:embed text/bindriver/find_at.txt
	bdFindAtText string
	//go:embed text/bindriver/elem.txt
	bdElemText string
	//go:embed text/bindriver/elem_optional.txt
	bdElemOptionalText string
	//go:embed text/bindriver/elem_empty.txt
	bdElemEmptyText string
	//go:embed text/bindriver/elem_arm.txt
	bdElemArmText string
	//go:embed text/bindriver/miss_text.txt
	bdMissTextText string
	//go:embed text/bindriver/miss_number.txt
	bdMissNumberText string
	//go:embed text/bindriver/miss_elem.txt
	bdMissElemText string
	//go:embed text/bindriver/read_at.txt
	bdReadAtText string
	//go:embed text/bindriver/at.txt
	bdAtText string
)

// binSeq is a collection being read: its type, its elements' without a ?, its position, and whether it has a cursor, which one of optional elements or of elements without a view has not (DECISIONS 780 (1), 782).
type binSeq struct {
	t, e   *ir.TypeRef
	q      string
	cursor bool
}

// bdElemWord is what an accessor by index gives: an element or a pair's value, a class's by filling a view.
type bdElemWord struct{ pair, view bool }

// sequence is the function reading the collection of type t at the position met from its handle, written once.
func (d *binDriver) sequence(t *ir.TypeRef) string {
	s := binSeq{t: t, e: bare(t.Elem), q: d.pos}
	s.cursor = t.Elem.Kind != types.Optional && !d.holdsNothing(s.e)
	name, mask := named(bdSeqPrefix+s.q), d.mask
	if d.done[name] {
		return name
	}
	d.done[name], d.mask = true, false
	word := func(w string) string { return d.g.pl.Accessor(s.q, w) }
	var decl, item, after strings.Builder
	key := ""
	if t.Kind == types.Map {
		key = bdNextKeyArg
		fmt.Fprintf(&decl, bdSeqKeyText, d.memberType(t.Key))
	}
	if s.cursor {
		fmt.Fprintf(&decl, bdSeqCursorText, d.memberType(s.e), word(cruntime.CBegin))
		fmt.Fprintf(&item, bdSeqNextText, word(cruntime.CNext), key)
		fmt.Fprintf(&after, bdSeqPastText, word(cruntime.CNext), key)
	}
	item.WriteString(d.pairKey(s) + d.element(s) + d.keyed(s))
	open, sep := bdOpens[t.Kind]+bdListOpen, space
	if mask {
		open, sep = bdMaskOpen, listSep
	} else {
		after.WriteString(putListClose)
	}
	after.WriteString(d.missed(s))
	d.pos = s.q
	fmt.Fprintf(&d.fns, bdSeqText, name, d.typ, handleType(t), word(cruntime.CLen), decl.String(), open, item.String(), sep, after.String())
	return name
}

// pairKey prints a pair's key before =, a table entry's before its retired mark and :, and checks the key's own accessor and Find of it.
func (d *binDriver) pairKey(s binSeq) string {
	word := func(w string) string { return d.g.pl.Accessor(s.q, w) }
	find := func(key string) string { return fmt.Sprintf(bdFindAtText, word(cruntime.CFind), key) }
	switch {
	case s.t.Kind == types.Table:
		return fmt.Sprintf(bdPairTableText, word(cruntime.CKey), word(cruntime.CRetired), find(bdKeyVar))
	case s.t.Kind == types.Map && s.cursor:
		return fmt.Sprintf(bdPairMapText, d.value(s.t.Key, keyVar), word(cruntime.CKeyAt), d.value(s.t.Key, keyVar), find(keyVar))
	case s.t.Kind == types.Map:
		return fmt.Sprintf(bdPairMapAtText, word(cruntime.CKeyAt), d.value(s.t.Key, keyVar), find(keyVar))
	}
	return ""
}

// element prints value i of a collection: the cursor's x, then what its accessor by index gives, the same; or that alone for a collection without a cursor.
func (d *binDriver) element(s binSeq) string {
	outer := d.pos
	defer func() { d.pos = outer }()
	class := classOf(s.e) != nil
	if containedKinds[s.e.Kind] && !class {
		d.pos = d.g.pl.ElemPosition(s.q)
	}
	word := bdElemWords[bdElemWord{pair: s.t.Kind == types.Map, view: class}]
	fn, y := d.g.pl.Accessor(s.q, word), d.fresh(checkY)
	switch {
	case s.e.Kind == types.TypeApp:
		return d.armElements(s)
	case d.holdsNothing(s.e) && s.t.Elem.Kind == types.Optional:
		return fmt.Sprintf(bdElemEmptyText, fn, d.value(s.e, ""))
	case d.holdsNothing(s.e):
		return d.value(s.e, "")
	case !s.cursor:
		return fmt.Sprintf(bdElemOptionalText, d.memberType(s.e), y, fn, d.value(s.e, y), d.zero(s.e, y), d.recurs(s.e))
	}
	read := fmt.Sprintf(bdAtText, y, fn)
	if class {
		read = fmt.Sprintf(bdReadAtText, fn, y)
	}
	return fmt.Sprintf(bdElemText, d.fresh(armVar), d.value(s.e, elemVar), d.nests(s), d.fresh(branchVar), d.memberType(s.e), y, read, d.value(s.e, y), word, d.definedAt(s, y), d.recurs(s.e))
}

// recurs is whether type t is itself a recursive class, as C writes it: an element of one is a level of a value that nests without bound, one of a plain list is not.
func (d *binDriver) recurs(t *ir.TypeRef) string {
	c := classOf(t)
	return strconv.FormatBool(c != nil && d.cycles.Recursive(c))
}

// nests is whether s's elements nest without bound, as C writes it: what the innermost collection of them holds is of a recursive class; those of any other type go as deep as it does (ADR-0031 §5.2).
func (d *binDriver) nests(s binSeq) string {
	e := s.e
	for classOf(e) == nil && containedKinds[e.Kind] && e.Elem != nil {
		e = bare(e.Elem)
	}
	return d.recurs(e)
}

// definedAt checks the AtValue of a list of a define's keys: the define's value at the key.
func (d *binDriver) definedAt(s binSeq, key string) string {
	if s.t.Kind != types.List || ir.DefineTarget(*s.t) == nil || strings.HasSuffix(s.q, underscore+cruntime.CElem) {
		return ""
	}
	return d.defined(s.t.Elem, key, fmt.Sprintf(bdAtFormat, d.g.pl.Accessor(s.q, cruntime.CAtValue)), falseText)
}

// armElements prints a dependent element, which no list holds as an optional one (E8019): the cursor's, whose arm At<Branch> gives and no other.
func (d *binDriver) armElements(s binSeq) string {
	dep, ok := s.e.Named.(*ir.Dependent)
	if !ok {
		d.malformed(s.q)
		return ""
	}
	pl := d.classPlan(dep)
	var b strings.Builder
	b.WriteString(d.arms(s.e, elemVar))
	for i, br := range dep.Branches {
		if br.Type.Kind == types.Never {
			continue
		}
		y := d.fresh(checkY)
		fmt.Fprintf(&b, bdElemArmText, d.memberType(&br.Type), y, d.fresh(outVar), d.g.pl.AtBranch(s.q, br), i,
			d.fresh(armVar), d.read(&br.Type, elemVar+caseMemberSep+pl.ViewBranchMember(br)), d.fresh(branchVar), d.read(&br.Type, y), d.zero(&br.Type, y))
	}
	return b.String()
}

// keyed checks that a keyed list's Find gives element i at its own key.
func (d *binDriver) keyed(s binSeq) string {
	if s.t.KeyedBy == nil {
		return ""
	}
	return fmt.Sprintf(bdFindAtText, d.g.pl.Accessor(s.q, cruntime.CFind), elemVar+dot+d.classPlan(s.e.Named).ViewMember(keyField(s.t)))
}

// missed checks Find with keys the collection may not hold: false and the count for one it does not, and for one it does a place that holds an equal key.
func (d *binDriver) missed(s binSeq) string {
	var key *ir.TypeRef
	word := func(w string) string { return d.g.pl.Accessor(s.q, w) }
	elem, at := "", fmt.Sprintf(bdAtFormat, word(cruntime.CKeyAt))
	switch {
	case s.t.Kind == types.Table:
		key = &ir.TypeRef{Kind: types.String}
	case s.t.KeyedBy != nil:
		key = &keyField(s.t).Type
		elem = fmt.Sprintf(bdMissElemText, d.memberType(s.e), word(cruntime.CReadAt))
		at = checkY + dot + d.classPlan(s.e.Named).ViewMember(keyField(s.t))
	case s.t.Kind == types.Map:
		key = s.t.Key
	default:
		return ""
	}
	typ := d.memberType(key)
	if typ == strType {
		return fmt.Sprintf(bdMissTextText, word(cruntime.CFind))
	}
	return fmt.Sprintf(bdMissNumberText, word(cruntime.CFind), typ, elem, at, d.nests(s))
}
