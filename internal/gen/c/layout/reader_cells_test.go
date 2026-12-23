package clayout_test

import (
	"fmt"
	"math"
	"math/bits"
	"slices"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
	"github.com/fantasim/canonlang/internal/ir"
)

// checkArrays checks that c's (form, coding, element) is one the step table reads (CL-14), that each array
// holds what its form says for rows rows, and that a shared array names an array.
func checkArrays(c *clayout.Column, rows int) error {
	if _, ok := clayout.Steps(c.Form, c.Coding, c.Elem); !ok {
		return fmt.Errorf("column %q: form %d coding %d elem %d is in no step table entry", c.Path, c.Form, c.Coding, c.Elem)
	}
	for _, a := range c.Arrays {
		if a.Kind == clayout.ArrayBitmap && (len(a.Words) != (rows+63)/64 || a.Count != rows) {
			return fmt.Errorf("%s: %d words for %d rows", a.Name, len(a.Words), rows)
		}
		if a.Kind == clayout.ArrayCodes && len(a.Bytes) > 0 && len(a.Bytes) < (a.Count*a.Width+7)/8+3 {
			return fmt.Errorf("%s: %d bytes for %d codes of %d bits", a.Name, len(a.Bytes), a.Count, a.Width)
		}
	}
	return nil
}

// arrays are a column's arrays by what they hold: its presence (or non-empty) bitmap, rank directory,
// dictionary, codes, lengths, raw floats and pair dictionary.
type arrays struct {
	bitmap, rank, dict, codes, lengths, floats, pairOff, pairLen *clayout.Array
}

func arraysOf(c *clayout.Column) arrays {
	var out arrays
	for _, a := range c.Arrays {
		switch a.Kind {
		case clayout.ArrayBitmap:
			if out.bitmap == nil {
				out.bitmap = a
			} else {
				out.codes = a
			}
		case clayout.ArrayRank:
			out.rank = a
		case clayout.ArrayDict:
			out.dict = a
		case clayout.ArrayCodes:
			out.codes = a
		case clayout.ArrayLengths:
			out.lengths = a
		case clayout.ArrayFloat32, clayout.ArrayFloat64:
			if c.Coding == clayout.CodingFloatDict && out.dict == nil {
				out.dict = a
			} else {
				out.floats = a
			}
		case clayout.ArrayPairOffsets:
			out.pairOff = a
		case clayout.ArrayPairLengths:
			out.pairLen = a
		}
	}
	if c.Form == clayout.FormDense && c.Elem == clayout.ElemBool && out.codes == nil {
		out.codes, out.bitmap = out.bitmap, nil
	}
	return out
}

// cellAt is row's presence, code and length as canon_c.h reads them, from the arrays alone (CL-06-CL-08,
// CL-11, CL-12, CL-16); an absent cell reads 0, 0.
func cellAt(c *clayout.Column, row int) (bool, uint64, uint64) {
	a := arraysOf(c)
	present, idx := presence(c, a, row)
	if !present {
		return false, 0, 0
	}
	return decode(c, a, row, idx)
}

// presence is whether row's cell is present, and the index its codes sit at: the row, or its rank.
func presence(c *clayout.Column, a arrays, row int) (bool, int) {
	switch c.Form {
	case clayout.FormConstant:
		return len(c.Arrays) > 0, row
	case clayout.FormSentinel:
		return packed(a.codes, row) != a.codes.Sentinel, row
	case clayout.FormBitmapDense, clayout.FormBitmapConstant:
		return bit(a.bitmap, row), row
	case clayout.FormBitmapRank:
		return bit(a.bitmap, row), rank(a.bitmap, a.rank, row)
	}
	return true, row
}

