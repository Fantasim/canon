package cgen

import (
	_ "embed"
	"fmt"
	"slices"

	cppruntime "github.com/fantasim/canonlang/internal/gen/cpp/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

//go:embed text/defines.txt
var definesText string

// definesFile is <last>.defines.gen.h, the bytes C++ writes, nil when no enum, constant or coded table has @cpp(defines:) (CODEGEN.md §7.9, §8a.1 CS-01; DECISIONS 733): stage E has judged its names and types.
func definesFile(p *ir.Package) ([]byte, error) {
	var w writer
	for _, d := range ir.CppDefineLines(p) {
		text, err := defineValue(d)
		if err != nil {
			return nil, err
		}
		w.line(0, cppruntime.DefineFormat, d.Name, text)
	}
	if w.b.Len() == 0 {
		return nil, nil
	}
	return fmt.Appendf(nil, definesText, p.Dir, w.String()), nil
}

// defineValue is a define's value as C++ writes it: a coded table entry's code, a member's code under @codes else its
// position, a constant's literal (a Bool 0 or 1, a string with C++'s escapes, bytes past 0x7f as they are).
func defineValue(d ir.CppDefine) (string, error) {
	switch {
	case d.Table != nil:
		set := d.Table.Type.Coded
		i := slices.Index(set.Keys, d.Key)
		if i < 0 || i >= len(set.Codes) {
			return "", fmt.Errorf(fmtDefineKey, errMalformed, d.Key)
		}
		return defineInt(set.Codes[i]), nil
	case d.Const == nil:
		return defineInt(memberDefine(d.Enum, d.Member)), nil
	}
	switch x := d.Const.V.(type) {
	case *value.Int:
		return defineInt(x.V), nil
	case *value.Bool:
		if x.V {
			return defineInt(1), nil
		}
		return defineInt(0), nil
	case *value.Str:
		return quote(x.V, false), nil
	case *value.Member:
		if e, ok := d.Const.Type.Named.(*ir.Enum); ok && x.Index >= 0 && x.Index < len(e.Members) {
			return defineInt(memberDefine(e, e.Members[x.Index])), nil
		}
	}
	return "", fmt.Errorf(fmtDefine, errMalformed, d.Name)
}

// memberDefine is a member's define value: its code under @codes, else its position.
func memberDefine(e *ir.Enum, m *ir.EnumMember) int64 {
	if e.Codes == nil {
		return int64(m.Index)
	}
	return m.Code
}
