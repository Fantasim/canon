package shgen_test

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/shell"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// The reference's names and texts (SHELL.md SH-09, SH-11, SH-12, SH-14).
const (
	nameSep       = "_"
	suffixKeys    = "_KEYS"
	suffixLen     = "_LEN"
	suffixRetired = "_RETIRED"
	textTrue      = "true"
	textFalse     = "false"
	textZero      = "0"
	expMark       = "e"
	expPlus       = "+"
	expMinus      = "-"
	expLow        = -6
	expHigh       = 21
	bitsFloat32   = 32
	bitsFloat64   = 64
	decimal       = 10
)

// isUpper, isLower and isDigit are ASCII classes (WIRE.md §5.5.2: identifiers are ASCII).
func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }
func isLower(c byte) bool { return c >= 'a' && c <= 'z' }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// upperSnake is SH-14's U(x): WIRE.md §5.5.2's steps 1-3 split x into words, which are upper-cased and joined with an underscore.
func upperSnake(x string) string {
	var words []string
	var cur []byte
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToUpper(string(cur)))
			cur = nil
		}
	}
	for i := range len(x) {
		c := x[i]
		if c == '_' {
			flush()
			continue
		}
		if i > 0 && isUpper(c) && (isLower(x[i-1]) || isDigit(x[i-1]) || isUpper(x[i-1]) && i+1 < len(x) && isLower(x[i+1])) {
			flush()
		}
		cur = append(cur, c)
	}
	flush()
	return strings.Join(words, nameSep)
}

// floatText is WIRE.md §7.2's text of a float of bits: the shortest decimal that reads back; with n the decimal exponent plus one, a decimal for -6 < n <= 21, else an exponent; -0 as 0.
func floatText(x float64, bits int) string {
	if x == 0 {
		return textZero
	}
	mant, exp, _ := strings.Cut(strconv.FormatFloat(x, 'e', -1, bits), expMark)
	n, _ := strconv.Atoi(exp)
	if n+1 > expLow && n+1 <= expHigh {
		return strconv.FormatFloat(x, 'f', -1, bits)
	}
	sign := expPlus
	if n < 0 {
		sign, n = expMinus, -n
	}
	return mant + expMark + sign + strconv.Itoa(n)
}

// keyText is a key as SH-09 writes a value of its type: a string verbatim, an integer in decimal.
func keyText(k value.Key) string {
	if k.IsInt {
		return strconv.FormatInt(k.I, decimal)
	}
	return k.S
}

// leaf is one scalar of an element: its name suffix (SH-14) and its value, nil when a none is on the path to it (SH-10).
type leaf struct {
	path string
	val  value.Value
}

// reference is SHELL.md §4 for bash, written from the spec's text: the variables a package's values must define, by name.
type reference struct {
	t     *testing.T
	vars  map[string]shell.Var
	decls map[string]value.Value // the package's declarations by name, where a ref's target is found
}

// referenceOf is every name and its bytes a bash file of p's consts then lets, written under prefix, defines (SH-04, SH-14).
func referenceOf(t *testing.T, p *ir.Package, prefix string) map[string]shell.Var {
	t.Helper()
	r := &reference{t: t, vars: map[string]shell.Var{}, decls: map[string]value.Value{}}
	for _, c := range p.Consts {
		r.decls[c.Name] = c.V
	}
	for _, v := range p.Values {
		r.decls[v.Name] = v.V
	}
	for _, c := range p.Consts {
		r.form(prefix+upperSnake(c.Name), c.V)
	}
	for _, v := range p.Values {
		r.form(prefix+upperSnake(v.Name), v.V)
	}
	return r.vars
}

// put defines name; a name defined twice is a collision SH-16 refuses, so a fixture holds none.
func (r *reference) put(name string, v shell.Var) {
	r.t.Helper()
	if _, dup := r.vars[name]; dup {
		r.t.Fatalf("fixture defines %s twice (SH-16)", name)
	}
	r.vars[name] = v
}

// text is a scalar's text (SH-09): numbers and Bools as written, a string, an enum's wire value and a ref's key as strings.
func (r *reference) text(v value.Value) string {
	r.t.Helper()
	switch x := v.(type) {
	case *value.Bool:
		return strconv.FormatBool(x.V)
	case *value.Int:
		return strconv.FormatInt(x.V, decimal)
	case *value.Float:
		if x.T == types.Float32Type {
			return floatText(x.V, bitsFloat32)
		}
		return floatText(x.V, bitsFloat64)
	case *value.Dur:
		return strconv.FormatInt(x.Ms, decimal)
	case *value.Str:
		return x.V
	case *value.Member:
		return x.Enum.Members[x.Index].Wire
	case *value.Ref:
		return r.refText(x)
	}
	r.t.Fatalf("no scalar form for %T (SH-13)", v)
	return ""
}

