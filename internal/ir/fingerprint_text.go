package ir

import (
	"bytes"
	"fmt"
	"strconv"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
)

// typ is the `type` production of FINGERPRINT.md §4.2 for t (§4.4).
func (fp *fingerprint) typ(t *TypeRef) ([]byte, error) {
	if len(t.NoneArgs) > 0 {
		return fp.noneArgs(t)
	}
	switch t.Kind {
	case types.Enum, types.Record, types.Variant:
		return fp.namedRef(t)
	case types.TypeApp:
		return fp.dep(t)
	case types.Case:
		return fp.caseRef(t)
	case types.Never:
		return []byte(fpNever), nil
	case types.List, types.Table, types.Optional, types.Map, types.DepMap, types.Ref, types.LitUnion:
		return fp.composite(t)
	default:
	}
	name := types.Basic{K: t.Kind, Bits: t.Bits, Signed: t.Signed}.String()
	if name == "" {
		return nil, fmt.Errorf("%w: kind %d, %d bits", ErrFingerprint, t.Kind, t.Bits)
	}
	return []byte(name), nil
}

// noneArgs is nn(s0,…;T): the arguments whose none makes t Never, then t without them (FINGERPRINT.md §4.2, §4.4).
func (fp *fingerprint) noneArgs(t *TypeRef) ([]byte, error) {
	inner := *t
	inner.NoneArgs = nil
	body, err := fp.typ(&inner)
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, fpNoneArgs, appendSources(t.NoneArgs), body), nil
}

// composite is list(T), keyed(path,T), table(T), table(T,@N), opt(T), map(K,V), ref(K), ref(@N) or union(T,"l"…).
func (fp *fingerprint) composite(t *TypeRef) ([]byte, error) {
	parts, err := fp.subForms(t)
	if err != nil {
		return nil, err
	}
	for _, lit := range t.Literals {
		parts = append(parts, jsonText(lit))
	}
	if t.Kind == types.List && t.KeyedBy != nil {
		return fmt.Appendf(nil, fpKeyed, appendPath(t.KeyedBy.WirePath), joinForms(parts...)), nil
	}
	return fmt.Appendf(nil, fpComposites[t.Kind], joinForms(parts...)), nil
}

// subForms are the forms of t's sub-types, its key before its element; a coded table's id after T, and a coded ref's id in place of its key (FINGERPRINT.md §4.4, DECISIONS 621).
func (fp *fingerprint) subForms(t *TypeRef) ([][]byte, error) {
	set := codedID(t)
	subs := []*TypeRef{t.Elem}
	switch {
	case t.Kind == types.Map || t.Kind == types.DepMap:
		subs = []*TypeRef{t.Key, t.Elem}
	case t.Kind == types.Ref && set != nil:
		subs = nil
	case t.Kind == types.Ref:
		subs = []*TypeRef{t.Key}
	default:
	}
	parts := make([][]byte, 0, len(subs)+1+len(t.Literals))
	for _, sub := range subs {
		if sub == nil {
			return nil, fmt.Errorf("%w: kind %d without its type", ErrFingerprint, t.Kind)
		}
		typ, err := fp.typ(sub)
		if err != nil {
			return nil, err
		}
		parts = append(parts, typ)
	}
	if set == nil {
		return parts, nil
	}
	n, ok := fp.ids[set.Table]
	if !ok {
		return nil, fmt.Errorf("%w: unnumbered id of %s", ErrFingerprint, set.Table)
	}
	return append(parts, fmt.Appendf(nil, fpNamed, n)), nil
}

// namedRef is @N, with its parameter bindings <s1,…> when applied (§4.3, §4.4).
func (fp *fingerprint) namedRef(t *TypeRef) ([]byte, error) {
	n, ok := fp.num[t.Named]
	if !ok {
		return nil, fmt.Errorf("%w: unnumbered %v", ErrFingerprint, t.Named)
	}
	if len(t.Args) == 0 {
		return fmt.Appendf(nil, fpNamed, n), nil
	}
	return fmt.Appendf(nil, fpNamedArgs, n, appendSources(t.Args)), nil
}

