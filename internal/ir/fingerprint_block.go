package ir

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"github.com/fantasim/canonlang/internal/types"
)

// block appends `type @N …` and the lines of the named type or the coded table's id numbered n (FINGERPRINT.md §4.5).
func (fp *fingerprint) block(b []byte, n int, at fpBlock) ([]byte, error) {
	if at.id != nil {
		return idBlock(b, n, at.id)
	}
	switch x := at.named.(type) {
	case *Record:
		return fp.body(fmt.Appendf(b, fpRecordHead, n, x.Params), fpIndent, x.Fields, x.Methods)
	case *Variant:
		b = fmt.Appendf(b, fpVariantHead, n, jsonText(x.Tag))
		var err error
		for _, c := range x.Cases {
			b = fmt.Appendf(b, fpCaseLine, jsonText(c.Wire))
			if b, err = fp.body(b, fpIndent+fpIndent, c.Fields, c.Methods); err != nil {
				return nil, err
			}
		}
		return b, nil
	case *Enum:
		return enumBlock(b, n, x)
	}
	return nil, fmt.Errorf("%w: named type %T", ErrFingerprint, at.named)
}

// idBlock appends a coded table's id: its code type, then one member line per entry, retired included, by code ascending; entry order is never read (FINGERPRINT.md §4.5, DECISIONS 621).
func idBlock(b []byte, n int, set *IDSet) ([]byte, error) {
	codes := types.Basic{K: types.Int, Bits: set.Bits, Signed: set.Signed}.String()
	if codes == "" || len(set.Keys) != len(set.Codes) {
		return nil, fmt.Errorf("%w: id of %s", ErrFingerprint, set.Table)
	}
	byCode := make([]int, len(set.Codes))
	for i := range byCode {
		byCode[i] = i
	}
	slices.SortStableFunc(byCode, func(i, j int) int { return cmp.Compare(set.Codes[i], set.Codes[j]) })
	b = fmt.Appendf(b, fpIDHead, n, codes)
	for _, i := range byCode {
		b = fmt.Appendf(b, fpMemberLine, jsonText(set.Keys[i]), strconv.FormatInt(set.Codes[i], decimalBase))
	}
	return b, nil
}

// enumBlock appends an enum's head and one member line per member, retired included.
func enumBlock(b []byte, n int, e *Enum) ([]byte, error) {
	wire, codes := fpWireString, fpNone
	if e.JSONCodes {
		wire = fpWireCode
	}
	if e.Codes != nil {
		codes = types.Basic{K: e.Codes.Kind, Bits: e.Codes.Bits, Signed: e.Codes.Signed}.String()
		if e.Codes.Kind != types.Int || codes == "" {
			return nil, fmt.Errorf("%w: @codes type of %s", ErrFingerprint, e.QName())
		}
	}
	b = fmt.Appendf(b, fpEnumHead, n, wire, codes)
	for _, m := range e.Members {
		code := fpNone
		if e.Codes != nil {
			code = strconv.FormatInt(m.Code, decimalBase)
		}
		b = fmt.Appendf(b, fpMemberLine, jsonText(m.Wire), code)
	}
	return b, nil
}

// body appends the field lines, then the `fn` lines, of a record or case at indent.
func (fp *fingerprint) body(b []byte, indent string, fields []*Field, methods []*ExportFn) ([]byte, error) {
	var err error
	for _, f := range fields {
		if f.Input != nil {
			continue
		}
		if b, err = fp.field(b, indent, f); err != nil {
			return nil, fmt.Errorf("field %s: %w", f.Name, err)
		}
	}
	for _, m := range precomputed(methods) {
		if b, err = fp.fnLine(b, indent, fpDollar+m.Name, m); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// field appends `field <path|inline|pairs> type opt= none= unit= enc=` (§4.5).
func (fp *fingerprint) field(b []byte, indent string, f *Field) ([]byte, error) {
	if int(f.Enc) >= len(fpEncNames) {
		return nil, fmt.Errorf("%w: encoding %d", ErrFingerprint, f.Enc)
	}
	var path []byte
	switch {
	case f.Inline:
		path = []byte(fpInline)
	case f.Pairs != nil:
		path = fmt.Appendf(nil, fpPairs, jsonText(f.Pairs.Keys[0]), jsonText(f.Pairs.Keys[1]), f.Pairs.Slots)
	case len(f.WirePath) == 0:
		return nil, fmt.Errorf("%w: no wire path", ErrFingerprint)
	default:
		path = appendPath(f.WirePath)
	}
	typ, err := fp.typ(&f.Type)
	if err != nil {
		return nil, err
	}
	opt, none, unit := fpOptNo, fpNone, fpNone
	if f.Optional {
		opt, none = fpOptYes, fpNull
		if f.NoneWire != nil {
			none = string(f.NoneWire)
		}
	}
	if holdsDuration(&f.Type) {
		unit = f.Unit.String()
	}
	return fmt.Appendf(b, fpFieldLine, indent, path, typ, opt, none, unit, fpEncNames[f.Enc]), nil
}

// fnLine appends `fn <key> <type>`: the result, under one map level per finite parameter.
func (fp *fingerprint) fnLine(b []byte, indent, key string, fn *ExportFn) ([]byte, error) {
	params := make([][]byte, len(fn.Params))
	for i, p := range fn.Params {
		typ, err := fp.typ(&p.Type)
		if err != nil {
			return nil, err
		}
		params[i] = typ
	}
	typ, err := fp.typ(&fn.Result)
	if err != nil {
		return nil, err
	}
	for _, p := range slices.Backward(params) {
		typ = fmt.Appendf(nil, fpMap, joinForms(p, typ))
	}
	return fmt.Appendf(b, fpFnLine, indent, jsonText(key), typ), nil
}

// holdsDuration says whether t holds a Duration outside named types (FINGERPRINT.md §4.5).
func holdsDuration(t *TypeRef) bool {
	switch t.Kind {
	case types.Duration:
		return true
	case types.Enum, types.Record, types.Variant:
		return false
	case types.TypeApp:
		d, ok := t.Named.(*Dependent)
		for i := 0; ok && i < len(d.Branches); i++ {
			if holdsDuration(&d.Branches[i].Type) {
				return true
			}
		}
		return false
	default:
		return t.Elem != nil && holdsDuration(t.Elem)
	}
}
