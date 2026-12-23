package clayout

import (
	"fmt"
	"math/bits"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// slotKind is the kind of position a slot is.
type slotKind uint8

// slot is one position of a row type and the columns it fills (CL-03); ordinal numbers it depth first.
type slot struct {
	kind     slotKind
	t        *ir.TypeRef
	opt      bool
	col      *Column
	pres     *Column
	decl     []*ir.Field
	fields   []*slot
	fns      []*slot
	cases    []*slot
	child    *segPlan
	bits     *ir.Enum
	cells    int
	branches []*slot
	branch   *Column
	class    *segPlan
	define   *Column
	ordinal  int
}

// segPlan is a segment and the slots of its rows: elem the element, entry or instance, key a map's key,
// keys and retired a table's, tail the collections whose ends or cells each row finishes.
type segPlan struct {
	seg     *Segment
	index   int
	elem    *slot
	key     *slot
	keys    *Column
	retired *Column
	tail    []*slot
}

// builder builds a value's segments from its type, depth first in declaration order (CL-01).
type builder struct {
	g        *graph
	v        *Value
	plans    []*segPlan
	classes  map[any]*segPlan
	building []ir.Type
	ordinal  int
	held     *heldTables
	noColumn *ir.Field
	encBits  bool
	defines  map[*ir.TypeRef]bool
}

// slotBuilders build a slot per kind of type (DECISIONS 26).
var slotBuilders [types.Error + 1]func(*builder, *segPlan, string, *ir.TypeRef, *recordCtx) (*slot, error)

func init() {
	for _, k := range leafKinds {
		slotBuilders[k] = (*builder).leafSlot
	}
	slotBuilders[types.Record], slotBuilders[types.Variant] = (*builder).classSlot, (*builder).classSlot
	slotBuilders[types.Case] = (*builder).caseSlot
	for _, k := range collKinds {
		slotBuilders[k] = (*builder).collSlot
	}
	slotBuilders[types.TypeApp] = (*builder).depSlot
}

func (b *builder) newSeg(position, class string) *segPlan {
	sp := &segPlan{seg: &Segment{Position: position, Class: class}, index: len(b.plans)}
	b.plans = append(b.plans, sp)
	b.v.Segments = append(b.v.Segments, sp.seg)
	return sp
}

// column adds a column to the segment, in declaration order.
func (sp *segPlan) column(path string, role Role, kind CellKind) *Column {
	c := &Column{Path: path, Role: role, Kind: kind, Elem: elemOf(role, kind), Segment: -1}
	sp.seg.Columns = append(sp.seg.Columns, c)
	return c
}

// elemOf is what a column's getter reads, by its role and its cells (CL-14); a Bool leaf is set by its slot.
func elemOf(role Role, kind CellKind) Elem {
	if e := roleElems[role]; e != ElemCode {
		return e
	}
	return kindElems[kind]
}

// slot is the slot of a position of type t at path in sp's rows, opt when a field's `?` makes it optional;
// ctx is the record whose fields share the row.
func (b *builder) slot(sp *segPlan, path string, t *ir.TypeRef, opt bool, ctx *recordCtx) (*slot, error) {
	if t.Kind == types.Optional && t.Elem != nil {
		return b.slot(sp, path, t.Elem, true, ctx)
	}
	if int(t.Kind) >= len(slotBuilders) || slotBuilders[t.Kind] == nil {
		return nil, fmt.Errorf(fmtAt, ErrKind, t.Kind)
	}
	var pres *Column
	if opt && b.needsPresence(t) {
		pres = sp.column(path, RolePresence, CellCode)
	}
	b.ordinal++
	ordinal := b.ordinal
	s, err := slotBuilders[t.Kind](b, sp, path, t, ctx)
	if err != nil {
		return nil, err
	}
	s.opt, s.pres, s.ordinal = opt, pres, ordinal
	return s, nil
}

// needsPresence reports a position of several columns, whose none a Bool column holds (CL-03, CL-09); a
// leaf, a variant's kind, a row index and a dependent value's branches are absent cells instead.
func (b *builder) needsPresence(t *ir.TypeRef) bool {
	switch t.Kind {
	case types.Record:
		return !b.g.recursive(t.Named)
	case types.Case, types.List, types.Map, types.DepMap, types.Table:
		return true
	default:
		return false
	}
}

// leafSlot is a leaf's column; a ref into a table C holds the rows of records that table's entries (CL-04).
func (b *builder) leafSlot(sp *segPlan, path string, t *ir.TypeRef, _ *recordCtx) (*slot, error) {
	if t.Kind == types.LitUnion && !unionBase(t) {
		return nil, fmt.Errorf(fmtAt, ErrKind, t.Kind)
	}
	if s := b.heldRef(sp, path, t); s != nil {
		return s, nil
	}
	c := sp.column(path, RoleValue, cellKind(t))
	c.signed = signedLeaf(t)
	if t.Kind == types.Bool {
		c.Elem = ElemBool
	}
	// A @codes enum, or a ref held by one, is stored by its position, never dictionary-coded, and read as the composed
	// step of a coded ref: its position, then its code table (DECISIONS 751 (4), 737).
	key := keyOrSelf(t)
	if en, ok := key.Named.(*ir.Enum); ok && key.Kind == types.Enum && en.Codes != nil {
		c.noDict, c.Elem = true, ElemCodedRef
	}
	if en := foreignCodes(b.held.p, key); en != nil { // its code, not its position (DECISIONS 754 (3))
		c.signed, c.Elem = en.Codes.Signed, ElemCode
	}
	s := &slot{kind: slotLeaf, t: t, col: c}
	if b.defines[t] {
		s.define = sp.column(path, RoleDefine, CellCode)
		s.define.signed = true
	}
	return s, nil
}

// heldRef is a ref's slot held by entry position, or by its code into another package's coded table (CL-04;
// DECISIONS 753 (1)); nil for any other leaf.
func (b *builder) heldRef(sp *segPlan, path string, t *ir.TypeRef) *slot {
	if t.Kind != types.Ref {
		return nil
	}
	if keys, index, held := b.held.entries(t); held {
		c := sp.column(path, RoleValue, CellCode)
		c.Entries, c.index, c.coded = keys, index, codedSet(t)
		c.noDict = c.coded != nil
		if c.coded != nil {
			c.Elem = ElemCodedRef
		}
		return &slot{kind: slotLeaf, t: t, col: c}
	}
	if set := b.held.foreignCoded(t); set != nil {
		c := sp.column(path, RoleValue, CellCode)
		c.codes, c.signed = set, set.Signed
		return &slot{kind: slotLeaf, t: t, col: c}
	}
	return nil
}

// keyOrSelf is a ref's key type, else t.
func keyOrSelf(t *ir.TypeRef) *ir.TypeRef {
	if t.Kind == types.Ref {
		return keyType(t)
	}
	return t
}

// carry marks the ref whose define value a field's getters and view read, a column beside its key (CS-15, CS-20;
// DECISIONS 750 (6)): a ref D field's own, the elements of a non-keyed list field of non-optional ref D; a [ref D?]
// list, a map and a nested list hold keys only.
func (b *builder) carry(t *ir.TypeRef) {
	switch {
	case ir.DefineTarget(*t) == nil:
	case t.Kind == types.List:
		b.defines[t.Elem] = true
	default:
		b.defines[t] = true
	}
}

// codedSet is the coded table a ref held by entry position names, nil for a ref into a table that is not coded.
func codedSet(t *ir.TypeRef) *ir.IDSet {
	if t.Coded != nil {
		return t.Coded
	}
	return ir.RefLeaf(*t).Coded
}

// signedLeaf reports a leaf whose codes are two's-complement values (CL-04): a signed integer, a Duration,
// a ref held by a signed integer key.
func signedLeaf(t *ir.TypeRef) bool {
	if t.Kind == types.Ref {
		t = keyType(t)
	}
	return t.Kind == types.Duration || t.Kind == types.Int && t.Signed
}

// unionBase reports a literal union whose values have a wire string: over a String, an enum, or a ref whose key is a string on the wire.
func unionBase(t *ir.TypeRef) bool {
	return t.Elem != nil && slices.Contains(unionBases, t.Elem.Kind) && (t.Elem.Kind != types.Ref || ir.UnionRef(*t) != nil)
}

// cellKind is what a leaf of type t codes (CL-04), a ref by its key.
func cellKind(t *ir.TypeRef) CellKind {
	switch {
	case t.Kind == types.Float && t.Bits == float32Bits:
		return CellFloat32
	case t.Kind == types.Float:
		return CellFloat64
	case t.Kind == types.String, t.Kind == types.LitUnion:
		return CellString
	case t.Kind == types.Ref && keyType(t).Kind == types.String:
		return CellString
	}
	return CellCode
}

// classSlot is a recursive class's row index into its segment (CL-02), or a record or variant flattened.
func (b *builder) classSlot(sp *segPlan, path string, t *ir.TypeRef, _ *recordCtx) (*slot, error) {
	if t.Named == nil {
		return nil, fmt.Errorf(fmtAt, ErrKind, whyNamed)
	}
	if b.g.recursive(t.Named) {
		s := &slot{kind: slotRow, t: t, col: sp.column(path, RoleRow, CellCode)}
		cp, err := b.classPlan(t.Named)
		if err != nil {
			return nil, err
		}
		s.class, s.col.Segment = cp, cp.index
		return s, nil
	}
	if slices.Contains(b.building, t.Named) {
		return nil, fmt.Errorf(fmtAt, ErrCycle, t.Named.QName())
	}
	b.building = append(b.building, t.Named)
	defer func() { b.building = b.building[:len(b.building)-1] }()
	return b.body(sp, path, t)
}

// body is a record's or variant's slot, its fields flattened into sp's rows.
func (b *builder) body(sp *segPlan, path string, t *ir.TypeRef) (*slot, error) {
	switch x := t.Named.(type) {
	case *ir.Record:
		return b.record(sp, path, t, x.Fields, x.Methods)
	case *ir.Variant:
		return b.variant(sp, path, t, x)
	}
	return nil, fmt.Errorf(fmtAt, ErrKind, t.Kind)
}

// classPlan is the segment of recursive class c in this value, made when first met (CL-02 Positions).
func (b *builder) classPlan(c ir.Type) (*segPlan, error) {
	if cp := b.classes[c]; cp != nil {
		return cp, nil
	}
	cp := b.newSeg(b.v.Name+sepClass+className(c), c.QName())
	b.classes[c] = cp
	elem, err := b.body(cp, "", &ir.TypeRef{Kind: c2kind(c), Named: c})
	cp.elem = elem
	return cp, err
}

func className(c ir.Type) string {
	switch x := c.(type) {
	case *ir.Record:
		return x.Name
	case *ir.Variant:
		return x.Name
	}
	return c.QName()
}

func c2kind(c ir.Type) types.Kind {
	if _, ok := c.(*ir.Variant); ok {
		return types.Variant
	}
	return types.Record
}

func (b *builder) caseSlot(sp *segPlan, path string, t *ir.TypeRef, _ *recordCtx) (*slot, error) {
	if t.Case == nil {
		return nil, fmt.Errorf(fmtAt, ErrKind, t.Kind)
	}
	return b.record(sp, path, t, t.Case.Fields, t.Case.Methods)
}

// record is a record's or case's slot: its fields (an input and a Never? nil), then its stored fns, a lookup's D cells per row a child segment (CL-01).
func (b *builder) record(sp *segPlan, path string, t *ir.TypeRef, fields []*ir.Field, fns []*ir.ExportFn) (*slot, error) {
	s := &slot{kind: slotRecord, t: t, decl: fields}
	ctx := &recordCtx{rec: s}
	for _, f := range fields {
		var fs *slot
		// An input field has no value (C refuses its package, CODEGEN.md §8a.9), nor a Never? field (DECISIONS 780 (4)); a coded table's code field is its id's code table.
		if f.Input == nil && f.Type.Kind != types.Never && f != b.noColumn {
			var err error
			b.encBits = f.Enc == types.EncBits
			b.carry(&f.Type)
			fs, err = b.slot(sp, join(path, f.Name), &f.Type, f.Optional, ctx)
			if b.encBits = false; err != nil {
				return nil, err
			}
		}
		s.fields = append(s.fields, fs)
	}
	for _, fn := range stored(fns) {
		fs, err := b.storedSlot(sp, join(path, fn.Name+callMark), fn)
		if err != nil {
			return nil, err
		}
		s.fns = append(s.fns, fs)
	}
	return s, nil
}

func (b *builder) storedSlot(sp *segPlan, path string, fn *ir.ExportFn) (*slot, error) {
	if len(fn.Params) == 0 {
		return b.slot(sp, path, &fn.Result, false, nil)
	}
	cells := 1
	for _, d := range fn.Domains {
		cells *= len(d)
	}
	if len(fn.Domains) != len(fn.Params) || cells == 0 {
		return nil, fmt.Errorf(fmtAt, ErrValue, whyDomain)
	}
	child := b.newSeg(childPosition(sp, path), "")
	elem, err := b.slot(child, "", &fn.Result, false, nil)
	if err != nil {
		return nil, err
	}
	child.elem = elem
	s := &slot{kind: slotCells, t: &fn.Result, child: child, cells: cells}
	sp.tail = append(sp.tail, s)
	return s, nil
}

// variant is a variant position: its kind column, then every case's fields under its guard (CL-03).
func (b *builder) variant(sp *segPlan, path string, t *ir.TypeRef, v *ir.Variant) (*slot, error) {
	s := &slot{kind: slotVariant, t: t, col: sp.column(path, RoleKind, CellCode)}
	for _, c := range v.Cases {
		cs, err := b.record(sp, join(path, c.Name), t, c.Fields, c.Methods)
		if err != nil {
			return nil, err
		}
		s.cases = append(s.cases, cs)
	}
	return s, nil
}

// collSlot is a list, keyed list, table field or map: an ends column and a child segment of its elements (CL-01, CL-09).
func (b *builder) collSlot(sp *segPlan, path string, t *ir.TypeRef, _ *recordCtx) (*slot, error) {
	if t.Elem == nil {
		return nil, fmt.Errorf(fmtAt, ErrKind, t.Kind)
	}
	s := &slot{kind: slotColl, t: t, col: sp.column(path, RoleEnds, CellCode)}
	if en := bitsEnum(t); en != nil && b.encBits {
		s.bits, s.col.mask = en, &Column{Path: path, Role: RoleMask, Kind: CellCode, Elem: ElemMask, Segment: -1}
	}
	b.encBits = false
	child := b.newSeg(childPosition(sp, path), "")
	s.child, s.col.Segment = child, child.index
	sp.tail = append(sp.tail, s)
	err := b.rows(child, t)
	if child.seg.find != nil {
		child.seg.find.name, child.seg.find.ends = path, s.col
	}
	return s, err
}

// bitsEnum is the enum of a list whose every member's code is a single bit of the code's width, which CL-10
// may store as masks: a signed narrow enum's sign-bit member is that bit, as the wire's mask holds it.
func bitsEnum(t *ir.TypeRef) *ir.Enum {
	if t.Kind != types.List || t.Elem == nil || t.Elem.Kind != types.Enum {
		return nil
	}
	en, ok := t.Elem.Named.(*ir.Enum)
	if !ok || en.Codes == nil {
		return nil
	}
	for _, m := range en.Members {
		if bits.OnesCount64(codeBits(en, m.Code)) != 1 {
			return nil
		}
	}
	return en
}

// codeBits is a member's code as an unsigned integer of its enum's code width.
func codeBits(en *ir.Enum, code int64) uint64 {
	if w := en.Codes.Bits; w > 0 && w < bitsPerWord {
		return twos(code) & (uint64(1)<<w - 1)
	}
	return twos(code)
}

// rows fills sp's row slots for the elements of a collection of type t.
func (b *builder) rows(sp *segPlan, t *ir.TypeRef) error {
	var err error
	switch t.Kind {
	case types.Map, types.DepMap:
		if t.Key == nil {
			return fmt.Errorf(fmtAt, ErrKind, t.Kind)
		}
		if sp.key, err = b.slot(sp, keyMark, t.Key, false, nil); err != nil {
			return err
		}
		sp.seg.find = &findPlan{path: keyMark, role: RoleValue}
		sp.elem, err = b.slot(sp, valueMark, t.Elem, false, nil)
		return err
	case types.Table:
		sp.keys = sp.column("", RoleKey, CellString)
		sp.retired = sp.column("", RoleRetired, CellCode)
		sp.seg.find = &findPlan{role: RoleKey}
	default:
		if t.KeyedBy != nil {
			sp.seg.find = &findPlan{path: t.KeyedBy.Name, role: RoleValue}
		}
		if e := t.Elem; t.Kind == types.List && e != nil && e.Kind == types.TypeApp {
			b.defines[e] = true // a dependent list element's ref D arms carry their values (DECISIONS 752 (3))
		}
	}
	sp.elem, err = b.slot(sp, "", t.Elem, false, nil)
	return err
}

// depSlot is a dependent value: its branch column unless the row holds its discriminant, then its branches (CL-03).
func (b *builder) depSlot(sp *segPlan, path string, t *ir.TypeRef, ctx *recordCtx) (*slot, error) {
	d, ok := t.Named.(*ir.Dependent)
	if !ok {
		return nil, fmt.Errorf(fmtAt, ErrKind, t.Kind)
	}
	s := &slot{kind: slotDep, t: t}
	if !ctx.holdsDisc(t) {
		s.branch = sp.column(path, RoleBranch, CellCode)
	}
	for _, br := range d.Branches {
		if (ctx != nil || b.defines[t]) && ir.DefinesRef(br.Type) {
			b.defines[&br.Type] = true // a dependent field's arm of type ref D carries its value (CS-13, CS-20)
		}
		bs, err := b.slot(sp, join(path, br.Name), &br.Type, false, nil)
		if err != nil {
			return nil, err
		}
		s.branches = append(s.branches, bs)
	}
	return s, nil
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + sepField + name
}

// childPosition is the position of the child segment of a collection at path in sp's rows.
func childPosition(sp *segPlan, path string) string {
	if path == "" {
		path = elemMark
	}
	return sp.seg.Position + sepField + path
}
