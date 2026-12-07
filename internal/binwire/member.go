package binwire

import (
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// scope is what a type argument reads, as verify's env: the record an `ArgField` source reads, the arguments an `ArgParam` source names, and the keys of the dependent maps holding the value, innermost last, of which an `ArgKey` source reads the one its KeyDepth counts out from the innermost (FINGERPRINT.md §4.4, TYPES.md §11.5); home is the record holding the value and binds the arguments of the dependents enclosing it there, innermost last, as the decoder judges an argument in its record (pathIn).
type scope struct {
	rec    *value.Record
	params []value.Value
	keys   []value.Value
	home   *value.Record
	binds  [][]*ir.Source
}

// withKey is sc with k the innermost dependent map key, in a slice of its own: sibling values never share one.
func (sc scope) withKey(k value.Value) scope {
	sc.keys = append(slices.Clip(sc.keys), k)
	return sc
}

// dependent is a dependent value: the uvarint of its discriminant's member ordinal, then the value as the type of that member's arm, one level below (BINARY.md §4.11). The member is computed as internal/verify/dependent.go `selected` computes it, never guessed from the value; a `never` arm admits only none, written as absence.
func (e *encoder) dependent(t *ir.TypeRef, v value.Value) error {
	d, ok := t.Named.(*ir.Dependent)
	if !ok || d.Disc == nil || d.DiscParam < 0 || d.DiscParam >= len(t.Args) {
		return mismatch(t, v)
	}
	if err := e.noneIn(t.Args); err != nil {
		return err
	}
	args, err := e.depArgs(t.Args, d.DiscParam)
	if err != nil {
		return err
	}
	m, arm, err := e.memberOf(d, args, v)
	if err != nil {
		return err
	}
	e.uvarint(m)
	outer := e.sc
	e.sc = scope{params: args, home: outer.home, binds: append(slices.Clip(outer.binds), t.Args)}
	defer func() { e.sc = outer }()
	return e.child(arm, v, step{index: noIndex})
}

// noneIn is ErrInternal when one of srcs whose path stays in the record holding the value reads none, which makes its type Never (TYPES.md §11.6): the sources the decoder judges (BINARY.md §6.3), none crossing a ref, a record parameter or a key, so no ref is resolved. A re-encode reads none.
func (e *encoder) noneIn(srcs []*ir.Source) error {
	if e.tags != nil || e.sc.home == nil {
		return nil
	}
	for i := range srcs {
		if path, inside := pathIn(e.sc.binds, srcs, i); inside && noneAt(e.sc.home, path) {
			return fmt.Errorf(fmtAt, ErrInternal, whyNoneArg)
		}
	}
	return nil
}

// noneAt reports that the wire path segs from record r reaches none through records only.
func noneAt(r *value.Record, segs []string) bool {
	var v value.Value = r
	for len(segs) > 0 {
		rec, ok := v.(*value.Record)
		if !ok {
			return false
		}
		f := wireField(rec.T, segs)
		if f == nil || f.Index >= len(rec.Fields) {
			return false
		}
		v, segs = rec.Fields[f.Index], segs[len(f.WirePath):]
	}
	return isNone(v)
}

// member is the discriminant member d's arguments select and its arm's type, which must fit v: the value at d's discriminant path from argument d.DiscParam, a member's ordinal or a Bool's 0 or 1 (TYPES.md §11.2).
func (e *encoder) member(d *ir.Dependent, args []value.Value, v value.Value) (uint64, *ir.TypeRef, error) {
	if d.DiscParam < 0 || d.DiscParam >= len(args) {
		return 0, nil, fmt.Errorf(fmtAt, ErrInternal, whyMember)
	}
	disc, err := e.follow(args[d.DiscParam], d.DiscPath)
	if err != nil {
		return 0, nil, err
	}
	m, ok := value.ArmIndex(disc)
	if !ok || m < 0 || m >= len(d.ByMember) || d.ByMember[m] < 0 || d.ByMember[m] >= len(d.Branches) {
		return 0, nil, fmt.Errorf(fmtAt, ErrInternal, whyMember)
	}
	arm := &d.Branches[d.ByMember[m]].Type
	if !fits(arm, v) {
		return 0, nil, fmt.Errorf(fmtAt, ErrInternal, whyArm)
	}
	return uint64(m), arm, nil
}

// memberOf is the next tag a decoded value holds when the encoder has its tags (the re-encode of a Doc: an outer dependent's tag, then the tag of a dependent arm it holds), else member.
func (e *encoder) memberOf(d *ir.Dependent, args []value.Value, v value.Value) (uint64, *ir.TypeRef, error) {
	held := e.tags[v]
	if len(held) == 0 {
		return e.member(d, args, v)
	}
	m := held[0]
	e.tags[v] = held[1:]
	if m >= uint64(len(d.ByMember)) || d.ByMember[m] < 0 || d.ByMember[m] >= len(d.Branches) {
		return 0, nil, fmt.Errorf(fmtAt, ErrInternal, whyMember)
	}
	arm := &d.Branches[d.ByMember[m]].Type
	if !fits(arm, v) {
		return 0, nil, fmt.Errorf(fmtAt, ErrInternal, whyArm)
	}
	return m, arm, nil
}

// argsOf are args, but none in a re-encode, whose members all come from its tags: it reads no argument.
func (e *encoder) argsOf(srcs []*ir.Source) ([]value.Value, error) {
	if e.tags != nil {
		return nil, nil
	}
	return e.args(srcs)
}

// depArgs are a dependent's arguments, none in a re-encode (argsOf): the discriminant's, at disc, read as args reads it, any other nil where it cannot be read (a ref Package.Entry does not index, which holds discriminant paths only, DECISIONS 606): only an application inside an arm reads it, and fails there.
func (e *encoder) depArgs(srcs []*ir.Source, disc int) ([]value.Value, error) {
	if e.tags != nil {
		return nil, nil
	}
	out := make([]value.Value, len(srcs))
	for i, s := range srcs {
		v, err := e.arg(s)
		if err != nil && i == disc {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// args are the values the sources read in the current scope (TYPES.md §11.1); a source that reads none, which computes Never, leaves only a none value to write, which no caller of args reaches.
func (e *encoder) args(srcs []*ir.Source) ([]value.Value, error) {
	if len(srcs) == 0 {
		return nil, nil
	}
	out := make([]value.Value, len(srcs))
	for i, s := range srcs {
		v, err := e.arg(s)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// arg is the value source s reads: down its wire path from the holding record, from an argument of the enclosing
// application, or from the key of the dependent map s.KeyDepth counts out from the innermost holding the value.
func (e *encoder) arg(s *ir.Source) (value.Value, error) {
	var base value.Value
	switch s.From {
	case types.ArgField:
		if e.sc.rec != nil {
			base = e.sc.rec
		}
	case types.ArgParam:
		if s.Param >= 0 && s.Param < len(e.sc.params) {
			base = e.sc.params[s.Param]
		}
	case types.ArgKey:
		if i := len(e.sc.keys) - 1 - s.KeyDepth; i >= 0 && i < len(e.sc.keys) {
			base = e.sc.keys[i]
		}
	}
	if base == nil {
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyMember)
	}
	return e.follow(base, s.WirePath)
}

// follow reads v down the wire path segs through records and refs, a ref resolved to the entry it names through Pkg.Entry (BINARY.md §4.11); a ref the package cannot resolve is ErrInternal, never a guessed arm.
func (e *encoder) follow(v value.Value, segs []string) (value.Value, error) {
	for len(segs) > 0 {
		r, err := e.deref(v)
		if err != nil {
			return nil, err
		}
		f := wireField(r.T, segs)
		if f == nil || f.Index >= len(r.Fields) {
			return nil, fmt.Errorf(fmtAt, ErrInternal, whyMember)
		}
		v, segs = r.Fields[f.Index], segs[len(f.WirePath):]
	}
	if isNone(v) {
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyMember)
	}
	return v, nil
}

// deref is the record v is, or the entry the ref v names.
func (e *encoder) deref(v value.Value) (*value.Record, error) {
	switch x := v.(type) {
	case *value.Record:
		return x, nil
	case *value.Ref:
		if e.pkg == nil || e.pkg.Entry == nil {
			return nil, fmt.Errorf(fmtAt, ErrInternal, whyEntry)
		}
		if r := e.pkg.Entry(x); r != nil {
			return r, nil
		}
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyEntry)
	}
	return nil, fmt.Errorf(fmtAt, ErrInternal, whyMember)
}

// wireField is the field of a record of type t whose wire path starts segs; nil for none.
func wireField(t types.Type, segs []string) *types.Field {
	for _, f := range recordFields(t) {
		if n := len(f.WirePath); !f.Inline && f.Pairs == nil && n > 0 && n <= len(segs) && slices.Equal(f.WirePath, segs[:n]) {
			return f
		}
	}
	return nil
}

// recordFields are the fields of a record, applied record or case type.
func recordFields(t types.Type) []*types.Field {
	if t == nil {
		return nil
	}
	switch d := t.Base().(type) {
	case *types.RecordType:
		return d.Fields
	case *types.AppliedRecord:
		return d.Rec.Fields
	case *types.CaseType:
		return d.Fields
	}
	return nil
}

// fitters is fits's check of a non-none value per kind of its type; nil for a kind no arm is.
var fitters [types.Error + 1]func(*ir.TypeRef, value.Value) bool

func init() {
	fitters[types.Bool], fitters[types.Int] = isA[*value.Bool], fitsInt
	fitters[types.Float], fitters[types.String] = isA[*value.Float], isA[*value.Str]
	fitters[types.Duration], fitters[types.Enum] = isA[*value.Dur], fitsEnum
	fitters[types.Record], fitters[types.Variant] = fitsRecord, fitsVariant
	fitters[types.Case], fitters[types.List] = fitsCase, isA[*value.List]
	fitters[types.Map], fitters[types.DepMap] = isA[*value.Map], isA[*value.Map]
	fitters[types.Table], fitters[types.Ref] = isA[*value.Table], fitsRef
	fitters[types.LitUnion], fitters[types.Optional] = fitsUnion, fitsElem
	fitters[types.TypeApp] = isA[value.Value]
}

// fits reports v a value of arm type t, the encoder's assertion on the arm its member selects: the kind, the
// declaration and an integer's range; a nested dependent type is judged when it is written.
func fits(t *ir.TypeRef, v value.Value) bool {
	if isNone(v) || int(t.Kind) >= len(fitters) || fitters[t.Kind] == nil {
		return false
	}
	return fitters[t.Kind](t, v)
}

func isA[T value.Value](_ *ir.TypeRef, v value.Value) bool {
	_, ok := v.(T)
	return ok
}

func fitsInt(t *ir.TypeRef, v value.Value) bool {
	x, ok := v.(*value.Int)
	lo, hi, bounded := (types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}).Limits()
	return ok && bounded && x.V >= lo && x.V <= hi
}

func fitsEnum(t *ir.TypeRef, v value.Value) bool {
	x, ok := v.(*value.Member)
	en, isEnum := t.Named.(*ir.Enum)
	return ok && isEnum && x.Enum != nil && x.Enum.Pkg == en.Pkg && x.Enum.Name == en.Name
}

func fitsRecord(t *ir.TypeRef, v value.Value) bool {
	x, ok := v.(*value.Record)
	rec, isRec := t.Named.(*ir.Record)
	return ok && isRec && sameClass(x.T, rec.Pkg, rec.Name, "")
}

func fitsVariant(t *ir.TypeRef, v value.Value) bool {
	x, ok := v.(*value.Record)
	vt, isVariant := t.Named.(*ir.Variant)
	c, isCase := caseOf(x)
	return ok && isVariant && isCase && sameClass(x.T, vt.Pkg, vt.Name, c.Name)
}

func fitsCase(t *ir.TypeRef, v value.Value) bool {
	x, ok := v.(*value.Record)
	vt, isVariant := t.Named.(*ir.Variant)
	return ok && isVariant && t.Case != nil && sameClass(x.T, vt.Pkg, vt.Name, t.Case.Name)
}

func fitsUnion(t *ir.TypeRef, v value.Value) bool {
	if s, ok := wireString(t.Elem, v); ok && slices.Contains(t.Literals, s) {
		return true
	}
	return t.Elem != nil && fits(t.Elem, v)
}

// fitsRef reports a ref into the collection an arm's ref type names, when both name a let.
func fitsRef(t *ir.TypeRef, v value.Value) bool {
	x, ok := v.(*value.Ref)
	if !ok || x.T == nil || t.Ref == nil || t.Ref.Value == "" {
		return ok
	}
	r, isRef := x.T.Base().(*types.RefType)
	if !isRef || r.Target == nil || r.Target.Kind != types.CollLet {
		return true
	}
	return r.Target.Pkg == t.Ref.Pkg && r.Target.Name == t.Ref.Value
}

func fitsElem(t *ir.TypeRef, v value.Value) bool { return t.Elem != nil && fits(t.Elem, v) }