// refText is a ref's text (SH-09): a table's or define table's entry key; a keyed list's key field read to its chain's leaf, a ref met on the way followed, an enum leaf as its member's wire value, never its code (@json(codes) included, ruled 2026-12-19).
func (r *reference) refText(x *value.Ref) string {
	r.t.Helper()
	rt, ok := x.T.(*types.RefType)
	if !ok || rt.Target == nil || rt.Target.KeyedBy == nil {
		return keyText(x.Key)
	}
	list, ok := r.decls[rt.Target.Name].(*value.List)
	if !ok {
		r.t.Fatalf("SH-09: the target %s of a ref is no keyed list of the package", rt.Target.Name)
	}
	for _, e := range list.Elems {
		if rec, ok := e.(*value.Record); ok && rec.Ident != nil && rec.Ident.Key == x.Key {
			return r.text(rec.Fields[rt.Target.KeyedBy.Index])
		}
	}
	r.t.Fatalf("SH-09: no entry %v in %s", x.Key, rt.Target.Name)
	return ""
}

// typeAs is t as a T, or a failure naming the rule that expects it.
func typeAs[T types.Type](r *reference, t types.Type, rule string) T {
	r.t.Helper()
	v, ok := t.(T)
	if !ok {
		r.t.Fatalf("%s: a value of type %T", rule, t)
	}
	return v
}

// scalar is a scalar variable of text.
func scalarOf(text string) shell.Var { return shell.Var{Kind: shell.KindScalar, Value: text} }

// form is the shell form of v at name (SH-08): a none defines nothing (SH-10), a record its fields at name_<U(wire)>, a collection SH-11's names.
func (r *reference) form(name string, v value.Value) {
	r.t.Helper()
	switch x := v.(type) {
	case nil, *value.None:
	case *value.Record:
		rt := r.recordType(x.T)
		for i, f := range rt.Fields {
			if f.Input == nil {
				r.form(name+nameSep+upperSnake(f.Wire), x.Fields[i])
			}
		}
	case *value.List:
		r.list(name, x)
	case *value.Map:
		r.mapOf(name, x)
	case *value.Table:
		r.table(name, x)
	default:
		r.put(name, scalarOf(r.text(v)))
	}
}

// recordType is a record value's type, the record of an applied one (R(e), TYP-18: arguments are erased).
func (r *reference) recordType(t types.Type) *types.RecordType {
	r.t.Helper()
	if a, ok := t.(*types.AppliedRecord); ok {
		return a.Rec
	}
	return typeAs[*types.RecordType](r, t, "SH-08")
}

// leaves are the scalars of an element of type t, in field order, depth first, whether or not v holds them: names depend on types alone (SH-18).
func (r *reference) leaves(t types.Type, v value.Value, path string) []leaf {
	r.t.Helper()
	if o, ok := t.(*types.OptionalType); ok {
		t = o.Elem
		if _, none := v.(*value.None); none {
			v = nil
		}
	}
	if a, ok := t.(*types.AppliedRecord); ok {
		t = a.Rec
	}
	switch tt := t.(type) {
	case *types.ListType, *types.MapType, *types.DepMapType, *types.TableType:
		r.t.Fatalf("a collection inside an element (SH-13): %T", tt)
	case *types.RecordType:
		var out []leaf
		rec, _ := v.(*value.Record)
		for i, f := range tt.Fields {
			var fv value.Value
			if rec != nil {
				fv = rec.Fields[i]
			}
			if f.Input == nil {
				out = append(out, r.leaves(f.Type, fv, path+nameSep+upperSnake(f.Wire))...)
			}
		}
		return out
	}
	if _, none := v.(*value.None); none && dependent(t) { // a Never branch of a dependent type is a none: an absent leaf (SH-09)
		v = nil
	}
	return []leaf{{path, v}}
}

// dependent tells a type whose Never branch is a none (TypeApp, DepUnion), the only non-optional leaf a none is absent at.
func dependent(t types.Type) bool {
	switch t.(type) {
	case *types.TypeAppType, *types.DepUnionType:
		return true
	}
	return false
}

// arrays defines one array of kind per leaf of elemT at name+leaf path, element i at subs[i], an absent leaf left out (SH-10, SH-11).
func (r *reference) arrays(name string, kind shell.Kind, elemT types.Type, subs []string, vals []value.Value) {
	r.t.Helper()
	paths := r.leaves(elemT, nil, "")
	out := make([]shell.Var, len(paths))
	for i, val := range vals {
		for j, lf := range r.leaves(elemT, val, "") {
			if lf.val != nil {
				out[j].Elems = append(out[j].Elems, shell.Elem{Key: subs[i], Value: r.text(lf.val)})
			}
		}
	}
	for j, p := range paths {
		out[j].Kind = kind
		sortElems(out[j].Elems, kind)
		r.put(name+p.path, out[j])
	}
}

// sortElems puts an associative array's elements in key byte order, as Source returns them.
func sortElems(elems []shell.Elem, kind shell.Kind) {
	if kind == shell.KindAssoc {
		slices.SortFunc(elems, func(a, b shell.Elem) int { return cmp.Compare(a.Key, b.Key) })
	}
}

