package cgen

import (
	_ "embed"
	"fmt"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The walk's statements: a class's function, a position's reads and its loops (CS-10-CS-22).
var (
	//go:embed text/driver/put_equals.txt
	putEquals string
	//go:embed text/driver/static_proto.txt
	staticProtoFormat string
	//go:embed text/driver/static_fn.txt
	staticFnFormat string
	//go:embed text/driver/row_call.txt
	rowCallFormat string
	//go:embed text/driver/case_row.txt
	caseRowFormat string
	//go:embed text/driver/opt_elem.txt
	optElemFormat string
	//go:embed text/driver/handle_decl.txt
	handleDeclFormat string
	//go:embed text/driver/index_decl.txt
	indexDeclFormat string
	//go:embed text/driver/loop.txt
	loopFormat string
	//go:embed text/driver/table_loop.txt
	tableLoopFormat string
	//go:embed text/driver/retired.txt
	retiredFormat string
	//go:embed text/driver/elem_end.txt
	elemEndText string
	//go:embed text/driver/arm_elem.txt
	armElemFormat string
	//go:embed text/driver/opt_branch.txt
	optBranchFormat string
	//go:embed text/driver/arm_dump.txt
	armDumpFormat string
)

// classFn is the function printing an instance of class c at position pos, its row of type row ("" for none), then
// comparing the view Read fills with the getters (CS-22, CT-03).
func (d *driver) classFn(pos, row string, c ir.Type) string {
	name := classFnPrefix + pos
	if d.done[name] {
		return name
	}
	d.done[name] = true
	params, args, used := fmt.Sprintf(containerParam, d.container), selfName, ""
	if row != "" {
		params, args, used = fmt.Sprintf(rowParams, d.container, row), rowArgs, rowUsedText
	}
	var b strings.Builder
	fmt.Fprintf(&d.fns, staticProtoFormat, name, params)
	switch x := c.(type) {
	case *ir.Record:
		b.WriteString(d.record(pos, args, x.Fields, x.Methods))
	case *ir.Variant:
		b.WriteString(d.variant(pos, args, x))
	}
	b.WriteString(d.readCheck(pos, c, args))
	fmt.Fprintf(&d.fns, staticFnFormat, name, params, used, b.String())
	return name
}

// variant prints a variant's case number and the fields of the case its kind names, through its As (CS-13).
func (d *driver) variant(pos, args string, x *ir.Variant) string {
	var b strings.Builder
	k := d.fresh(kindVar)
	fmt.Fprintf(&b, kindSwitchFormat, d.kindName(x), k, d.g.pl.Accessor(pos, cruntime.CGetKind), args)
	for i, cs := range x.Cases {
		fmt.Fprintf(&b, kindCaseFormat, d.kindMember(x, cs), i)
		if len(cs.Fields) == 0 {
			b.WriteString(emptyCaseText)
			continue
		}
		q := d.g.pl.CasePosition(pos, cs)
		fmt.Fprintf(&b, caseRowFormat, d.g.pl.Row(q), d.g.pl.CaseAs(pos, cs), args)
		b.WriteString(d.record(q, caseArgs, cs.Fields, cs.Methods))
		b.WriteString(caseEndText)
	}
	b.WriteString(kindDefaultText)
	return b.String()
}

// record prints a record's or case's fields, then | and its stored results.
func (d *driver) record(pos, args string, fields []*ir.Field, fns []*ir.ExportFn) string {
	var b strings.Builder
	b.WriteString(putOpenBrace)
	for _, f := range fields {
		if f.Input != nil {
			continue
		}
		b.WriteString(d.field(pos, args, f))
		b.WriteString(putSpace)
	}
	first := true
	for _, fn := range fns {
		if fn.Kind == ir.FnTranslated {
			continue
		}
		if first {
			b.WriteString(putBar)
			first = false
		}
		b.WriteString(d.storedFn(pos, args, fn))
		b.WriteString(putSpace)
	}
	b.WriteString(putCloseBrace)
	return b.String()
}

// field prints one field through its getter: an optional one's none as ~ and its value without ?.
func (d *driver) field(pos, args string, f *ir.Field) string {
	t := bare(&f.Type)
	getter := d.g.pl.Getter(pos, f, "")
	switch {
	case t.Kind == types.Never:
		return putNone
	case t.Kind == types.TypeApp:
		return d.dependent(pos, args, f)
	case f.Enc == types.EncBits:
		return d.bits(d.g.pl.FieldPosition(pos, f), getter, args, t, f.Optional)
	}
	return d.slot(t, f.Optional, getter, args, d.g.pl.FieldPosition(pos, f))
}

// slot prints the value a getter of type t returns (through its out parameter when opt).
func (d *driver) slot(t *ir.TypeRef, opt bool, getter, args, q string) string {
	ctype, show := d.typed(t, q)
	if !opt {
		return show(fmt.Sprintf(callFormat, getter, args))
	}
	x := d.fresh(optVar)
	return fmt.Sprintf(optSlotFormat, ctype, x, getter, args, show(x))
}

// typed is a value's C type at position q and the statements printing an expression of it.
func (d *driver) typed(t *ir.TypeRef, q string) (string, func(string) string) {
	t = bare(t)
	c := classOf(t)
	switch {
	case c != nil && c == d.rootClass:
		return recType, func(x string) string { return d.recView(c, x) }
	case c != nil && d.recursive[c.QName()]:
		s := d.g.pl.SegmentPosition(d.root, &d.value.Type, c)
		return d.g.pl.Row(s), func(x string) string { return fmt.Sprintf(rowCallFormat, d.classFn(s, d.g.pl.Row(s), c), x) }
	case c != nil:
		return d.g.pl.Row(q), func(x string) string { return fmt.Sprintf(rowCallFormat, d.classFn(q, d.g.pl.Row(q), c), x) }
	case t.Kind == types.Map || t.Kind == types.DepMap:
		return mapType, func(x string) string { return d.coll(q, t, x) }
	case containedKinds[t.Kind]:
		return listType, func(x string) string { return d.coll(q, t, x) }
	}
	return d.leafType(t), func(x string) string { return d.leaf(t, x) }
}

// coll prints a collection handle h at position q, then walks it with its cursor and probes its misses (CS-14, CT-13).
func (d *driver) coll(q string, t *ir.TypeRef, h string) string {
	l, i := d.fresh(listVar), d.fresh(indexVar)
	at := func(word string) string { return d.g.pl.Accessor(q, word) }
	handle := handleArgs(l)
	var b strings.Builder
	fmt.Fprintf(&b, handleDeclFormat, handleType(t), l, h, i)
	b.WriteString(d.capture(q, t, l))
	switch t.Kind {
	case types.Map, types.DepMap:
		fmt.Fprintf(&b, loopFormat, mapOpen, i, at(cruntime.CLen), handle)
		b.WriteString(d.pair(q, t, handle, i, cruntime.CReadValueAt))
		b.WriteString(d.mapCheck(q, handle, i))
	case types.Table:
		fmt.Fprintf(&b, loopFormat, tableOpen, i, at(cruntime.CLen), handle)
		b.WriteString(d.leaf(&ir.TypeRef{Kind: types.String}, fmt.Sprintf(callFormat, at(cruntime.CKey), handle+argSep+i)))
		fmt.Fprintf(&b, retiredFormat, at(cruntime.CRetired), handle+argSep+i)
		b.WriteString(d.elem(q, t.Elem, at(cruntime.CAt), handle+argSep+i, cruntime.CReadAt))
		key := fmt.Sprintf(callFormat, at(cruntime.CKey), joinArgs(handle, i))
		fmt.Fprintf(&b, indexFindFormat, at(cruntime.CFind), joinArgs(handle, key), i)
	default:
		fmt.Fprintf(&b, loopFormat, listOpen, i, at(cruntime.CLen), handle)
		b.WriteString(d.elem(q, t.Elem, at(cruntime.CAt), handle+argSep+i, cruntime.CReadAt))
		if t.KeyedBy != nil {
			b.WriteString(d.keyedCheck(q, t, fmt.Sprintf(callFormat, at(cruntime.CAt), handle+argSep+i), l, i))
		}
	}
	b.WriteString(elemEndText)
	b.WriteString(d.cursorCheck(q, t, l))
	b.WriteString(d.collMisses(q, t, handle))
	b.WriteString(blockCloseLine)
	return b.String()
}

// pair prints a map pair at index i: its key, =, its value, a record value also through readWord (CS-14).
func (d *driver) pair(q string, t *ir.TypeRef, handle, i, readWord string) string {
	at := func(word string) string { return d.g.pl.Accessor(q, word) }
	_, showKey := d.typed(t.Key, "")
	return showKey(fmt.Sprintf(callFormat, at(cruntime.CKeyAt), joinArgs(handle, i))) + putEquals +
		d.elem(q, t.Elem, at(cruntime.CValueAt), joinArgs(handle, i), readWord)
}

// handleArgs are the leading arguments of a call on a handle l: the container, then l.
func handleArgs(l string) string { return selfName + argSep + l }

// handleType is a collection handle's C type (CS-14).
func handleType(t *ir.TypeRef) string {
	if t.Kind == types.Map || t.Kind == types.DepMap {
		return mapType
	}
	return listType
}

// elem prints an element (or a map's value) of type e through its accessor at args: an optional one as ~ or ?value, a
// dependent one as D and its arm through At<Branch>; a record or variant one is also read through its ReadAt word (CT-03).
func (d *driver) elem(q string, e *ir.TypeRef, accessor, args, readWord string) string {
	if e.Kind == types.TypeApp {
		return d.depElem(q, e, args)
	}
	pos := q
	if classOf(bare(e)) == nil && containedKinds[bare(e).Kind] {
		pos = d.g.pl.ElemPosition(q)
	}
	ctype, show := d.typed(e, pos)
	if e.Kind != types.Optional {
		row := fmt.Sprintf(callFormat, accessor, args)
		return show(row) + d.readAt(q, e, row, readWord, args)
	}
	x := d.fresh(optVar)
	return fmt.Sprintf(optElemFormat, ctype, x, accessor, args, show(x)) + d.optReadAt(q, e, accessor, readWord, args)
}

// depElem prints a dependent element: the arm whose At<Branch> holds.
func (d *driver) depElem(q string, e *ir.TypeRef, args string) string {
	dep, ok := e.Named.(*ir.Dependent)
	if !ok {
		d.malformed(q)
		return ""
	}
	var b strings.Builder
	b.WriteString(blockOpenLine)
	for i, br := range dep.Branches {
		if br.Type.Kind == types.Never {
			continue
		}
		x := d.fresh(armVar)
		ctype, show := d.typed(&br.Type, "")
		fmt.Fprintf(&b, armElemFormat, ctype, x, d.g.pl.AtBranch(q, br), args, i, show(x))
	}
	b.WriteString(blockCloseLine)
	return b.String()
}

// dependent prints a dependent field: D, its branch and the arm's value, ~ when absent.
func (d *driver) dependent(pos, args string, f *ir.Field) string {
	dep, ok := f.Type.Named.(*ir.Dependent)
	if !ok {
		d.malformed(f.Name)
		return ""
	}
	var b strings.Builder
	br := d.fresh(branchVar)
	branch := d.g.pl.Getter(pos, f, cruntime.CBranch)
	if f.Optional {
		fmt.Fprintf(&b, optBranchFormat, d.branchName(dep), br, branch, args)
	} else {
		fmt.Fprintf(&b, branchFormat, d.branchName(dep), br, branch, args)
	}
	for i, arm := range dep.Branches {
		if arm.Type.Kind == types.Never {
			continue
		}
		x := d.fresh(armVar)
		ctype, show := d.typed(&arm.Type, "")
		fmt.Fprintf(&b, armDumpFormat, i, ctype, x, d.g.pl.Getter(pos, f, ir.BranchAs(arm)), args, show(x))
	}
	b.WriteString(branchDefaultText)
	return b.String()
}

// rootColl prints a value's own rows: a list's elements, a table's entries, a map's pairs; then its misses (CT-13).
func (d *driver) rootColl(root string, t *ir.TypeRef) string {
	at := func(word string) string { return d.g.pl.Accessor(root, word) }
	i := d.fresh(indexVar)
	var b strings.Builder
	fmt.Fprintf(&b, indexDeclFormat, i)
	switch t.Kind {
	case types.Map, types.DepMap:
		fmt.Fprintf(&b, loopFormat, mapOpen, i, at(cruntime.CLen), d.arg(""))
		b.WriteString(d.pair(root, t, d.arg(""), i, ""))
		b.WriteString(d.mapCheck(root, d.arg(""), i))
	case types.Table:
		b.WriteString(d.tableRows(root, t, i))
	default:
		fmt.Fprintf(&b, loopFormat, listOpen, i, at(cruntime.CLen), d.arg(""))
		b.WriteString(d.elem(root, t.Elem, at(cruntime.CAt), d.arg(i), ""))
		if t.KeyedBy != nil {
			b.WriteString(d.keyedCheck(root, t, fmt.Sprintf(callFormat, at(cruntime.CAt), d.arg(i)), "", ""))
		}
	}
	b.WriteString(elemEndText)
	b.WriteString(d.collMisses(root, t, d.arg("")))
	b.WriteString(blockCloseLine)
	return b.String()
}

// tableRows prints a table value's entries: each its key, ! when retired, : and its record, then its lookups (CS-10).
func (d *driver) tableRows(root string, t *ir.TypeRef, i string) string {
	at := func(word string) string { return d.g.pl.Accessor(root, word) }
	r := d.fresh(rowVar)
	var b strings.Builder
	fmt.Fprintf(&b, tableLoopFormat, i, at(cruntime.CLen), d.g.pl.Row(root), r, at(cruntime.CAt))
	b.WriteString(d.leaf(&ir.TypeRef{Kind: types.String}, fmt.Sprintf(rowCallExpr, at(cruntime.CKey), r)))
	fmt.Fprintf(&b, retiredFormat, at(cruntime.CRetired), handleArgs(r))
	if t.Elem == nil {
		d.malformed(root)
		return b.String()
	}
	fmt.Fprintf(&b, rowCallFormat, d.classFn(root, d.g.pl.Row(root), t.Elem.Named), r)
	b.WriteString(d.tableChecks(root, t, r))
	return b.String()
}
