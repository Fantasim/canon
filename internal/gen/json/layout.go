package jsongen

import (
	"fmt"
	"path"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// selection is the emit's values (ir.EmitValues), its refusal ErrValues.
func selection(p *ir.Package, e *ir.Emit) ([]*ir.Value, error) {
	values, err := ir.EmitValues(p, e)
	if err != nil {
		return nil, fmt.Errorf(fmtWrapped, ErrValues, err)
	}
	return values, nil
}

// layout is each value's path in Dir: FileName in file mode, else `<value>.json` (decision 127).
func layout(e *ir.Emit, values []*ir.Value) ([]string, error) {
	if e.FileName == "" {
		paths := make([]string, len(values))
		for i, v := range values {
			paths[i] = v.Name + ir.JSONExt
		}
		return paths, nil
	}
	if !strings.HasSuffix(e.FileName, ir.JSONExt) || path.Base(e.FileName) != e.FileName || len(values) != 1 {
		return nil, fmt.Errorf(fmtCount, ErrFileMode, e.FileName, len(values))
	}
	return []string{e.FileName}, nil
}
