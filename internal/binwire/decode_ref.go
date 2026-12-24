package binwire

import (
	"fmt"
	"slices"
	"sort"
	"strconv"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// ref is a ref's key at its chain's leaf (BINARY.md §4.9): a coded table's code, within its code type (`intRange`) then held by a member (`unknownValue`), else the key; then, coded or not, a key the held set lacks for the table the chain ends at, or for the ref's own target, is `unknownValue` (heldLacks), and only then a ref into the file's own value finds its key in the key column, and one into a collection the reader holds of another file in that collection (Reader.Across; its own target alone, never the one its chain ends at), else `noEntry`: the order a coded ref has (§6.3, DECISIONS 689). Other refs are not looked up.
func (d *decoder) ref(t *ir.TypeRef) (Node, error) {
	defer d.restoreBig(d.refBig(t))
	at := d.cur.pos
	leaf := ir.RefLeaf(*t)
	node, err := d.refKey(leaf)
	if err != nil {
		return Node{}, err
	}
	key := refKeyWire(t, node)
	if (d.heldLacks(&leaf, key) || d.heldLacks(t, key)) && kept(vUnknownValue) {
		return Node{}, refuseAt(vUnknownValue, int64(at), d.site.text(), key)
	}
	if (d.selfRef(t) && !d.hasKey(node) || d.lacks(d.across, t, key)) && kept(vNoEntry) {
		return Node{}, refuseAt(vNoEntry, int64(at), d.site.text(), key)
	}
	return node, nil
}

// refKey is the node of a ref whose chain ends at leaf: a coded ref's code and entry key, else its key.
func (d *decoder) refKey(leaf ir.TypeRef) (Node, error) {
	if leaf.Coded != nil {
		return d.codedRef(leaf.Coded)
	}
	if leaf.Key == nil {
		return Node{}, fmt.Errorf(fmtKind, ErrInternal, leaf.Kind)
	}
	k, err := d.keyValue(leaf.Key)
	if err != nil {
		return Node{}, err
	}
	return Node{form: formRef, kids: []Node{k}}, nil
}

// refKeyWire is the wire text of the key a ref node of type t holds (BINARY.md §6.5, WIRE.md §5.9): a coded ref's entry key, a String, an enum member's wire or, under @json(codes), its code, an integer's decimal.
func refKeyWire(t *ir.TypeRef, node Node) string {
	kt := ir.RefLeaf(*t).Key
	if kt == nil {
		kt = t
	}
	return keyWire(kt, node.kids[0])
}

// heldLacks reports a key the held set lacks for the table a ref of type t names: false for a ref into a load.defines table outside a value a define value getter reads (CODEGEN.md §5.8).
func (d *decoder) heldLacks(t *ir.TypeRef, key string) bool {
	return (d.define || !ir.DefinesRef(*t)) && d.lacks(d.held, t, key)
}

// lacks reports a key that set lacks for the collection a ref of type t names itself, `<package>.<let>`: false when set does not name it, for a ref through a `let` path, and for one into the file's own value, whose key column alone holds its keys (BINARY.md §6.3).
func (d *decoder) lacks(set Held, t *ir.TypeRef, key string) bool {
	r := t.Ref
	if r == nil || r.Value == "" || len(r.Path) > 0 || d.selfRef(t) {
		return false
	}
	keys, ok := set[qualified(r.Pkg, r.Value)]
	return ok && !keys[key]
}

// keyWire is a key's JSON wire text (WIRE.md §5.9): a String, an enum member's wire or, under @json(codes), its code, an integer's decimal.
func keyWire(kt *ir.TypeRef, n Node) string {
	if s, ok := wireText(kt, n); ok {
		return s
	}
	if en, ok := kt.Named.(*ir.Enum); ok && n.form == formEnum && n.n >= 0 && n.n < int64(len(en.Members)) {
		return strconv.FormatInt(en.Members[n.n].Code, decimalBase)
	}
	return strconv.FormatInt(n.n, decimalBase)
}

// codedRef is a ref into a coded table: its code, svarint for a signed code type, then a member's (BINARY.md §6.3).
func (d *decoder) codedRef(set *ir.IDSet) (Node, error) {
	code, at, err := d.codeItem(set)
	if err != nil {
		return Node{}, err
	}
	i := slices.Index(set.Codes, code)
	if (i < 0 || i >= len(set.Keys)) && kept(vUnknownValue) {
		return Node{}, refuseAt(vUnknownValue, int64(at), d.site.text(), strconv.FormatInt(code, decimalBase))
	}
	node := Node{form: formRef, elem: elemCoded, n: code, kids: []Node{{form: formStr, s: set.Keys[i]}}}
	d.noteNode(at, node)
	return node, nil
}

// codeItem is a code of set's code type, `intRange` outside it.
func (d *decoder) codeItem(set *ir.IDSet) (int64, int, error) {
	b := types.Basic{K: types.Int, Bits: set.Bits, Signed: set.Signed}
	lo, hi, _ := b.Limits()
	return d.intItem(set.Signed, lo, hi, b.String())
}

// keyValue is a key of type kt, a String, an integer or an enum's ordinal, with its own checks.
func (d *decoder) keyValue(kt *ir.TypeRef) (Node, error) {
	if kt.Kind != types.String && kt.Kind != types.Int && kt.Kind != types.Enum {
		return Node{}, fmt.Errorf(fmtKind, ErrInternal, kt.Kind)
	}
	key := *kt
	key.Range = nil
	return d.value(&key)
}

// selfRef reports a ref into the value the file holds, whose keys its key column holds.
func (d *decoder) selfRef(t *ir.TypeRef) bool {
	r := t.Ref
	return r != nil && (d.kind == KindKeyed || d.kind == KindTable) && r.Value == d.v.Name && r.Pkg == d.home
}

// hasKey reports a key the key column holds, by binary search over the order (BINARY.md §5.5).
func (d *decoder) hasKey(n Node) bool {
	k, ok := nodeKey(n)
	if !ok {
		return false
	}
	i := sort.Search(len(d.order), func(i int) bool { return compareKeys(d.col.keys[d.order[i]], k) >= 0 })
	return i < len(d.order) && compareKeys(d.col.keys[d.order[i]], k) == 0
}

// keyText is a key's Canon text, as a value.Key holds it: a String, a decimal integer, an enum member's name.
func keyText(n Node, kt *ir.TypeRef) string {
	if n.form == formStr {
		return n.s
	}
	if en, ok := kt.Named.(*ir.Enum); ok && n.form == formEnum && n.n >= 0 && n.n < int64(len(en.Members)) {
		return en.Members[n.n].Name
	}
	return strconv.FormatInt(n.n, decimalBase)
}

// union is a literal union: a selector at most its literal count (`selector`), then for 0 its base, refused `literal` when its wire is a string equal to a literal (BINARY.md §4.10); the base adds no level.
func (d *decoder) union(t *ir.TypeRef) (Node, error) {
	sel, at, err := d.ordinal(len(t.Literals)+1, vSelector, t)
	d.noteItem(at, lsSelector, sel)
	if err != nil || sel > 0 {
		return scalar(formUnion, sel), err
	}
	base, err := d.value(t.Elem)
	if err != nil {
		return Node{}, err
	}
	if s, ok := wireText(t.Elem, base); ok && slices.Contains(t.Literals, s) && kept(vLiteral) {
		return Node{}, refuseAt(vLiteral, int64(at), typeText(TypeName(t)))
	}
	return Node{form: formUnion, kids: []Node{base}}, nil
}

// wireText is a base value's JSON wire when it is a string: a String's text, an enum member's wire without @json(codes), a ref's key at its chain's leaf when that is one of these (TYPES.md §13.2, WIRE.md §5.9).
func wireText(t *ir.TypeRef, n Node) (string, bool) {
	if n.form == formRef && len(n.kids) > 0 {
		if leaf := ir.RefLeaf(*t); leaf.Key != nil {
			t = leaf.Key
		}
		n = n.kids[0]
	}
	if n.form == formStr {
		return n.s, true
	}
	if en, ok := t.Named.(*ir.Enum); ok && n.form == formEnum && !en.JSONCodes && n.n < int64(len(en.Members)) {
		return en.Members[n.n].Wire, true
	}
	return "", false
}

// atDefine notes whether a value of type t, a field's or a dependent arm's, is one a define value getter reads: a ref into a load.defines table, or a list of them (CODEGEN.md §5.8, §5.6); it returns the previous note.
func (d *decoder) atDefine(t ir.TypeRef) bool {
	outer := d.define
	d.define = ir.DefineTarget(t) != nil
	return outer
}

// dependent is the uvarint of its discriminant's member, naming an arm that holds a value (`arm`), then the value as that arm's type, one level below (BINARY.md §4.11), its refs into a load.defines table looked up when it is one or a list of them (CODEGEN.md §5.6, §5.8). The node holds the arm's index among the arms that are not Never, the value and the tag.
func (d *decoder) dependent(t *ir.TypeRef) (Node, error) {
	dep, ok := t.Named.(*ir.Dependent)
	if !ok {
		return Node{}, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	u, at, err := d.cur.uvarint()
	m := toInt64(u)
	if err == nil && (m >= int64(len(dep.ByMember)) || dep.ByMember[m] < 0 || dep.ByMember[m] >= len(dep.Branches)) && kept(vArm) {
		err = refuseAt(vArm, int64(at), u, typeText(TypeName(t)))
	}
	d.noteItem(at, lsTag, m)
	if err != nil {
		return Node{}, err
	}
	path, inside := d.fieldPath(t.Args, dep.DiscParam)
	if nones := d.insidePaths(t.Args); inside || len(nones) > 0 {
		r := depRead{dep: dep, disc: inside, nones: nones, at: at, m: m, where: d.where()}
		if inside {
			r.path = append(path, dep.DiscPath...)
		}
		d.deps = append(d.deps, r)
	}
	b := dep.ByMember[m]
	d.binds = append(d.binds, t.Args)
	outer := d.atDefine(dep.Branches[b].Type)
	v, err := d.child(&dep.Branches[b].Type, step{index: noIndex})
	d.binds, d.define = d.binds[:len(d.binds)-1], outer
	return Node{form: formDep, n: int64(b), kids: []Node{v, scalar(formInt, m)}}, err
}

// depRead is a value read in the current record whose type reads arguments in it (BINARY.md §6.3): a dependent value's type, whether its discriminant is a path in it and that path, the paths of its arguments in it (a dependent's, or the sources an expansion is Never by when one reads none), its first byte (a tag's, or the bit area's or bit set's of a Bool), the tag and its site.
type depRead struct {
	dep   *ir.Dependent
	disc  bool
	path  []string
	nones [][]string
	at    int
	m     int64
	where site
}

// noteNoneArgs records a value at its first byte at whose type srcs, read in the current record, make Never when one reads none (TYPES.md §11.6, BINARY.md §6.3): judged with the record, after its fields.
func (d *decoder) noteNoneArgs(srcs []*ir.Source, at int) {
	if nones := d.insidePaths(srcs); len(nones) > 0 {
		d.deps = append(d.deps, depRead{nones: nones, at: at, where: d.where()})
	}
}

// insidePaths are the wire paths in the current record that the sources read, in order, those leaving it left out.
func (d *decoder) insidePaths(srcs []*ir.Source) [][]string {
	var out [][]string
	for i := range srcs {
		if path, inside := d.fieldPath(srcs, i); inside {
			out = append(out, path)
		}
	}
	return out
}

// where is the current site, its levels its own.
func (d *decoder) where() site {
	return site{owner: d.site.owner, field: d.site.field, levels: slices.Clone(d.site.levels)}
}

// fieldPath is pathIn of argument i of args in the current record.
func (d *decoder) fieldPath(args []*ir.Source, i int) ([]string, bool) {
	return pathIn(d.binds, args, i)
}

// pathIn is the wire path in the current record that argument i of args reads (BINARY.md §6.3), binds the arguments of the dependents enclosing it in that record, innermost last: an `ArgField` source's own; an `ArgParam` source, a parameter of the type function whose arm holds the value, followed through the enclosing dependent's arguments to theirs; a record parameter, a map key or no binding is not one.
func pathIn(binds [][]*ir.Source, args []*ir.Source, i int) ([]string, bool) {
	var path []string
	for level := len(binds); i >= 0 && i < len(args); {
		s := args[i]
		path = append(slices.Clone(s.WirePath), path...)
		if s.From == types.ArgField {
			return path, true
		}
		if s.From != types.ArgParam || level == 0 {
			break
		}
		level--
		args, i = binds[level], s.Param
	}
	return nil, false
}

// armsMatch judges, in encoding order, each value the record's fields and stored fns hold whose type reads arguments inside this record (BINARY.md §6.3): a path across a ref is not consulted.
func (d *decoder) armsMatch(c classOf, node Node) error {
	for _, r := range d.deps {
		if err := r.judge(c.fields, node); err != nil {
			return err
		}
	}
	return nil
}

// judge is r's refusal in its record node: `noneArg` when one of its arguments reads none, which makes its type Never (TYPES.md §11.6), then `armMismatch` at a dependent value's tag when it differs from the member its discriminant holds.
func (r depRead) judge(fields []*ir.Field, node Node) error {
	for _, p := range r.nones {
		if arg, inside := nodeAt(fields, node, p); inside && arg.form == formNone && kept(vNoneArg) {
			return refuseAt(vNoneArg, int64(r.at), r.where.text())
		}
	}
	if !r.disc {
		return nil
	}
	if disc, inside := discOf(fields, node, r.path); inside && disc.n != r.m && kept(vArmMismatch) {
		return refuseAt(vArmMismatch, int64(r.at), r.where.text(), memberName(r.dep, disc))
	}
	return nil
}

// discOf is the enum or Bool node at the wire path segs from a record node with these fields (nodeAt); inside is false
// for any other node.
func discOf(fields []*ir.Field, n Node, segs []string) (Node, bool) {
	n, inside := nodeAt(fields, n, segs)
	return n, inside && (n.form == formEnum || n.form == formBool)
}

// nodeAt is the node at the wire path segs from a record node with these fields, through records only; inside is
// false when the path crosses a ref, a variant or none.
func nodeAt(fields []*ir.Field, n Node, segs []string) (Node, bool) {
	for len(segs) > 0 {
		f, at := wireFieldOf(fields, segs)
		if f == nil || n.form != formRecord || at >= int(n.n) {
			return Node{}, false
		}
		n, segs = n.kids[at], segs[len(f.WirePath):]
		if len(segs) == 0 {
			break
		}
		rec, ok := f.Type.Named.(*ir.Record)
		if !ok {
			return Node{}, false
		}
		fields = rec.Fields
	}
	return n, true
}

// wireFieldOf is the non-input field whose wire path starts segs and its index among the non-input fields.
func wireFieldOf(fields []*ir.Field, segs []string) (*ir.Field, int) {
	at := 0
	for _, f := range fields {
		if f.Input != nil {
			continue
		}
		if n := len(f.WirePath); n > 0 && n <= len(segs) && slices.Equal(f.WirePath, segs[:n]) {
			return f, at
		}
		at++
	}
	return nil, 0
}

// memberName is the name of the discriminant member a node holds: an enum member's, or false or true.
func memberName(dep *ir.Dependent, disc Node) string {
	if en, ok := dep.Disc.Named.(*ir.Enum); ok && disc.n >= 0 && disc.n < int64(len(en.Members)) {
		return en.Members[disc.n].Name
	}
	return strconv.FormatBool(disc.n == 1)
}
