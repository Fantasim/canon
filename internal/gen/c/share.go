package cgen

import (
	"encoding/binary"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

// source is the .gen.c's text in pieces, each array a piece of its own until String writes it: a static array equal in
// element type and bytes to another array is then not written, whatever block owns either, no header text or stamp reading
// it (DECISIONS 757, 766 (4)).
type source struct {
	pieces []piece
}

// piece is a text of the .gen.c, or an array's definition.
type piece struct {
	text  string
	array *cArray
}

// arrayData is an array's element type and bytes, and the block it is looked for in, nil for the whole .gen.c.
type arrayData struct {
	owner *block
	data  string
}

// write adds s as it is.
func (s *source) write(text string) { s.pieces = append(s.pieces, piece{text: text}) }

// blank adds an empty line.
func (s *source) blank() { s.write(newline) }

// array adds ca's definition.
func (s *source) array(ca *cArray) { s.pieces = append(s.pieces, piece{array: ca}) }

// String is the .gen.c's text: a static array another one stands for is not written, its readers naming that one.
func (s *source) String() string {
	merged := s.merged()
	var renames []string
	for _, p := range s.pieces {
		if held := merged[p.array]; held != nil {
			renames = append(renames, p.array.name, held.name)
		}
	}
	reads := strings.NewReplacer(renames...)
	var b strings.Builder
	for _, p := range s.pieces {
		switch {
		case p.array == nil:
			b.WriteString(reads.Replace(p.text))
		case merged[p.array] == nil:
			b.WriteString(arrayDef(p.array))
		}
	}
	return b.String()
}

// merged are the static arrays not written, each with the equal array that stands for it: its block's first extern, else
// the first extern of any block (the header declares it), else the first static.
func (s *source) merged() map[*cArray]*cArray {
	first, out := s.externs(), map[*cArray]*cArray{}
	for _, p := range s.pieces {
		ca := p.array
		if ca == nil || ca.extern {
			continue
		}
		data := dataOf(ca.a)
		held := first[arrayData{ca.owner, data}]
		if held == nil {
			held = first[arrayData{nil, data}]
		}
		if held == nil {
			first[arrayData{nil, data}] = ca
			continue
		}
		out[ca] = held
	}
	return out
}

// externs are the first extern array of each element type and bytes, in its block and in the whole .gen.c.
func (s *source) externs() map[arrayData]*cArray {
	first := map[arrayData]*cArray{}
	for _, p := range s.pieces {
		if p.array == nil || !p.array.extern {
			continue
		}
		data := dataOf(p.array.a)
		for _, k := range []arrayData{{p.array.owner, data}, {nil, data}} {
			if first[k] == nil {
				first[k] = p.array
			}
		}
	}
	return first
}

// merge reads each extern of the block equal to an earlier one through that one, and returns the renaming of the block's
// texts (DECISIONS 766 (4)). A type block's pool offsets stay apart: other strings' places in the pool would decide its text (CL-15, DECISIONS 757).
func (b *block) merge() *strings.Replacer {
	first := map[string]*cArray{}
	var renames []string
	for _, ca := range b.arrays {
		if !ca.used || !ca.extern || ca.pooled {
			continue
		}
		data := dataOf(ca.a)
		if held := first[data]; held != nil {
			ca.into, renames = held, append(renames, ca.name, held.name)
			continue
		}
		first[data] = ca
	}
	return strings.NewReplacer(renames...)
}

// dataOf is a's element type and bytes: two arrays of one dataOf are one C initialiser (DECISIONS 766 (4)).
func dataOf(a *clayout.Array) string {
	out := append([]byte(elemType(a)+newline), a.Bytes...)
	for _, w := range a.Words {
		out = binary.LittleEndian.AppendUint64(out, w)
	}
	return string(out)
}
