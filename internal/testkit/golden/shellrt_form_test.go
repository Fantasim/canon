package golden

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/shell"
	"github.com/fantasim/canonlang/internal/types"
)

// The test-side reference of SHELL.md §4: the variables a bash file defines for decoded values (written from the spec, not from gen/sh).
const (
	nameSep       = "_"
	suffixKeys    = "_KEYS"
	suffixLen     = "_LEN"
	suffixRetired = "_RETIRED"
	noFormFmt     = "SH-13: %s has no shell form"
	twiceFmt      = "SH-16: %s is defined twice"
	notScalarFmt  = "SH-08: %s holds a collection where a scalar is expected"
)

// isUpper, isLower and isDigit are ASCII classes (WIRE.md §5.5.2: identifiers are ASCII).
func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }
func isLower(c byte) bool { return c >= 'a' && c <= 'z' }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// startsWord is whether x[i] opens a word (WIRE.md §5.5.2 step 2); digits never do (step 3).
func startsWord(x string, i int) bool {
	if i == 0 || !isUpper(x[i]) {
		return false
	}
	prev := x[i-1]
	return isLower(prev) || isDigit(prev) || isUpper(prev) && i+1 < len(x) && isLower(x[i+1])
}

// upperSnake is SH-14's U(x): the words of x, upper-cased and joined with an underscore.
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
		if x[i] == '_' || startsWord(x, i) {
			flush()
		}
		if x[i] != '_' {
			cur = append(cur, x[i])
		}
	}
	flush()
	return strings.Join(words, nameSep)
}

// shellVars is the variables a file defines, and the order it writes them in (SH-07).
type shellVars struct {
	t     *testing.T
	vars  map[string]shell.Var
	order []string
	sets  map[string]bool // the arrays whose order the wire does not keep: @json(bits) lists (WIRE.md §5.3)
}

// put defines name.
func (s *shellVars) put(name string, v shell.Var) {
	s.t.Helper()
	if _, dup := s.vars[name]; dup {
		s.t.Fatalf(twiceFmt, name)
	}
	if v.Kind == shell.KindAssoc { // Source returns an associative array's elements in key byte order
		slices.SortFunc(v.Elems, func(a, b shell.Elem) int { return cmp.Compare(a.Key, b.Key) })
	}
	s.vars[name] = v
	s.order = append(s.order, name)
}

// scalarVar is a scalar variable of text.
func scalarVar(text string) shell.Var { return shell.Var{Kind: shell.KindScalar, Value: text} }

// form defines the names of a value v of type t at name (SH-08): a none defines nothing (SH-10), a record its fields, a collection SH-11's names.
func (s *shellVars) form(name string, t types.Type, v *rv) {
	s.t.Helper()
	t = t.Base()
	if o, ok := t.(*types.OptionalType); ok {
		t = o.Elem.Base()
	}
	if v.kind == rvNone {
		return
	}
	switch tt := t.(type) {
	case *types.RecordType, *types.AppliedRecord:
		s.record(name, recordOf(tt), v)
	case *types.ListType:
		s.list(name, tt, v)
	case *types.MapType:
		s.keys(name, v.keys)
		s.arrays(name, shell.KindAssoc, tt.Value, v.keys, v.elems)
	case *types.DepMapType:
		s.keys(name, v.keys)
		s.arrays(name, shell.KindAssoc, tt.Value, v.keys, v.elems)
	case *types.TableType:
		s.table(name, tt, v)
	default:
		if v.kind != rvScalar {
			s.t.Fatalf(notScalarFmt, name)
		}
		s.put(name, scalarVar(v.text))
	}
}

// shellWire is the wire name SH-14 derives a field's name from: the field's own, but a @json(path:) or @json(pairs:) field has no positional name, so its Canon name
// stands (ruled 2026-12-19; types.Field.Wire holds the last path segment). The nearest @json(case:) would convert that name, but U() splits it into the same words
// whatever the case (snake, upper_snake, camel), and kebab's hyphen is E8011, so no compiling golden differs.
func shellWire(f *types.Field) string {
	if len(f.WirePath) > 1 || f.Pairs != nil {
		return f.Name
	}
	return f.Wire
}