// caseRef is case(@N,"<case wire tag>"): a case used as a type, N its variant's number (FINGERPRINT.md §4.4, decision 219).
func (fp *fingerprint) caseRef(t *TypeRef) ([]byte, error) {
	if t.Case == nil {
		return nil, fmt.Errorf("%w: case type without its case", ErrFingerprint)
	}
	named, err := fp.namedRef(&TypeRef{Kind: types.Variant, Named: t.Named})
	if err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, fpCaseType, named, jsonText(t.Case.Wire)), nil
}

// dep is dep(s0,s1,…;param<d><path>,"m1"=T1,…): every argument of the application in parameter order, then its scrutinee and its arms, where param<i> is the type function's parameter i; one arm per discriminant member (FINGERPRINT.md §4.2, §4.4).
func (fp *fingerprint) dep(t *TypeRef) ([]byte, error) {
	d, ok := t.Named.(*Dependent)
	if !ok {
		return nil, fmt.Errorf("%w: type application of %T", ErrFingerprint, t.Named)
	}
	wires, err := discWires(d.Disc)
	if err != nil || d.DiscParam < 0 || d.DiscParam >= len(t.Args) || len(wires) != len(d.ByMember) {
		return nil, fmt.Errorf("%w: dependent %s", ErrFingerprint, d.QName())
	}
	var arms []byte
	for i, w := range wires {
		arm := d.ByMember[i]
		typ := []byte(fpNever)
		switch {
		case arm == NoBranch:
		case arm < 0 || arm >= len(d.Branches):
			return nil, fmt.Errorf("%w: arm %d of %s", ErrFingerprint, arm, d.QName())
		default:
			if typ, err = fp.typ(&d.Branches[arm].Type); err != nil {
				return nil, err
			}
		}
		arms = fmt.Appendf(arms, fpArm, jsonText(w), typ)
	}
	scrutinee := appendSource(&Source{From: types.ArgParam, Param: d.DiscParam, WirePath: d.DiscPath})
	return fmt.Appendf(nil, fpDep, appendSources(t.Args), scrutinee, arms), nil
}

// discWires is the wire value of each discriminant member: an enum's, or false and true.
func discWires(disc *TypeRef) ([]string, error) {
	if disc == nil {
		return nil, fmt.Errorf("%w: no discriminant", ErrFingerprint)
	}
	if disc.Kind == types.Bool {
		return []string{strconv.FormatBool(false), strconv.FormatBool(true)}, nil
	}
	enum, ok := disc.Named.(*Enum)
	if !ok {
		return nil, fmt.Errorf("%w: discriminant %T", ErrFingerprint, disc.Named)
	}
	wires := make([]string, len(enum.Members))
	for i, m := range enum.Members {
		wires[i] = m.Wire
	}
	return wires, nil
}

// appendSources is the sources of a type application's arguments, in parameter order, joined with commas (§4.4).
func appendSources(args []*Source) []byte {
	out := make([][]byte, len(args))
	for i, s := range args {
		out[i] = appendSource(s)
	}
	return joinForms(out...)
}

// appendSource is field<path>, or param<i> or key(<depth>) followed by the path read down from it when there is one (§4.4).
func appendSource(s *Source) []byte {
	from, arg := s.From, strconv.Itoa(s.KeyDepth)
	switch from {
	case types.ArgField:
		return fmt.Appendf(nil, fpSources[from], appendPath(s.WirePath))
	case types.ArgParam:
		arg = strconv.Itoa(s.Param)
	default:
		from = types.ArgKey
	}
	out := fmt.Appendf(nil, fpSources[from], arg)
	if len(s.WirePath) > 0 {
		out = append(out, appendPath(s.WirePath)...)
	}
	return out
}

// appendPath is a JSON array of JSON strings with no spaces (§4.1).
func appendPath(path []string) []byte {
	items := make([][]byte, len(path))
	for i, p := range path {
		items[i] = jsonText(p)
	}
	return fmt.Appendf(nil, fpPath, joinForms(items...))
}

// jsonText is s as a JSON string (§4.1).
func jsonText(s string) []byte { return diag.AppendJSONString(nil, s) }

// joinForms joins the arguments of one composite form with commas.
func joinForms(parts ...[]byte) []byte { return bytes.Join(parts, []byte(fpComma)) }
