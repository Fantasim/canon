package shgen

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// item is one element of a collection (SH-11): its value, its key value (a map's key, a keyed list's key field), its table entry key, and whether the table retired it.
type item struct {
	val     value.Value
	key     value.Value
	entry   *value.Key
	retired bool
}

// decl writes d's vars, in file order (SH-07).
func (w *writer) decl(d ir.ShellDecl) error {
	var t ir.TypeRef
	var x value.Value
	switch {
	case d.Const != nil:
		t, x = d.Const.Type, d.Const.V
	case d.Value != nil:
		t, x = d.Value.Type, d.Value.V
	default:
		return ErrForm
	}
	for _, v := range d.Vars {
		if err := w.variable(t, x, v); err != nil {
			return fmt.Errorf(fmtContext, v.Name, err)
		}
	}
	return nil
}

// variable writes v's lines from the declaration's value x of type t: a none on the way to it is SH-10's; else its scalar, its count or its array.
func (w *writer) variable(t ir.TypeRef, x value.Value, v ir.ShellVar) error {
	t, x, err := follow(t, x, v.Outer)
	switch {
	case err != nil:
		return err
	case x == nil:
		w.unset(v.Name)
		return nil
	case v.Kind == ir.ShellScalar:
		text, err := w.form(v.Name, x)
		if err == nil {
			w.line(v.Name, text)
		}
		return err
	case w.env:
		return ErrForm // SH-13: an env file holds no collection
	case v.Kind == ir.ShellLen:
		l, ok := x.(*value.List)
		if !ok {
			return ErrForm
		}
		w.line(v.Name, strconv.Itoa(len(l.Elems)))
		return nil
	}
	return w.array(t, x, v)
}

// follow reads the field positions pos from x of type t: nil for a none met on the way (SH-10), ErrForm for a value that is not the record its type says. The type returned has no outer optional.
func follow(t ir.TypeRef, x value.Value, pos []int) (ir.TypeRef, value.Value, error) {
	for _, i := range pos {
		if isNone(x) {
			return t, nil, nil
		}
		r, isRecord := x.(*value.Record)
		rec, _ := unwrap(t).Named.(*ir.Record)
		if !isRecord || rec == nil || i >= len(r.Fields) || i >= len(rec.Fields) {
			return t, nil, ErrForm
		}
		t, x = rec.Fields[i].Type, r.Fields[i]
	}
	switch {
	case x == nil:
		return t, nil, ErrForm
	case isNone(x):
		return t, nil, nil
	}
	return unwrap(t), x, nil
}

func isNone(x value.Value) bool {
	_, none := x.(*value.None)
	return none
}

// unwrap is t without its optionals.
func unwrap(t ir.TypeRef) ir.TypeRef {
	for t.Kind == types.Optional && t.Elem != nil {
		t = *t.Elem
	}
	return t
}

// array writes v at the collection x of type t (SH-11, SH-12, SH-20): unset, an empty declare, then an element line per element, never a compound assignment.
func (w *writer) array(t ir.TypeRef, x value.Value, v ir.ShellVar) error {
	items, err := elements(t, x)
	if err != nil || t.Elem == nil {
		return ErrForm
	}
	declare := declareAssoc
	if v.Kind == ir.ShellIndexed || v.Kind == ir.ShellKeys {
		declare = declareIndexed
	}
	w.unset(v.Name)
	w.b.WriteString(declare + v.Name + emptyArray + lineEnd)
	for i, it := range items {
		if err := w.element(*t.Elem, v, i, it); err != nil {
			return err
		}
	}
	return nil
}

// element writes the element at i of v's collection, elem its element type: its key in _KEYS, a retired key in _RETIRED, or its leaf by index or key; a none leaf writes nothing (SH-10).
func (w *writer) element(elem ir.TypeRef, v ir.ShellVar, i int, it item) error {
	index := strconv.Itoa(i)
	if v.Kind == ir.ShellIndexed {
		return w.leaf(elem, v, index, it)
	}
	key, err := it.keyText(v.Key)
	if err != nil {
		return err
	}
	switch v.Kind {
	case ir.ShellKeys:
		w.line(v.Name+subscriptOpen+index+subscriptClose, quote(key))
	case ir.ShellRetired:
		if it.retired {
			w.line(v.Name+subscriptOpen+quote(key)+subscriptClose, strconv.FormatBool(true))
		}
	default:
		return w.leaf(elem, v, quote(key), it)
	}
	return nil
}

// leaf writes the leaf of it that v names, read through v.Inner, at subscript sub; a none on the way writes nothing (SH-10).
func (w *writer) leaf(elem ir.TypeRef, v ir.ShellVar, sub string, it item) error {
	_, x, err := follow(elem, it.val, v.Inner)
	if err != nil || x == nil {
		return err
	}
	text, err := w.form(v.Name, x)
	if err == nil {
		w.line(v.Name+subscriptOpen+sub+subscriptClose, text)
	}
	return err
}

