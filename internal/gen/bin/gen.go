package bingen

import (
	"errors"
	"fmt"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/wire"
)

// Generate is the bin generator (ir.Generator): a file `<value>.cbin` per selected value, each the bytes of binwire.Encode; the `$fns` ride in p.FnsValue's file (WIRE.md §8.6, BINARY.md §5.7). A value past a limit is a wrapped *binwire.LimitError, which build reports as E8155.
func Generate(p *ir.Package, e *ir.Emit) ([]ir.File, error) {
	values, err := selection(p, e)
	if err != nil {
		return nil, err
	}
	methods, failed := ir.DataMethods(p)
	files := make([]ir.File, len(values))
	for i, v := range values {
		content, err := encode(p, v, methods, failed)
		if err != nil {
			return nil, fmt.Errorf(fmtContext, v.Name, err)
		}
		files[i] = ir.File{Path: v.Name + ext, Content: content}
	}
	return files, nil
}

// Paths is the files Generate writes for e, in its order, without encoding them: what a check of colliding outputs needs (DECISIONS 355).
func Paths(p *ir.Package, e *ir.Emit) ([]string, error) {
	values, err := selection(p, e)
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(values))
	for i, v := range values {
		paths[i] = v.Name + ext
	}
	return paths, nil
}

// encode is v's file; its `$` keys are methods', failed their first failure, checked after the value (DECISIONS 128).
func encode(p *ir.Package, v *ir.Value, methods wire.Methods, failed func() error) ([]byte, error) {
	var fns []wire.Fn
	if v.Name == p.FnsValue {
		stored, err := ir.PackageFns(p.Fns)
		if err != nil {
			return nil, fnError(err)
		}
		fns = stored
	}
	b, err := binwire.Encode(&binwire.Input{Pkg: p, Value: v, Methods: methods, Fns: fns})
	if ferr := failed(); ferr != nil {
		return nil, fnError(ferr)
	}
	return b, refusal(err)
}

// refusal keeps a limit as the encoder gave it and makes any other refusal an internal error.
func refusal(err error) error {
	var limit *binwire.LimitError
	if err == nil || errors.As(err, &limit) {
		return err
	}
	return fmt.Errorf(fmtNamed, ErrInternal, err)
}

// fnError is err in this package's words: a stored fn without its stored results is ErrFn naming it; any other error is returned as it is.
func fnError(err error) error {
	var stored *ir.StoredError
	if errors.As(err, &stored) {
		return fmt.Errorf(fmtNamed, ErrFn, stored.Fn)
	}
	return err
}

// selection is the emit's values in listed order, else every public value (WIRE.md §8.1).
func selection(p *ir.Package, e *ir.Emit) ([]*ir.Value, error) {
	if p == nil || e == nil || e.Target != ir.TargetBin {
		return nil, ErrEmit
	}
	byName := make(map[string]*ir.Value, len(p.Values))
	for _, v := range p.Values {
		if v == nil || byName[v.Name] != nil {
			return nil, fmt.Errorf(fmtPackage, ErrValues, p.Name)
		}
		byName[v.Name] = v
	}
	if len(e.Values) == 0 {
		return p.Values, nil
	}
	out := make([]*ir.Value, 0, len(e.Values))
	listed := make(map[string]bool, len(e.Values))
	for _, name := range e.Values {
		if byName[name] == nil || listed[name] {
			return nil, fmt.Errorf(fmtNamed, ErrValues, name)
		}
		listed[name] = true
		out = append(out, byName[name])
	}
	return out, nil
}
