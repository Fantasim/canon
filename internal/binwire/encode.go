package binwire

import (
	"encoding/binary"
	"fmt"
	"math"
	"unicode/utf8"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// Input is what Encode reads: the value, its package (Entry, FnsValue, Fns), its `$` keys (ir.DataMethods) and, for
// the package's `$fns` carrier only, the package functions (ir.PackageFns of Pkg.Fns).
type Input struct {
	Pkg     *ir.Package
	Value   *ir.Value
	Methods wire.Methods
	Fns     []wire.Fn
}

// Encode is the value's binary data file, `<value>.cbin` (BINARY.md §2-§5): one byte sequence per value. A value past a limit of §7 is a *LimitError (E8155); a list of a zero-size type is ErrNoForm; Fns given for a value that is not Pkg.FnsValue, or a value unlike its type, is ErrInternal.
func Encode(in *Input) ([]byte, error) {
	if in == nil || in.Pkg == nil || in.Value == nil {
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyInput)
	}
	if err := checkSchema(in.Value); err != nil {
		return nil, err
	}
	fns, err := carried(in)
	if err != nil {
		return nil, err
	}
	e := newEncoder(in.Value.Name, in.Pkg, methodsOf(in.Methods))
	return e.file(in.Value, fns, in.Fns)
}

// carried is the package's stored fns when in.Value carries them (BINARY.md §5.7: Pkg.FnsValue, and fns to carry).
func carried(in *Input) ([]*ir.ExportFn, error) {
	var stored []*ir.ExportFn
	if in.Value.Name == in.Pkg.FnsValue {
		stored = storedFns(in.Pkg.Fns)
	}
	if len(stored) != len(in.Fns) {
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyFns)
	}
	return stored, nil
}

// storedFns are the stored fns of fns, in order.
func storedFns(fns []*ir.ExportFn) []*ir.ExportFn {
	var out []*ir.ExportFn
	for _, fn := range fns {
		if storedFn(fn) {
			out = append(out, fn)
		}
	}
	return out
}

// results gives a record's stored results, in the order of its class's stored fns.
type results func(r *value.Record, fns []*ir.ExportFn) ([]wire.Fn, error)

// methodsOf is the results m gives: one per stored fn, else ErrInternal.
func methodsOf(m wire.Methods) results {
	return func(r *value.Record, fns []*ir.ExportFn) ([]wire.Fn, error) {
		var out []wire.Fn
		if m != nil {
			out = m(r)
		}
		if len(out) != len(fns) {
			return nil, fmt.Errorf(fmtCount, ErrInternal, len(out), len(fns))
		}
		return out, nil
	}
}

// encoder writes one value's rows into out: level is the current value's nesting (BINARY.md §7), path the steps to it, sc what a type argument reads there (member.go); dry writes nothing (Limits); tags, when set, are the dependent tags each decoded value holds, outermost first; shared, when set, are the nodes Limits judged, steps the values met and deepest the deepest level entered (shared.go).
type encoder struct {
	name    string
	pkg     *ir.Package
	results results
	dry     bool
	out     pager
	level   int
	path    []step
	sc      scope
	zero    map[*ir.TypeRef]bool
	plans   plans
	tags    map[value.Value][]uint64
	shared  *shared
	steps   int
	deepest int
}

func newEncoder(name string, pkg *ir.Package, r results) *encoder {
	return &encoder{name: name, pkg: pkg, results: r, zero: map[*ir.TypeRef]bool{}, plans: plans{}}
}

// valueEncoders dispatches a value written as its own bytes on its type's kind (DECISIONS 26); nil has no form.
var valueEncoders [types.Error + 1]func(*encoder, *ir.TypeRef, value.Value) error

func init() {
	valueEncoders = kindTable((*encoder).boolean, (*encoder).integer, (*encoder).float, (*encoder).str,
		(*encoder).duration, (*encoder).enum, (*encoder).record, (*encoder).variant, (*encoder).caseValue,
		(*encoder).optional, (*encoder).list, (*encoder).mapValue, (*encoder).mapValue, (*encoder).nestedTable,
		(*encoder).ref, (*encoder).union, (*encoder).dependent)
}

// value writes v as a value of t anywhere outside a bit area (BINARY.md §4); Limits judges a node it meets again once (shared.go).
func (e *encoder) value(t *ir.TypeRef, v value.Value) error {
	if int(t.Kind) >= len(valueEncoders) || valueEncoders[t.Kind] == nil {
		return fmt.Errorf(fmtKind, ErrNoForm, t.Kind)
	}
	e.steps++
	if e.out.n > MaxFileBytes {
		return checkFile(e.name, e.out.n)
	}
	if e.shared != nil && memoized(v) {
		return e.once(t, v)
	}
	return e.write(t, v)
}

// write writes v as a value of t.
func (e *encoder) write(t *ir.TypeRef, v value.Value) error {
	if err := e.noneIn(t.NoneArgs); err != nil {
		return err
	}
	return valueEncoders[t.Kind](e, t, v)
}

// child writes v, one level below the current value (BINARY.md §7), at the step s.
func (e *encoder) child(t *ir.TypeRef, v value.Value, s step) error {
	return e.below(s, func() error {
		if err := e.judgeDepth(t); err != nil {
			return err
		}
		return e.value(t, v)
	})
}