// keyText is the text it's key is written with as a string (SH-11), read by form: a table's entry key, else its key value as SH-09 writes it. Bash refuses U+0000 and an empty subscript.
func (it item) keyText(form ir.ShellKeyForm) (string, error) {
	var text string
	switch {
	case form == ir.ShellKeyEntry && it.entry != nil:
		text = it.entry.Text()
	case form != ir.ShellKeyEntry && it.key != nil:
		s, _, err := scalarText(it.key)
		if err != nil {
			return "", err
		}
		text = s
	default:
		return "", ErrForm
	}
	if text == "" || strings.Contains(text, nul) {
		return "", ErrString
	}
	return text, nil
}

// elements are the elements of the collection x of type t, in entry order (SH-07), retired table entries included.
func elements(t ir.TypeRef, x value.Value) ([]item, error) {
	var out []item
	switch c := x.(type) {
	case *value.List:
		keyAt, keyed := keyField(t)
		for _, e := range c.Elems {
			it := item{val: e}
			if r, ok := e.(*value.Record); keyed && ok && keyAt < len(r.Fields) {
				it.key = r.Fields[keyAt]
			}
			out = append(out, it)
		}
	case *value.Table:
		for _, e := range c.Entries {
			it := item{val: e}
			if e.Ident != nil {
				it.entry, it.retired = &e.Ident.Key, e.Ident.Retired
			}
			out = append(out, it)
		}
	case *value.Map:
		for i, k := range c.Keys {
			out = append(out, item{val: c.Vals[i], key: k})
		}
	default:
		return nil, ErrForm
	}
	return out, nil
}

// keyField is the position of a keyed list's key field in its element record; false for a plain list.
func keyField(t ir.TypeRef) (int, bool) {
	if t.KeyedBy == nil || t.Elem == nil {
		return 0, false
	}
	rec, _ := unwrap(*t.Elem).Named.(*ir.Record)
	if rec == nil {
		return 0, false
	}
	i := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == t.KeyedBy.Name })
	return i, i >= 0
}

// form is the text the scalar x at name is written with: bare for a number or a Bool (SH-09); a string quoted in bash (SH-19), as it is in env (SH-23). A string stage E refuses is ErrString (SH-25).
func (w *writer) form(name string, x value.Value) (string, error) {
	text, isString, err := scalarText(x)
	switch {
	case err != nil:
		return "", err
	case w.env && (isString && envRefused(text) || len(name)+len(assign)+len(text) > envLineMax):
		return "", ErrString
	case w.env || !isString:
		return text, nil
	case strings.Contains(text, nul):
		return "", ErrString
	}
	return quote(text), nil
}

// envRefused reports a string rule B refuses (SH-23): a control, DEL or one of envRefusedAnywhere anywhere, White_Space or U+FEFF at an end. Rule B is stage E's; this is the defect check of SHELL.md SH-25.
func envRefused(s string) bool {
	if strings.ContainsAny(s, envRefusedAnywhere) || strings.ContainsFunc(s, unicode.IsControl) {
		return true
	}
	first, _ := utf8.DecodeRuneInString(s)
	last, _ := utf8.DecodeLastRuneInString(s)
	return s != "" && (atEnd(first) || atEnd(last))
}

func atEnd(r rune) bool { return unicode.Is(unicode.White_Space, r) || r == envRefusedAtEnd }

// scalarText is SH-09's text of the scalar x, and whether it is written as a string: an enum member's wire value, a ref's key, a Duration in milliseconds, a Float as WIRE.md §7.2.
func scalarText(x value.Value) (string, bool, error) {
	switch v := x.(type) {
	case *value.Bool:
		return strconv.FormatBool(v.V), false, nil
	case *value.Int:
		return strconv.FormatInt(v.V, decimal), false, nil
	case *value.Float:
		return types.FloatText(v.V, floatBits(v.T)), false, nil
	case *value.Dur:
		return strconv.FormatInt(v.Ms, decimal), false, nil
	case *value.Str:
		return v.V, true, nil
	case *value.Ref:
		return v.Key.Text(), true, nil
	case *value.Member:
		if v.Enum != nil && v.Index >= 0 && v.Index < len(v.Enum.Members) {
			return v.Enum.Members[v.Index].Wire, true, nil
		}
	}
	return "", false, ErrForm
}

// floatBits is the width of a Float value's type: 32 for Float32, 64 otherwise.
func floatBits(t types.Type) int {
	if t != nil {
		if b, ok := t.Base().(types.Basic); ok && b.Bits != 0 {
			return b.Bits
		}
	}
	return types.FloatType.Bits
}
