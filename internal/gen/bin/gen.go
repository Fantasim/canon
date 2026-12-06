package bingen

import (
	"errors"
	"fmt"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/wire"
)

// Generate is the bin generator (ir.Generator): a file `<value>.cbin` per selected value, each the bytes of binwire.Encode; the `$fns` ride in p.FnsValue's file (WIRE.md §8.6, BINARY.md §5.7). A value past the file-size limit is a wrapped *binwire.LimitError, which build reports as E8155 fileSize; any other encoder refusal is ErrInternal.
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
	if err := fnError(failed()); err != nil {
		return nil, err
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

// encode is v's file; its `$` keys are methods', failed their first failure, checked after the value (DECISIONS 128). Value.Schema is the fingerprint of the file written for it, the `$fns` included for their carrier (DECISIONS 128, 611).
func encode(p *ir.Package, v *ir.Value, methods wire.Methods, failed func() error) ([]byte, error) {
	var fns []*ir.ExportFn
	var stored []wire.Fn
	if v.Name == p.FnsValue {
		fns = p.Fns
		w, err := ir.PackageFns(fns)
		if err != nil {
			return nil, fnError(err)
		}
		stored = w
	}
	schema, err := ir.Schema(p.Name, v.Name, &v.Type, fns)
	if err != nil {
		return nil, err
	}
	if v.Schema != "" && v.Schema != schema {
		return nil, fmt.Errorf(fmtDeclared, ErrSchema, v.Schema, schema)
	}
	b, err := binwire.Encode(&binwire.Input{Pkg: p, Value: v, Methods: methods, Fns: stored})
	if ferr := failed(); ferr != nil {
		return nil, fnError(ferr)
	}
	return b, refusal(err)
}

// refusal passes the file size limit, the one limit stage E leaves to build (E8155 fileSize), as the encoder gave it; any other refusal, any other limit included (check judged them through binwire.Limits), is ErrInternal with the encoder's error in its chain.
func refusal(err error) error {
	var limit *binwire.LimitError
	if err == nil || errors.As(err, &limit) && limit.What == binwire.LimitFile {
		return err
	}
	return fmt.Errorf(fmtWrapped, ErrInternal, err)
}

// fnError is err in this package's words: a stored fn without its stored results is ErrFn naming it; any other error is returned as it is.
func fnError(err error) error {
	var stored *ir.StoredError
	if errors.As(err, &stored) {
		return fmt.Errorf(fmtNamed, ErrFn, stored.Fn)
	}
	return err
}

// selection is the emit's values (ir.EmitValues), its refusal ErrValues; a package or emit that is no bin emit's is ErrEmit.
func selection(p *ir.Package, e *ir.Emit) ([]*ir.Value, error) {
	if p == nil || e == nil || e.Target != ir.TargetBin {
		return nil, ErrEmit
	}
	values, err := ir.EmitValues(p, e)
	if err != nil {
		return nil, fmt.Errorf(fmtWrapped, ErrValues, err)
	}
	return values, nil
}
