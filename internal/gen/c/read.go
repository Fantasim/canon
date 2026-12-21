package cgen

import (
	"fmt"
	"math"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

// reading is one rendering of a column's read at a position, a size_t expression (CL-14): the block whose arrays it names, whether a header function reads them, the values the steps leave (each a uint64_t expression, a float a float or double one), the cell's presence ("" when every cell is present) and its rank, and the code table a ref into a coded table reads (CL-18).
type reading struct {
	b         *block
	col       *clayout.Column
	at        string
	inline    bool
	stack     []string
	present   string
	rank      string
	codeTable *clayout.Array
	noCount   bool
	position  bool
}

// cellRead is a column's cell at a position: its presence, "" when every cell is present, and its values.
type cellRead struct {
	present string
	vals    []string
}

// read is col's cell at the position at, rendered from the step table gen/c draws every getter from (CL-14): one value for a code or a Bool, an offset and a length for a string; a column of no cell reads zeros.
func read(b *block, col *clayout.Column, at string, inline bool) ([]string, error) {
	c, err := readCell(&reading{b: b, col: col, at: at, inline: inline})
	return c.vals, err
}

// readCell renders r's column at r.at: a column with no array holds no present cell (CL-06's constant form of absent cells);
// a position reading stops a coded column's composed step before its code table (DECISIONS 751 (4)).
func readCell(r *reading) (cellRead, error) {
	col := r.col
	if len(col.Arrays) == 0 {
		vals := []string{zeroValue}
		if col.Elem == clayout.ElemString || col.Elem == clayout.ElemEnds {
			vals = append(vals, zeroValue)
		}
		return cellRead{present: falseText, vals: vals}, nil
	}
	steps, ok := clayout.Steps(col.Form, col.Coding, col.Elem)
	if !ok {
		return cellRead{}, fmt.Errorf(fmtForm, errMalformed, col.Form, col.Coding, col.Path)
	}
	for _, s := range steps {
		if r.position && s.Of == clayout.ArrayCodeTable {
			break
		}
		op := stepOps[s.Op]
		if op == nil {
			return cellRead{}, fmt.Errorf(fmtForm, ErrUnbuilt, col.Form, col.Coding, col.Path)
		}
		if err := op(r, s); err != nil {
			return cellRead{}, err
		}
	}
	return cellRead{present: r.present, vals: r.stack}, nil
}

// array is the column's array of kind; a ref into a coded table's code table is the table's (CL-18).
func (r *reading) array(kind clayout.ArrayKind) (*clayout.Array, error) {
	if kind == clayout.ArrayCodeTable && r.codeTable != nil {
		return r.codeTable, nil
	}
	for _, a := range r.col.Arrays {
		if a.Kind == kind {
			return a, nil
		}
	}
	return nil, fmt.Errorf(fmtForm, errMalformed, r.col.Form, r.col.Coding, r.col.Path)
}

// where is a step's index: the position, its rank, or the value the step before left (popped).
func (r *reading) where(at clayout.At) string {
	switch at {
	case clayout.AtCode:
		top := r.stack[len(r.stack)-1]
		r.stack = r.stack[:len(r.stack)-1]
		return top
	case clayout.AtRank:
		return r.rank
	case clayout.AtRow, clayout.AtArg:
	}
	return r.at
}

func (r *reading) push(s string) { r.stack = append(r.stack, s) }

// opLiteral is an array's base: a float's from its bits (CL-12).
func opLiteral(r *reading, s clayout.Step) error {
	a, err := r.array(s.Of)
	if err != nil {
		return err
	}
	text, err := literalOf(a)
	r.push(text)
	return err
}

// literalOf is the value a literal array stands for: UINT64_C(base), or a float or double literal of its bits.
func literalOf(a *clayout.Array) (string, error) {
	switch a.Kind {
	case clayout.ArrayFloat32:
		return hexFloat(float64(math.Float32frombits(low32(a.Base))), bits32)
	case clayout.ArrayFloat64:
		return hexFloat(math.Float64frombits(a.Base), bits64)
	default:
		return fmt.Sprintf(uintMacroFormat, a.Base), nil
	}
}

// low32 is the low 32 bits of x: a binary32's bits a literal array holds in its base.
func low32(x uint64) uint32 { return uint32(x & math.MaxUint32) }

func opWindow(r *reading, s clayout.Step) error {
	a, err := r.array(s.Of)
	if err != nil {
		return err
	}
	text, err := r.window(a, r.where(s.At))
	r.push(text)
	return err
}

// opWord is a typed element: a raw float, or a float dictionary's entry (CL-12).
func opWord(r *reading, s clayout.Step) error {
	a, err := r.array(s.Of)
	if err != nil {
		return err
	}
	if a.Bytes == nil && a.Words == nil {
		text, err := literalOf(a)
		r.push(text)
		return err
	}
	name, err := r.b.ref(a, r.inline)
	r.push(fmt.Sprintf(elemFormat, name, r.where(s.At)))
	return err
}

// opAdd adds the array's base to the value before (CL-06's frame of reference), or, at a row or a rank, is that index plus the base (the identity coding).
func opAdd(r *reading, s clayout.Step) error {
	a, err := r.array(s.Of)
	if err != nil {
		return err
	}
	if s.At != clayout.AtCode {
		r.push(addBase(fmt.Sprintf(widenFormat, r.where(s.At)), a.Base))
		return nil
	}
	top := r.stack[len(r.stack)-1]
	r.stack[len(r.stack)-1] = addBase(top, a.Base)
	return nil
}

// opBit is bit at of a bitmap (CL-07): a cell's presence in a bitmap form or a list's non-empty bit, else a Bool's value.
func opBit(r *reading, s clayout.Step) error {
	a, err := r.array(s.Of)
	if err != nil {
		return err
	}
	name, err := r.b.ref(a, r.inline)
	bit := fmt.Sprintf(bitFormat, name, r.where(s.At))
	if presenceForms[r.col.Form] && r.present == "" {
		r.present = bit
		return err
	}
	r.push(bit)
	return err
}

// opRank is the cell's rank among the present ones, CL-08's rk[r/64] + popcount(bm[r/64] & (2^(r mod 64) − 1)).
func opRank(r *reading, s clayout.Step) error {
	rk, err := r.array(s.Of)
	if err != nil {
		return err
	}
	bm, err := r.array(clayout.ArrayBitmap)
	if err != nil {
		return err
	}
	bmName, err := r.b.ref(bm, r.inline)
	if err != nil {
		return err
	}
	rkName, err := r.b.ref(rk, r.inline)
	r.rank = fmt.Sprintf(rankFormat, rk.Width, bmName, rkName, r.where(s.At))
	return err
}

// opSentinel tests the code before against the sentinel that writes an absent cell (CL-06).
func opSentinel(r *reading, s clayout.Step) error {
	a, err := r.array(s.Of)
	if err != nil {
		return err
	}
	r.present = fmt.Sprintf(sentinelFormat, r.stack[len(r.stack)-1], a.Sentinel)
	return nil
}

// opDict is the dictionary's entry at the code before, sign-extended when signed (CL-06, CL-12).
func opDict(r *reading, s clayout.Step) error {
	a, err := r.array(s.Of)
	if err != nil {
		return err
	}
	name, err := r.b.ref(a, r.inline)
	r.push(fmt.Sprintf(wordFormat, name, r.where(s.At)))
	return err
}

// opEnds is a list's begin and end (CL-09): dense ends at the row, the one before it, 0 for the first row; sparse ends at the rank, an empty row ending where it begins.
func opEnds(r *reading, s clayout.Step) error {
	a, err := r.array(s.Of)
	if err != nil {
		return err
	}
	at := r.where(s.At)
	end, err := r.window(a, at)
	if err != nil {
		return err
	}
	before, err := r.window(a, fmt.Sprintf(beforeFormat, at))
	begin := fmt.Sprintf(beginFormat, at, addBase(before, a.Base))
	end = addBase(end, a.Base)
	if r.present != "" {
		end = fmt.Sprintf(ternaryFormat, r.present, end, begin)
		r.present = ""
	}
	r.push(begin)
	r.push(end)
	return err
}

// opCount is the population count of the code before: a mask's Len (CL-10); a mask's At reads the mask itself.
func opCount(r *reading, s clayout.Step) error {
	if len(r.stack) == 0 {
		return fmt.Errorf(fmtForm, errMalformed, r.col.Form, s.Op, r.col.Path)
	}
	if r.noCount {
		return nil
	}
	top := r.stack[len(r.stack)-1]
	r.stack[len(r.stack)-1] = fmt.Sprintf(countFormat64, top)
	return nil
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
		r.push(addBase(text, a.Base))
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
