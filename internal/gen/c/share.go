package cgen

import (
	"encoding/binary"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

// source is the .gen.c's text in pieces, each array a piece of its own until String writes it: two static arrays of equal
// element type and bytes are then written once, whatever blocks own them, no header text or stamp reading either (DECISIONS 757, 766 (4)).
type source struct {
	pieces []piece
}

// piece is a text of the .gen.c, or an array's definition.
type piece struct {
	text  string
	array *cArray
}

// write adds s as it is.
func (s *source) write(text string) { s.pieces = append(s.pieces, piece{text: text}) }

// blank adds an empty line.
func (s *source) blank() { s.write(newline) }

// array adds ca's definition.
func (s *source) array(ca *cArray) { s.pieces = append(s.pieces, piece{array: ca}) }

// String is the .gen.c's text: a static array equal to an earlier static one is not written, its readers naming the earlier.
func (s *source) String() string {
	first, dropped := map[string]*cArray{}, map[*cArray]bool{}
	var renames []string
	for _, p := range s.pieces {
		if p.array == nil || p.array.extern {
			continue
		}
		data := dataOf(p.array.a)
		if held, ok := first[data]; ok {
			dropped[p.array], renames = true, append(renames, p.array.name, held.name)
			continue
		}
		first[data] = p.array
	}
	reads := strings.NewReplacer(renames...)
	var b strings.Builder
	for _, p := range s.pieces {
		switch {
		case p.array == nil:
			b.WriteString(reads.Replace(p.text))
		case !dropped[p.array]:
			b.WriteString(arrayDef(p.array))
		}
	}
	return b.String()
}

// dataOf is a's element type and bytes: two arrays of one dataOf are one C initialiser (DECISIONS 766 (4)).
func dataOf(a *clayout.Array) string {
	out := append([]byte(elemType(a)+newline), a.Bytes...)
	for _, w := range a.Words {
		out = binary.LittleEndian.AppendUint64(out, w)
	}
	return string(out)
}