func decode(c *clayout.Column, a arrays, row, idx int) (bool, uint64, uint64) {
	switch c.Coding {
	case clayout.CodingIdentity:
		return true, uint64(idx) + a.codes.Base, 0
	case clayout.CodingDict:
		return true, typed(a.dict, int(elem(a.codes, idx))), 0
	case clayout.CodingRaw:
		return true, floatBits(c, a.floats, idx), 0
	case clayout.CodingFloatDict:
		return true, floatBits(c, a.dict, int(elem(a.codes, idx))), 0
	case clayout.CodingLengths:
		return true, elem(a.codes, idx), elem(a.lengths, idx)
	case clayout.CodingPairs:
		i := int(elem(a.codes, idx))
		return true, elem(a.pairOff, i), elem(a.pairLen, i)
	}
	if c.Form == clayout.FormDense && c.Elem == clayout.ElemBool {
		return true, b2u(bit(a.codes, row)) + a.codes.Base, 0
	}
	return true, elem(a.codes, idx), 0
}

func bit(bm *clayout.Array, row int) bool { return bm.Words[row/64]>>(row%64)&1 == 1 }

// rank is CL-08's rank(r) = rk[r/64] + popcount(bm[r/64] & (2^(r mod 64) − 1)).
func rank(bm, rk *clayout.Array, row int) int {
	return int(typed(rk, row/64)) + bits.OnesCount64(bm.Words[row/64]&(1<<(row%64)-1))
}

// elem is element i of an array with its base: a literal's base, a packed code, a typed element.
func elem(a *clayout.Array, i int) uint64 {
	if a.Bytes == nil && a.Words == nil {
		return a.Base
	}
	if a.Kind == clayout.ArrayRank || a.Kind == clayout.ArrayDict {
		return typed(a, i)
	}
	return packed(a, i) + a.Base
}

// typed is element i of a typed array, a signed one sign-extended from its width.
func typed(a *clayout.Array, i int) uint64 {
	x := a.Words[i]
	if a.Signed && a.Width < 64 && x>>(a.Width-1)&1 == 1 {
		x |= ^uint64(0) << a.Width
	}
	return x
}

// floatBits are a float element's bits in the column's own kind: a binary32 array widened for a Float column.
func floatBits(c *clayout.Column, a *clayout.Array, i int) uint64 {
	x := elem(a, i)
	if a.Kind == clayout.ArrayFloat32 && c.Kind == clayout.CellFloat64 {
		return math.Float64bits(float64(math.Float32frombits(uint32(x))))
	}
	return x
}

// packed is code i of a packed array through the window its width reads: 4 bytes up to 25 bits, 8 up to
// 57, a typed 64-bit word past that (CL-11); a short tail panics.
func packed(a *clayout.Array, i int) uint64 {
	if a.Words != nil {
		return a.Words[i]
	}
	if a.Width == 0 {
		return 0
	}
	pos := i * a.Width
	var win uint64
	for j := range 4 + 4*b2i(a.Width > 25) {
		win |= uint64(a.Bytes[pos/8+j]) << (8 * j)
	}
	return win >> (pos % 8) & (1<<a.Width - 1)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// endsAt is a list's begin and end at row (CL-09): dense ends, or sparse ends found by rank, an empty row
// ending where it begins.
func endsAt(c *clayout.Column, row int) (uint64, uint64) {
	a := arraysOf(c)
	switch c.Form {
	case clayout.FormEnds:
		begin := uint64(0)
		if row > 0 {
			begin = elem(a.codes, row-1)
		}
		return begin, elem(a.codes, row)
	case clayout.FormSparseEnds:
		k, begin := rank(a.bitmap, a.rank, row), uint64(0)
		if k > 0 {
			begin = elem(a.codes, k-1)
		}
		if !bit(a.bitmap, row) {
			return begin, begin
		}
		return begin, elem(a.codes, k)
	}
	return 0, 0
}

// member is the position of the member of enum t a cell's code names: the code itself, or the member of that code of another package's @codes enum (DECISIONS 754 (3)).
func (r *reader) member(t *ir.TypeRef, code uint64) (int, error) {
	en, _ := t.Named.(*ir.Enum)
	if en == nil || en.Codes == nil || en.Pkg == r.pkg {
		return int(code), nil
	}
	i := slices.IndexFunc(en.Members, func(m *ir.EnumMember) bool { return uint64(m.Code) == code })
	if i < 0 {
		return 0, fmt.Errorf("code %d of no member of %s", code, en.QName())
	}
	return i, nil
}