// below runs write one level down at the step s; deepest keeps the deepest level entered, an upper bound of the deepest judged.
func (e *encoder) below(s step, write func() error) error {
	e.level++
	e.deepest = max(e.deepest, e.level)
	e.path = append(e.path, s)
	err := write()
	e.path = e.path[:len(e.path)-1]
	e.level--
	return err
}

// mismatch is ErrInternal for a value v unlike its type t.
func mismatch(t *ir.TypeRef, v value.Value) error {
	return fmt.Errorf(fmtValue, ErrInternal, v, t.Kind)
}

func (e *encoder) raw(b ...byte) {
	if !e.dry {
		put(&e.out, b)
	}
}

func (e *encoder) uvarint(x uint64) {
	if !e.dry {
		putVarint(&e.out, x, appendUvarint)
	}
}

func (e *encoder) svarint(n int64) {
	if !e.dry {
		putVarint(&e.out, n, appendSvarint)
	}
}

func (e *encoder) bits(set []bool) {
	if !e.dry {
		e.out.tmp = appendBits(e.out.tmp[:0], set)
		put(&e.out, e.out.tmp)
	}
}

// count writes a collection's count, at most MaxCount (BINARY.md §7).
func (e *encoder) count(n int) error {
	if n < 0 || n > MaxCount {
		return e.checkCount(n)
	}
	e.uvarint(uint64(n))
	return nil
}

// boolean is one byte, 00 or 01 (BINARY.md §4.1).
func (e *encoder) boolean(t *ir.TypeRef, v value.Value) error {
	x, ok := v.(*value.Bool)
	if !ok {
		return mismatch(t, v)
	}
	e.raw(boolByte(x.V))
	return nil
}

// boolByte is 01 for true, 00 for false.
func boolByte(v bool) byte {
	if v {
		return 1
	}
	return 0
}

// integer is a svarint for a signed type, else a uvarint, within the type (BINARY.md §4.1).
func (e *encoder) integer(t *ir.TypeRef, v value.Value) error {
	x, ok := v.(*value.Int)
	if !ok {
		return mismatch(t, v)
	}
	if lo, hi, ok := (types.Basic{K: types.Int, Bits: t.Bits, Signed: t.Signed}).Limits(); !ok || x.V < lo || x.V > hi {
		return fmt.Errorf(fmtAt, ErrInternal, whyRange)
	}
	return e.intOf(t.Signed, x.V)
}

// intOf is n as a svarint when signed, else as a uvarint, which a negative n has not.
func (e *encoder) intOf(signed bool, n int64) error {
	switch {
	case signed:
		e.svarint(n)
	case n < 0:
		return fmt.Errorf(fmtAt, ErrInternal, whyRange)
	default:
		e.uvarint(uint64(n))
	}
	return nil
}

// float is IEEE little-endian, 8 bytes or 4 for Float32; −0.0 is written +0.0 (BINARY.md §4.1).
func (e *encoder) float(t *ir.TypeRef, v value.Value) error {
	x, ok := v.(*value.Float)
	if !ok {
		return mismatch(t, v)
	}
	f := x.V
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return fmt.Errorf(fmtAt, ErrInternal, whyRange)
	}
	if f == 0 {
		f = 0
	}
	if t.Bits == types.Float32Type.Bits {
		e.raw(binary.LittleEndian.AppendUint32(nil, math.Float32bits(float32(f)))...)
		return nil
	}
	e.raw(binary.LittleEndian.AppendUint64(nil, math.Float64bits(f))...)
	return nil
}

// str is a String or an asset: its byte length, then its UTF-8 (BINARY.md §4.1).
func (e *encoder) str(t *ir.TypeRef, v value.Value) error {
	x, ok := v.(*value.Str)
	if !ok {
		return mismatch(t, v)
	}
	return e.text(x.V)
}

// text is s as a String (BINARY.md §4.1).
func (e *encoder) text(s string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf(fmtAt, ErrInternal, whyText)
	}
	e.uvarint(uint64(len(s)))
	if !e.dry {
		put(&e.out, s)
	}
	return nil
}

// duration is the svarint of its milliseconds (BINARY.md §4.1).
func (e *encoder) duration(t *ir.TypeRef, v value.Value) error {
	x, ok := v.(*value.Dur)
	if !ok {
		return mismatch(t, v)
	}
	if x.Ms < -types.DurationLimit || x.Ms > types.DurationLimit {
		return fmt.Errorf(fmtAt, ErrInternal, whyRange)
	}
	e.svarint(x.Ms)
	return nil
}

// enum is the uvarint of the member's ordinal, retired members counted (BINARY.md §4.2).
func (e *encoder) enum(t *ir.TypeRef, v value.Value) error {
	x, ok := v.(*value.Member)
	en, isEnum := t.Named.(*ir.Enum)
	if !ok || !isEnum || x.Enum == nil || x.Index < 0 || x.Index >= len(en.Members) || x.Enum.Name != en.Name || x.Enum.Pkg != en.Pkg {
		return mismatch(t, v)
	}
	e.uvarint(uint64(x.Index))
	return nil
}

// optional is one byte, 00 for none, or 01 then the value (BINARY.md §4.3); it adds no level.
func (e *encoder) optional(t *ir.TypeRef, v value.Value) error {
	if isNone(v) {
		e.raw(0)
		return nil
	}
	e.raw(1)
	return e.value(t.Elem, v)
}

// isNone reports none, or the nil an absent value can be.
func isNone(v value.Value) bool {
	_, none := v.(*value.None)
	return none || v == nil
}