// record defines each written field at name_<U(wire)> (SH-14).
func (s *shellVars) record(name string, rec *types.RecordType, v *rv) {
	s.t.Helper()
	for i, f := range rec.Fields {
		if f.Input == nil {
			s.form(name+nameSep+upperSnake(shellWire(f)), f.Type, v.elems[i])
		}
	}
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
func (s *shellVars) list(name string, lt *types.ListType, v *rv) {
	s.t.Helper()
	if lt.KeyedBy != nil {
		s.keys(name, v.keys)
		s.arrays(name, shell.KindAssoc, lt.Elem, v.keys, v.elems)
		return
	}
	s.put(name+suffixLen, scalarVar(strconv.Itoa(len(v.elems))))
	s.arrays(name, shell.KindIndexed, lt.Elem, indexes(len(v.elems)), v.elems)
	s.sets[name] = v.unordered
}

// keys defines name_KEYS: an indexed array of the keys, dense, in order (SH-11).
func (s *shellVars) keys(name string, keys []string) {
	s.t.Helper()
	v := shell.Var{Kind: shell.KindIndexed}
	for i, k := range keys {
		v.Elems = append(v.Elems, shell.Elem{Key: strconv.Itoa(i), Value: k})
	}
	s.put(name+suffixKeys, v)
}

// table defines name_KEYS with every entry, retired ones too, the leaves keyed by entry key, and name_RETIRED, always defined (SH-11, SH-12).
func (s *shellVars) table(name string, tt *types.TableType, v *rv) {
	s.t.Helper()
	s.keys(name, v.keys)
	s.arrays(name, shell.KindAssoc, tt.Elem, v.keys, v.elems)
	retired := shell.Var{Kind: shell.KindAssoc}
	for i, key := range v.keys {
		if v.retired[i] {
			retired.Elems = append(retired.Elems, shell.Elem{Key: key, Value: textTrue})
		}
	}
	s.put(name+suffixRetired, retired)
}

// leaf is one scalar of an element: its name suffix (SH-14) and text, absent when a none is on the path to it (SH-10).
type leaf struct {
	path    string
	text    string
	present bool
}

// leaves are the scalars of an element of type t, in field order, depth first, whether or not v holds them: names depend on types alone (SH-18).
func (s *shellVars) leaves(t types.Type, v *rv, path string) []leaf {
	s.t.Helper()
	t = t.Base()
	if o, ok := t.(*types.OptionalType); ok {
		t = o.Elem.Base()
	}
	if v != nil && v.kind == rvNone {
		v = nil
	}
	switch tt := t.(type) {
	case *types.ListType, *types.MapType, *types.DepMapType, *types.TableType:
		s.t.Fatalf(noFormFmt, tt)
	case *types.RecordType, *types.AppliedRecord:
		return s.recordLeaves(recordOf(tt), v, path)
	}
	return []leaf{{path: path, text: textOf(v), present: v != nil}}
}

// textOf is a scalar's text, empty for none.
func textOf(v *rv) string {
	if v == nil {
		return ""
	}
	return v.text
}

// recordLeaves are the leaves of the fields of rec, v being nil when a none is above.
func (s *shellVars) recordLeaves(rec *types.RecordType, v *rv, path string) []leaf {
	s.t.Helper()
	var out []leaf
	for i, f := range rec.Fields {
		if f.Input != nil {
			continue
		}
		var fv *rv
		if v != nil {
			fv = v.elems[i]
		}
		out = append(out, s.leaves(f.Type, fv, path+nameSep+upperSnake(shellWire(f)))...)
	}
	return out
}

// arrays defines one array of kind per leaf of elemT at name+leaf path, element i at subs[i], an absent leaf left out (SH-10, SH-11).
func (s *shellVars) arrays(name string, kind shell.Kind, elemT types.Type, subs []string, vals []*rv) {
	s.t.Helper()
	shape := s.leaves(elemT, nil, "")
	out := make([]shell.Var, len(shape))
	for i, val := range vals {
		for j, lf := range s.leaves(elemT, val, "") {
			if lf.present {
				out[j].Elems = append(out[j].Elems, shell.Elem{Key: subs[i], Value: lf.text})
			}
		}
	}
	for j, lf := range shape {
		out[j].Kind = kind
		s.put(name+lf.path, out[j])
	}
}

// refDecl is one selected let: its name, its type and what its JSON golden holds.
type refDecl struct {
	name string
	typ  types.Type
	val  *rv
}

// referenceVars are the variables a bash file of decls under prefix defines, in file order (SH-04, SH-07, SH-14).
func referenceVars(t *testing.T, decls []refDecl, prefix string) *shellVars {
	t.Helper()
	s := &shellVars{t: t, vars: map[string]shell.Var{}, sets: map[string]bool{}}
	for _, d := range decls {
		s.form(prefix+upperSnake(d.name), d.typ, d.val)
	}
	return s
}
