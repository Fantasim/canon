package conform

import (
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// selfFn is the value of the precomputed method name of root, the record or case a read starts at, nil when it has none; its error ends Fill.
type selfFn func(root value.Value, name string) (value.Value, error)

// roots are where a call's reads start: its receiver, and its arguments with their declared types (CONFORMANCE.md §2.3).
type roots struct {
	recv  value.Value
	args  []value.Value
	types []types.Type
}

// project is the value at each read, of self or of a structured parameter, and their key (CONFORMANCE.md §6.1, §6.4); ErrUnsupported breaks DECISIONS 204.
func project(at roots, reads []*ir.Read, method selfFn) ([]value.Value, string, error) {
	out := make([]value.Value, len(reads))
	for i, r := range reads {
		root, ty, ok := at.root(r)
		if !ok {
			return nil, "", ErrUnsupported
		}
		v, err := read(root, ty, r, method)
		if err != nil {
			return nil, "", err
		}
		if v == nil {
			return nil, "", ErrUnsupported
		}
		out[i] = v
	}
	key, ok := keysOf(out)
	if !ok {
		return nil, "", ErrUnsupported
	}
	return out, key, nil
}

// root is the value r starts at with its type: the receiver's own, or the structured argument's declared one.
func (at roots) root(r *ir.Read) (value.Value, types.Type, bool) {
	p, isParam := r.Root()
	switch {
	case !isParam && at.recv != nil:
		return at.recv, at.recv.Type(), true
	case !isParam || p >= len(at.args) || p >= len(at.types):
		return nil, nil, false
	}
	return at.args[p], at.types[p], true
}

// read is root's value at r's path, a precomputed method read like a field, or a presence read's Bool (CONFORMANCE.md §2.2, §2.3).
func read(root value.Value, ty types.Type, r *ir.Read, method selfFn) (value.Value, error) {
	v := walk(root, ty, r.Path)
	switch {
	case r.Presence:
		return presence(v), nil
	case v != nil || len(r.Path) != 1:
		return v, nil
	}
	return method(root, r.Path[0])
}

// walk is v, of type ty, at path; a path through none reads none of the type the path ends on, a step v cannot take nil.
func walk(v value.Value, ty types.Type, path []string) value.Value {
	for i, name := range path {
		if _, none := v.(*value.None); none {
			return absent(ty, path[i:])
		}
		if v == nil {
			return nil
		}
		v, ty = step(v, ty, name)
	}
	return v
}

// step is one step of a path from v, of type ty: at a variant a case step, v when it holds that case, else none (DECISIONS 524); else a field.
func step(v value.Value, ty types.Type, name string) (value.Value, types.Type) {
	rec, ok := v.(*value.Record)
	if !ok {
		return nil, nil
	}
	ty = unwrapOptional(ty)
	if _, atVariant := baseOf(ty).(*types.VariantType); !atVariant {
		return field(rec, name)
	}
	c, isCase := rec.T.Base().(*types.CaseType)
	switch {
	case !isCase:
		return nil, nil
	case c.Name != name:
		return absent(ty, []string{name}), typeAt(ty, name)
	}
	return v, c
}

// absent is the none a path reads past an absent step: of the type the steps rest reach from ty, made optional (the read's own type).
func absent(ty types.Type, rest []string) value.Value {
	for _, name := range rest {
		next := typeAt(ty, name)
		if next == nil {
			break
		}
		ty = next
	}
	if _, isOpt := baseOf(ty).(*types.OptionalType); !isOpt {
		ty = &types.OptionalType{Elem: ty}
	}
	return &value.None{T: ty}
}

// typeAt is the type step name reaches from ty: a variant's case, else a field's type or a method's result; nil for none.
func typeAt(ty types.Type, name string) types.Type {
	ty = unwrapOptional(ty)
	if v, isVariant := baseOf(ty).(*types.VariantType); isVariant {
		if i := slices.IndexFunc(v.Cases, func(c *types.CaseType) bool { return c.Name == name }); i >= 0 {
			return v.Cases[i]
		}
		return nil
	}
	fields, methods := members(ty)
	if i := slices.IndexFunc(fields, func(f *types.Field) bool { return f.Name == name }); i >= 0 {
		return fields[i].Type
	}
	if i := slices.IndexFunc(methods, func(m *types.Method) bool { return m.Name == name && m.Type != nil }); i >= 0 {
		return methods[i].Type.Result
	}
	return nil
}

// unwrapOptional is T for T?, else ty.
func unwrapOptional(ty types.Type) types.Type {
	if o, isOpt := baseOf(ty).(*types.OptionalType); isOpt {
		return o.Elem
	}
	return ty
}

// baseOf is ty's base, nil for none.
func baseOf(ty types.Type) types.Type {
	if ty == nil {
		return nil
	}
	return ty.Base()
}

// presence is a Bool of whether v is there, nil when the path could not be read.
func presence(v value.Value) value.Value {
	if v == nil {
		return nil
	}
	_, none := v.(*value.None)
	return &value.Bool{V: !none}
}

// field is a record or case value's field name with its declared type; nil when rec has none, or for an input, unknown at build time.
func field(rec *value.Record, name string) (value.Value, types.Type) {
	fields, _ := members(rec.T)
	for i, f := range fields {
		if f.Name == name && i < len(rec.Fields) {
			return rec.Fields[i], f.Type
		}
	}
	return nil, nil
}

// members are the fields and methods of a record, an applied record or a case; none for any other type.
func members(ty types.Type) ([]*types.Field, []*types.Method) {
	switch d := baseOf(ty).(type) {
	case *types.RecordType:
		return d.Fields, d.Methods
	case *types.AppliedRecord:
		return d.Rec.Fields, d.Rec.Methods
	case *types.CaseType:
		return d.Fields, d.Methods
	}
	return nil, nil
}
