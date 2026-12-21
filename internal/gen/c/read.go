package cgen

import (
	"fmt"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

// reading is one rendering of a column's read at a position, a size_t expression (CL-14): the block whose arrays it names, whether a header function reads them, and the values the steps leave, each a uint64_t expression.
type reading struct {
	b      *block
	col    *clayout.Column
	at     string
	inline bool
	stack  []string
}

// read is col's cell at the position at, rendered from the step table gen/c draws every getter from (CL-14): one value for a code or a Bool, an offset and a length for a string; a column of no cell reads zeros.
func read(b *block, col *clayout.Column, at string, inline bool) ([]string, error) {
	if len(col.Arrays) == 0 && col.Elem == clayout.ElemString {
		return []string{zeroValue, zeroValue}, nil
	}
	if len(col.Arrays) == 0 {
		return []string{zeroValue}, nil
	}
	steps, ok := clayout.Steps(col.Form, col.Coding, col.Elem)
	if !ok {
		return nil, fmt.Errorf(fmtForm, errMalformed, col.Form, col.Coding, col.Path)
	}
	r := &reading{b: b, col: col, at: at, inline: inline}
	for _, s := range steps {
		op := stepOps[s.Op]
		if op == nil {
			return nil, fmt.Errorf(fmtForm, ErrUnbuilt, col.Form, col.Coding, col.Path)
		}
		if err := op(r, s); err != nil {
			return nil, err
		}
	}
	return r.stack, nil
}

// array is the column's array of kind.
func (r *reading) array(kind clayout.ArrayKind) (*clayout.Array, error) {
	for _, a := range r.col.Arrays {
		if a.Kind == kind {
			return a, nil
		}
	}
	return nil, fmt.Errorf(fmtForm, errMalformed, r.col.Form, r.col.Coding, r.col.Path)
}

// where is a step's index: the position, or the value the step before left (popped).
func (r *reading) where(at clayout.At) string {
	if at != clayout.AtCode {
		return r.at
	}
	top := r.stack[len(r.stack)-1]
	r.stack = r.stack[:len(r.stack)-1]
	return top
}

func opLiteral(r *reading, s clayout.Step) error {
	a, err := r.array(s.Of)
	if err == nil {
		r.stack = append(r.stack, fmt.Sprintf(uintMacroFormat, a.Base))
	}
	return err
}

func opWindow(r *reading, s clayout.Step) error {
	a, err := r.array(s.Of)
	if err != nil {
		return err
	}
	text, err := r.window(a, r.where(s.At))
	r.stack = append(r.stack, text)
	return err
}

// opAdd adds the array's base to the value before (CL-06's frame of reference).
func opAdd(r *reading, s clayout.Step) error {
	a, err := r.array(s.Of)
	if err != nil {
		return err
	}
	top := r.stack[len(r.stack)-1]
	r.stack[len(r.stack)-1] = addBase(top, a.Base)
	return nil
}

// opBit is bit at of a bitmap (CL-07).
func opBit(r *reading, s clayout.Step) error {
	a, err := r.array(s.Of)
	if err != nil {
		return err
	}
	name, err := r.b.ref(a, r.inline)
	r.stack = append(r.stack, fmt.Sprintf(bitFormat, name, r.where(s.At)))
	return err
}

// opPair reads a pair dictionary's offset and length at the code before (CL-16).
func opPair(r *reading, s clayout.Step) error {
	code := r.where(s.At)
	for _, kind := range []clayout.ArrayKind{clayout.ArrayPairOffsets, clayout.ArrayPairLengths} {
		a, err := r.array(kind)
		if err != nil {
			return err
		}
		text, err := r.window(a, code)
		if err != nil {
			return err
		}
		r.stack = append(r.stack, addBase(text, a.Base))
	}
	return nil
}

// window is the code of a packed or typed array at an index (CL-11, CL-12): zero for a literal.
func (r *reading) window(a *clayout.Array, at string) (string, error) {
	if a.Bytes == nil && a.Words == nil && a.Shares == "" {
		return zeroValue, nil
	}
	name, err := r.b.ref(a, r.inline)
	switch {
	case err != nil:
		return "", err
	case a.Words != nil:
		return fmt.Sprintf(wordFormat, name, at), nil
	case a.Count*a.Width >= window32Positions:
		return "", fmt.Errorf(fmtForm, ErrUnbuilt, r.col.Form, r.col.Coding, r.col.Path)
	case a.Width <= window32Width:
		return fmt.Sprintf(bits32Format, name, at, a.Width, a.Width), nil
	}
	return fmt.Sprintf(bits64Format, name, at, a.Width, a.Width), nil
}

// addBase is value plus base, as uint64_t.
func addBase(value string, base uint64) string {
	switch {
	case base == 0:
		return value
	case value == zeroValue:
		return fmt.Sprintf(uintMacroFormat, base)
	}
	return fmt.Sprintf(addFormat, base, value)
}