// keys defines name_KEYS: an indexed array of the keys, dense, in order (SH-11).
func (r *reference) keys(name string, keys []string) {
	r.t.Helper()
	v := shell.Var{Kind: shell.KindIndexed}
	for i, k := range keys {
		v.Elems = append(v.Elems, shell.Elem{Key: strconv.Itoa(i), Value: k})
	}
	r.put(name+suffixKeys, v)
}

// indexes are the subscripts 0 to n-1.
func indexes(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = strconv.Itoa(i)
	}
	return out
}

// list is a plain list (name_LEN and indexed arrays) or a keyed list (name_KEYS and associative arrays) (SH-11).
func (r *reference) list(name string, l *value.List) {
	r.t.Helper()
	lt := typeAs[*types.ListType](r, l.T, "SH-11")
	if lt.KeyedBy == nil {
		r.put(name+suffixLen, scalarOf(strconv.Itoa(len(l.Elems))))
		r.arrays(name, shell.KindIndexed, lt.Elem, indexes(len(l.Elems)), l.Elems)
		return
	}
	keys := make([]string, len(l.Elems))
	for i, e := range l.Elems {
		rec, ok := e.(*value.Record)
		if !ok {
			r.t.Fatalf("SH-11: a keyed list element %T", e)
		}
		keys[i] = r.text(rec.Fields[lt.KeyedBy.Index])
	}
	r.keys(name, keys)
	r.arrays(name, shell.KindAssoc, lt.Elem, keys, l.Elems)
}

// mapValueType is the value type of {K: V} or of a dependent map {e in t: D(e)} (SH-11): a Never branch is a none, an absent key.
func (r *reference) mapValueType(t types.Type) types.Type {
	r.t.Helper()
	switch m := t.(type) {
	case *types.MapType:
		return m.Value
	case *types.DepMapType:
		return m.Value
	}
	r.t.Fatalf("SH-11: a map of type %T", t)
	return nil
}

// mapOf is name_KEYS in insertion order and associative arrays keyed by the map's keys (SH-11).
func (r *reference) mapOf(name string, m *value.Map) {
	r.t.Helper()
	elem := r.mapValueType(m.T)
	keys := make([]string, len(m.Keys))
	for i, k := range m.Keys {
		keys[i] = r.text(k)
	}
	r.keys(name, keys)
	r.arrays(name, shell.KindAssoc, elem, keys, m.Vals)
}

// table is name_KEYS with every entry, retired ones too, the leaves keyed by entry key, and name_RETIRED, always defined (SH-11, SH-12).
func (r *reference) table(name string, tb *value.Table) {
	r.t.Helper()
	tt := typeAs[*types.TableType](r, tb.T, "SH-11")
	keys := make([]string, len(tb.Entries))
	vals := make([]value.Value, len(tb.Entries))
	retired := shell.Var{Kind: shell.KindAssoc}
	for i, e := range tb.Entries {
		keys[i], vals[i] = keyText(e.Ident.Key), e
		if e.Ident.Retired {
			retired.Elems = append(retired.Elems, shell.Elem{Key: keys[i], Value: textTrue})
		}
	}
	r.keys(name, keys)
	r.arrays(name, shell.KindAssoc, tt.Elem, keys, vals)
	sortElems(retired.Elems, shell.KindAssoc)
	r.put(name+suffixRetired, retired)
}

// diffVars is what differs between a sourced file and the reference: a name missing or extra, another kind, other bytes, other elements.
func diffVars(res shell.Result, want map[string]shell.Var) []string {
	var probs []string
	for _, name := range slices.Sorted(maps.Keys(want)) {
		w := want[name]
		g, ok := res.Vars[name]
		switch {
		case !ok:
			probs = append(probs, name+": not defined")
		case g.Kind != w.Kind || g.Value != w.Value || !slices.Equal(g.Elems, w.Elems):
			probs = append(probs, name+": "+describe(g)+", want "+describe(w))
		}
	}
	for _, name := range res.Names {
		if _, ok := want[name]; !ok {
			probs = append(probs, name+": defined, not in SHELL.md's names")
		}
	}
	return probs
}

// kindName names the array kinds in a failure.
var kindName = map[shell.Kind]string{shell.KindIndexed: "indexed array", shell.KindAssoc: "associative array"}

// describe is v printed with its bytes quoted and cut to clipLen.
func describe(v shell.Var) string {
	if v.Kind == shell.KindScalar {
		return "scalar " + clip(v.Value)
	}
	var b strings.Builder
	b.WriteString(kindName[v.Kind])
	for _, e := range v.Elems {
		b.WriteString(" [" + clip(e.Key) + "]=" + clip(e.Value))
	}
	return b.String()
}

// clip is s quoted, cut to clipLen bytes, with its length when cut.
func clip(s string) string {
	if len(s) > clipLen {
		return strconv.Quote(s[:clipLen]) + "... (" + strconv.Itoa(len(s)) + " bytes)"
	}
	return strconv.Quote(s)
}
