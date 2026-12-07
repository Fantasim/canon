package binwire

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// record is a record value, its fields and stored results from the node.
func (b *rebuilt) record(t *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	rec, ok := t.Named.(*ir.Record)
	if !ok {
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	var fields []*types.Field
	var methods []*types.Method
	switch r := tt.Base().(type) {
	case *types.RecordType:
		fields, methods = r.Fields, r.Methods
	case *types.AppliedRecord:
		fields, methods = r.Rec.Fields, r.Rec.Methods
	}
	return b.class(classTypes{rec.Fields, rec.Methods, fields, methods}, tt, n)
}

// variant is its case's record value.
func (b *rebuilt) variant(t *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	iv, ok := t.Named.(*ir.Variant)
	vt, isVariant := tt.Base().(*types.VariantType)
	if !ok || !isVariant || n.form != formVariant || n.n < 0 || n.n >= int64(len(iv.Cases)) || len(vt.Cases) != len(iv.Cases) {
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	ic, c := iv.Cases[n.n], vt.Cases[n.n]
	return b.class(classTypes{ic.Fields, ic.Methods, c.Fields, c.Methods}, c, n.kids[0])
}

// caseValue is a value of a case type.
func (b *rebuilt) caseValue(t *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	c, ok := tt.Base().(*types.CaseType)
	if !ok || t.Case == nil {
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	return b.class(classTypes{t.Case.Fields, t.Case.Methods, c.Fields, c.Methods}, c, n)
}

// classTypes are a record's or case's IR fields and fns and the Canon fields and methods they mirror.
type classTypes struct {
	fields  []*ir.Field
	fns     []*ir.ExportFn
	tfields []*types.Field
	methods []*types.Method
}

// class is a record value of type tt: an input field nil, every other from its node, the stored results recorded as
// its `$` keys.
func (b *rebuilt) class(c classTypes, tt types.Type, n Node) (*value.Record, error) {
	if n.form != formRecord || len(c.tfields) != len(c.fields) {
		return nil, fmt.Errorf(fmtValue, ErrInternal, tt, n.form)
	}
	r := &value.Record{T: tt, Fields: make([]value.Value, len(c.fields))}
	k := 0
	for i, f := range c.fields {
		if f.Input != nil {
			continue
		}
		if k >= int(n.n) {
			return nil, fmt.Errorf(fmtCount, ErrInternal, k, n.n)
		}
		v, err := b.field(f, c.tfields[i], n.kids[k])
		if err != nil {
			return nil, err
		}
		r.Fields[i], k = v, k+1
	}
	stored := storedFns(c.fns)
	if len(stored) == 0 {
		return r, nil
	}
	if len(n.kids) != k+len(stored) {
		return nil, fmt.Errorf(fmtCount, ErrInternal, len(n.kids), k+len(stored))
	}
	ws := make([]wire.Fn, len(stored))
	for j, fn := range stored {
		w, err := b.storedData(fn, methodResult(c.methods, fn.Name), n.kids[k+j])
		if err != nil {
			return nil, err
		}
		ws[j] = w
	}
	b.methods[r] = ws
	return r, nil
}

// field is a field's value: none, a Bool, an `enc=bits` list of members, else the value of its type under its `?`.
func (b *rebuilt) field(f *ir.Field, tf *types.Field, n Node) (value.Value, error) {
	if n.form == formNone {
		return &value.None{T: tf.Type}, nil
	}
	ft := tf.Type
	if f.Optional {
		ft = optBase(ft)
	}
	if f.Enc != types.EncBits {
		return b.value(&f.Type, ft, n)
	}
	l, ok := ft.Base().(*types.ListType)
	en, isEnum := l.Elem.Base().(*types.EnumType)
	if !ok || !isEnum {
		return nil, fmt.Errorf(fmtKind, ErrInternal, f.Type.Kind)
	}
	elems := make([]value.Value, len(n.kids))
	for i, m := range n.kids {
		elems[i] = &value.Member{Enum: en, Index: int(m.n)}
	}
	return &value.List{T: ft, Elems: elems}, nil
}

// optBase is the type under an outer `?`, tt itself without one.
func optBase(tt types.Type) types.Type {
	if o, ok := tt.Base().(*types.OptionalType); ok {
		return o.Elem
	}
	return tt
}

// methodResult is the result type of the method named name, nil for none.
func methodResult(methods []*types.Method, name string) types.Type {
	i := slices.IndexFunc(methods, func(m *types.Method) bool { return m.Name == name })
	if i < 0 || methods[i].Type == nil {
		return nil
	}
	return methods[i].Type.Result
}

// packageResultType is a package fn's result type, read from its stored data, which the IR keeps no type of: its
// result, else a cell that holds a value, else the basic type of its result's kind.
func packageResultType(fn *ir.ExportFn) types.Type {
	if fn.Value != nil {
		return fn.Value.Type()
	}
	if fn.Table != nil {
		for _, c := range fn.Table.Cells {
			if !isNone(c) {
				return c.Type()
			}
		}
	}
	_, base := optionalOf(&fn.Result)
	return types.Basic{K: base.Kind, Bits: base.Bits, Signed: base.Signed}
}

// storedData is a stored fn's data from its node: a result, or a lookup's cells over the build's domains, the cells put back from the file's sorted ref domains into the build's entry order (BINARY.md §4.12).
func (b *rebuilt) storedData(fn *ir.ExportFn, tt types.Type, n Node) (wire.Fn, error) {
	w := wire.Fn{Name: fn.Name}
	_, base := optionalOf(&fn.Result)
	if len(fn.Params) == 0 {
		v, err := b.cell(base, tt, n)
		w.Result = v
		return w, err
	}
	w.Domains = domainsOf(fn)
	if n.form != formLookup || len(w.Domains) != len(fn.Params) {
		return w, fmt.Errorf(fmtAt, ErrInternal, whyDomain)
	}
	perms := make([][]int, len(fn.Params))
	for i, p := range fn.Params {
		_, perm, err := domainKeys(&p.Type, w.Domains[i])
		if err != nil {
			return w, err
		}
		perms[i] = perm
	}
	var cells []value.Value
	var err error
	eachElem(n.kids[len(n.kids)-1], func(c Node) {
		v, cerr := b.cell(base, tt, c)
		if err == nil {
			err = cerr
		}
		cells = append(cells, v)
	})
	if err != nil {
		return w, err
	}
	w.Cells, err = unpermuted(perms, cells)
	return w, err
}

// cell is a stored result or lookup cell: none, or its value as the result type under its `?`.
func (b *rebuilt) cell(base *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	if n.form == formNone {
		return &value.None{T: tt}, nil
	}
	if n.form == formSome {
		n = n.kids[0]
	}
	if tt == nil {
		return nil, fmt.Errorf(fmtKind, ErrInternal, base.Kind)
	}
	return b.value(base, optBase(tt), n)
}

// domainsOf are a lookup's domains in the build's order (ExportFn.Domains), else its stored table's.
func domainsOf(fn *ir.ExportFn) [][]value.Value {
	if len(fn.Domains) == len(fn.Params) {
		return fn.Domains
	}
	if fn.Table != nil {
		return fn.Table.Domains
	}
	for _, in := range fn.Instances {
		if in.Table != nil {
			return in.Table.Domains
		}
	}
	return nil
}

// unpermuted are cells written with domain i's values in perms[i]'s order, put back in the domains' own order.
func unpermuted(perms [][]int, cells []value.Value) ([]value.Value, error) {
	n := 1
	for _, p := range perms {
		n *= len(p)
	}
	if n != len(cells) {
		return nil, fmt.Errorf(fmtCount, ErrInternal, len(cells), n)
	}
	out := make([]value.Value, n)
	at := make([]int, len(perms))
	for i := range cells {
		out[oldIndex(perms, at)] = cells[i]
		next(perms, at)
	}
	return out, nil
}

// mapValue is a map's keys then values, each rebuilt.
func (b *rebuilt) mapValue(t *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	var kt, vt types.Type
	switch m := tt.Base().(type) {
	case *types.MapType:
		kt, vt = m.Key, m.Value
	case *types.DepMapType:
		kt, vt = &types.RefType{Target: m.Coll}, m.Value
	default:
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	count := int(n.n)
	keys := make([]value.Value, count)
	for i := range count {
		k, err := b.value(t.Key, kt, n.kids[i])
		if err != nil {
			return nil, err
		}
		keys[i] = k
	}
	vals, err := b.elems(t.Elem, vt, Node{form: formList, elem: n.elem, n: n.n, s: n.s, kids: n.kids[count:]})
	return &value.Map{T: tt, Keys: keys, Vals: vals}, err
}

// nestedTable is a table inside a value: its records, each with its key and retired mark.
func (b *rebuilt) nestedTable(t *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	tbl, ok := tt.Base().(*types.TableType)
	if !ok {
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	count, set := int(n.n), []byte(n.s)
	retired := make([]bool, count)
	for i := range retired {
		retired[i] = bitAt(set, i)
	}
	entries, err := b.entries(t.Elem, tbl.Elem, n.kids[count:], n.kids[:count], retired)
	return &value.Table{T: tt, Entries: entries}, err
}

// ref is a ref to the key its node holds: a coded table's entry key, a String, an integer, an enum member's name.
func (b *rebuilt) ref(t *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	if n.form != formRef {
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	k, leaf := n.kids[0], ir.RefLeaf(*t)
	key := value.Key{S: k.s}
	switch {
	case k.form == formInt:
		key = value.Key{I: k.n, IsInt: true}
	case k.form == formEnum && leaf.Key != nil:
		key = value.Key{S: keyText(k, leaf.Key)}
	}
	return &value.Ref{T: tt, Key: key}, nil
}

// union is a literal, or its base value; a root value typed by its base (a `let` of a union holding a base value)
// gives its base type.
func (b *rebuilt) union(t *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	of := tt
	if u, ok := tt.Base().(*types.LitUnionType); ok {
		of = u.Of
	}
	switch {
	case n.n > 0 && n.n <= int64(len(t.Literals)):
		return &value.Str{V: t.Literals[n.n-1], T: tt}, nil
	case n.n > 0 || len(n.kids) == 0:
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	return b.value(t.Elem, of, n.kids[0])
}

// dependent is its value as its arm's type, its tag recorded for the re-encode before the tags of the dependent arms the value also is.
func (b *rebuilt) dependent(t *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	dep, ok := t.Named.(*ir.Dependent)
	app, isApp := tt.Base().(*types.TypeAppType)
	if !ok || !isApp || n.form != formDep || n.n < 0 || n.n >= int64(len(dep.Branches)) {
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	m := n.kids[1].n
	arm := app.Fn.Arm(int(m))
	if arm == nil {
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyArm)
	}
	v, err := b.value(&dep.Branches[n.n].Type, arm.Result, n.kids[0])
	if err == nil {
		b.tags[v] = append([]uint64{toUint64(m)}, b.tags[v]...)
	}
	return v, err
}
