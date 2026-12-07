package binwire

import (
	"cmp"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
)

// Listing is a binary data file's annotated listing, the `.dump` companion of a `.cbin` golden: a header line naming
// its schema identifier and its chunk count, then one line per encoded item in file order, `<offset as 8 hex>  <up to
// 16 bytes in hex>  <value path>: <what the bytes encode>`. A file Decode refuses is its error.
func Listing(file []byte, v *ir.Value, fns []*ir.ExportFn) ([]byte, error) {
	list := &listing{}
	doc, err := decode(reading{file: file, n: int64(len(file)), v: v, fns: fns, list: list})
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(list.lines, func(a, b listLine) int { return cmp.Compare(a.at, b.at) })
	var b strings.Builder
	fmt.Fprintf(&b, fmtListHead, v.Schema, chunksOf(doc))
	for _, l := range list.lines {
		shown := file[l.at : l.at+min(l.n, listBytes)]
		fmt.Fprintf(&b, fmtListLine, l.at, spaced(shown), l.path, l.what)
	}
	return []byte(b.String()), nil
}

// chunksOf is a decoded file's chunk count (BINARY.md §5.4).
func chunksOf(doc *Doc) int {
	if doc.Kind == KindValue {
		return 1
	}
	return (len(doc.Rows) + ChunkRows - 1) / ChunkRows
}

// spaced is b in lowercase hex, a space between bytes.
func spaced(b []byte) string {
	parts := make([]string, len(b))
	for i := range b {
		parts[i] = hex.EncodeToString(b[i : i+1])
	}
	return strings.Join(parts, listSep)
}

// listing collects the items a decode reads, for Listing.
type listing struct {
	lines []listLine
}

// listLine is one item: its offset and length, its value path and what it encodes.
type listLine struct {
	at, n      int
	path, what string
}

// note records the n bytes at at as label, when listing.
func (d *decoder) note(at, n int, label string) {
	if d.listed != nil && n > 0 {
		d.listed.lines = append(d.listed.lines, listLine{at: at, n: n, path: d.pathName(), what: label})
	}
}

// noteItem records the item read from at as label and its number, when listing.
func (d *decoder) noteItem(at int, label string, x int64) {
	if d.listed != nil {
		d.note(at, d.cur.pos-at, label+listSep+strconv.FormatInt(x, decimalBase))
	}
}

// noteNode records the value read from at as its dump, when listing.
func (d *decoder) noteNode(at int, n Node) {
	if d.listed != nil {
		d.note(at, d.cur.pos-at, DumpNode(n))
	}
}

// pathName is the current value's path: the value's name, then its steps.
func (d *decoder) pathName() string {
	if d.v == nil {
		return ""
	}
	return pathText(d.v.Name, d.path)
}

// boolInt is 1 for true, 0 for false.
func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
