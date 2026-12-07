package binwire

import (
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// Document is the WIRE.md §8.2 document of the decoded value, the bytes `canon decode` prints and gen/json writes for it: the value rebuilt from the nodes against the decoded value's types, its `$` keys from the stored results the file holds, a ref domain in the build's entry order, and `$fns` from the block.
func (d *Doc) Document() ([]byte, error) {
	b, err := d.rebuild()
	if err != nil {
		return nil, err
	}
	doc := wire.Document{Schema: d.v.Schema, Kind: d.v.Type.Kind, V: b.root, Fns: b.fns, Methods: b.dollars}
	out, err := doc.Encode()
	if err != nil {
		return nil, fmt.Errorf(fmtAt, err, d.v.Name)
	}
	return out, nil
}

// rebuilt is a Doc's value rebuilt: its root, its records' stored results, its package functions, each dependent
// value's tag.
type rebuilt struct {
	root    value.Value
	methods map[*value.Record][]wire.Fn
	fns     []wire.Fn
	tags    map[value.Value][]uint64
}

func (b *rebuilt) dollars(r *value.Record) []wire.Fn { return b.methods[r] }

// rebuild is the value the Doc holds, its types read from the decoded value's (ir.Value.V).
func (d *Doc) rebuild() (*rebuilt, error) {
	if d.v.V == nil {
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyValue)
	}
	b := &rebuilt{methods: map[*value.Record][]wire.Fn{}, tags: map[value.Value][]uint64{}}
	root, err := b.rows(d, d.v.V.Type())
	if err != nil {
		return nil, err
	}
	b.root = root
	for i, fn := range d.fns {
		w, err := b.storedData(fn, packageResultType(fn), d.Fns[i])
		if err != nil {
			return nil, err
		}
		b.fns = append(b.fns, w)
	}
	return b, nil
}

// rows is the root value: a list's, a keyed list's or a table's rows, else the one row.
func (b *rebuilt) rows(d *Doc, tt types.Type) (value.Value, error) {
	t := &d.v.Type
	switch d.Kind {
	case KindValue:
		return b.value(t, tt, d.Rows[0])
	case KindTable:
		tbl, ok := tt.Base().(*types.TableType)
		if !ok {
			return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
		}
		entries, err := b.entries(t.Elem, tbl.Elem, d.Rows, d.Keys, d.Retired)
		return &value.Table{T: tt, Entries: entries}, err
	}
	l, ok := tt.Base().(*types.ListType)
	if !ok {
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	elems := make([]value.Value, len(d.Rows))
	for i, n := range d.Rows {
		v, err := b.value(t.Elem, l.Elem, n)
		if err != nil {
			return nil, err
		}
		elems[i] = v
	}
	return &value.List{T: tt, Elems: elems}, nil
}

// entries are a table's records, each with its key and retired mark.
func (b *rebuilt) entries(t *ir.TypeRef, tt types.Type, rows, keys []Node, retired []bool) ([]*value.Record, error) {
	out := make([]*value.Record, len(rows))
	for i, n := range rows {
		v, err := b.value(t, tt, n)
		r, ok := v.(*value.Record)
		if err != nil || !ok || i >= len(keys) {
			return nil, fmt.Errorf(fmtValue, ErrInternal, v, t.Kind)
		}
		r.Ident = &value.Identity{Key: value.Key{S: keys[i].s}, Retired: i < len(retired) && retired[i]}
		out[i] = r
	}
	return out, nil
}

// valueRebuilders rebuild a value per its type's kind (DECISIONS 26); nil has no form.
var valueRebuilders [types.Error + 1]func(*rebuilt, *ir.TypeRef, types.Type, Node) (value.Value, error)

func init() {
	valueRebuilders = kindTable((*rebuilt).boolean, (*rebuilt).integer, (*rebuilt).float, (*rebuilt).str,
		(*rebuilt).duration, (*rebuilt).enum, (*rebuilt).record, (*rebuilt).variant, (*rebuilt).caseValue,
		(*rebuilt).optional, (*rebuilt).list, (*rebuilt).mapValue, (*rebuilt).mapValue, (*rebuilt).nestedTable,
		(*rebuilt).ref, (*rebuilt).union, (*rebuilt).dependent)
}

// value is the node n rebuilt as a value of t, its Canon type tt; a type function without a match stands for its body,
// as the IR writes it.
func (b *rebuilt) value(t *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	for tt != nil {
		app, ok := tt.Base().(*types.TypeAppType)
		if !ok || app.Fn.Scrutinee != nil || app.Fn.Body == nil {
			break
		}
		tt = app.Fn.Body
	}
	if tt == nil || int(t.Kind) >= len(valueRebuilders) || valueRebuilders[t.Kind] == nil {
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	return valueRebuilders[t.Kind](b, t, tt, n)
}

func (b *rebuilt) boolean(_ *ir.TypeRef, _ types.Type, n Node) (value.Value, error) {
	return &value.Bool{V: n.n == 1}, nil
}

func (b *rebuilt) integer(_ *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	return &value.Int{V: n.n, T: tt}, nil
}

func (b *rebuilt) float(_ *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	return &value.Float{V: floatOf(n), T: tt}, nil
}

func (b *rebuilt) str(_ *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	return &value.Str{V: n.s, T: tt}, nil
}

func (b *rebuilt) duration(_ *ir.TypeRef, _ types.Type, n Node) (value.Value, error) {
	return &value.Dur{Ms: n.n}, nil
}

func (b *rebuilt) enum(t *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	en, ok := tt.Base().(*types.EnumType)
	if !ok || n.n < 0 || n.n >= int64(len(en.Members)) {
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	return &value.Member{Enum: en, Index: int(n.n)}, nil
}

// optional is none, or its present value as a value of the type under it.
func (b *rebuilt) optional(t *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	if n.form == formNone {
		return &value.None{T: tt}, nil
	}
	o, ok := tt.Base().(*types.OptionalType)
	if !ok || n.form != formSome {
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	return b.value(t.Elem, o.Elem, n.kids[0])
}

// list is a list's elements, each rebuilt as a value of its element type.
func (b *rebuilt) list(t *ir.TypeRef, tt types.Type, n Node) (value.Value, error) {
	l, ok := tt.Base().(*types.ListType)
	if !ok {
		return nil, fmt.Errorf(fmtKind, ErrInternal, t.Kind)
	}
	elems, err := b.elems(t.Elem, l.Elem, n)
	return &value.List{T: tt, Elems: elems}, err
}

// elems are a list node's elements as values of t, an optional one none or present.
func (b *rebuilt) elems(t *ir.TypeRef, tt types.Type, n Node) ([]value.Value, error) {
	out := make([]value.Value, 0, n.n)
	var err error
	eachElem(n, func(e Node) {
		v, verr := b.value(t, tt, e)
		if err == nil {
			err = verr
		}
		out = append(out, v)
	})
	return out, err
}

// floatOf is a float node's value, a Float32 widened.
func floatOf(n Node) float64 { return floatBytes([]byte(n.s)) }
