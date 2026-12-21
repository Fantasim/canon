package cgen

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	clayout "github.com/fantasim/canonlang/internal/gen/c/layout"
)

//go:embed text/array.txt
var arrayText string

// block is one type block (CODEGEN.md §8a.3 CS-04 rule 1): its header declarations, its inline functions and prototypes, its .gen.c helpers, written with every stamp sixteen zeros until close; the names it stamps and the arrays it owns.
type block struct {
	owner       string
	h, inl, c   writer
	bases       []string
	arrays      []*cArray
	byName      map[string]*cArray
	stampObject string
}

// cArray is an array a block defines in .gen.c (CL-13): its layout, its C name, and whether it is read at all and from the header.
type cArray struct {
	a            *clayout.Array
	name         string
	used, extern bool
}

// open starts the type block of type name, with its type stamp object (CS-04 rule 1).
func (g *gen) open(name string) *block {
	b := &block{owner: name, byName: map[string]*cArray{}}
	b.stampObject = g.stamped(b, name)
	return b
}

// stamped is name under the block's stamp, pfx_d_<name>_L<h>, sixteen zeros until close (CN-03, CS-04).
func (g *gen) stamped(b *block, name string) string {
	b.bases = append(b.bases, name)
	return g.pl.Stamped(name, zeroStamp)
}

// own numbers the arrays of cols and lookups in emission order, a shared one read through the array it shares (CN-03, CL-07, CL-21).
func (g *gen) own(b *block, arrays []*clayout.Array) {
	for _, a := range arrays {
		if a.Shares != "" || a.Bytes == nil && a.Words == nil {
			continue
		}
		ca := &cArray{a: a, name: g.stamped(b, g.pl.ArrayStem(b.owner, len(b.arrays)))}
		b.arrays = append(b.arrays, ca)
		b.byName[a.Name] = ca
	}
}

// arraysOf are the arrays of cols, then the index arrays of lookups, in order.
func arraysOf(cols []*clayout.Column, lookups ...*clayout.Lookup) []*clayout.Array {
	var out []*clayout.Array
	for _, c := range cols {
		if c != nil {
			out = append(out, c.Arrays...)
		}
	}
	for _, l := range lookups {
		if l != nil && l.Index != nil {
			out = append(out, l.Index)
		}
	}
	return out
}

// ref is the C name of array a, read from the header when inline (then declared extern there) or from .gen.c alone (then static).
func (b *block) ref(a *clayout.Array, inline bool) (string, error) {
	name := a.Name
	if a.Shares != "" {
		name = a.Shares
	}
	ca, ok := b.byName[name]
	if !ok {
		return "", fmt.Errorf(fmtWrap, errMalformed, name)
	}
	ca.used, ca.extern = true, ca.extern || inline
	return ca.name, nil
}

// close stamps b with the hash of its header text (CS-04: comment lines removed, every stamp sixteen zeros) and writes it: in the header its declarations, the externs its inline functions read, those functions and its prototypes; in .gen.c its stamp object, its arrays and its helpers.
func (g *gen) close(b *block) {
	var h, c writer
	h.write(b.h.String())
	h.line(0, externStampFormat, b.stampObject)
	for _, ca := range b.arrays {
		if ca.used && ca.extern {
			h.line(0, externArrayFormat, elemType(ca.a), ca.name)
		}
	}
	h.write(b.inl.String())
	c.line(0, stampDefFormat, b.stampObject)
	for _, ca := range b.arrays {
		if ca.used {
			c.write(arrayDef(ca))
		}
	}
	c.write(b.c.String())
	stamp := stampOf(h.String())
	hText, cText := h.String(), c.String()
	for _, base := range b.bases {
		zero, real := g.pl.Stamped(base, zeroStamp), g.pl.Stamped(base, stamp)
		hText, cText = strings.ReplaceAll(hText, zero, real), strings.ReplaceAll(cText, zero, real)
	}
	g.h.write(hText)
	g.h.blank()
	g.c.blank()
	g.c.write(cText)
}

// stampOf is a block's stamp: the first 16 hex digits of the SHA-256 of its text, its comment lines removed (CS-04): // lines, and the lines of a /* */ comment.
func stampOf(text string) string {
	var kept []string
	inBlock := false
	for l := range strings.SplitSeq(text, newline) {
		t := strings.TrimSpace(l)
		opens := strings.HasPrefix(t, blockCommentMark)
		if !inBlock && !opens && !strings.HasPrefix(t, lineCommentMark) {
			kept = append(kept, l)
		}
		inBlock = (inBlock || opens) && !strings.HasSuffix(t, blockCommentEnd)
	}
	sum := sha256.Sum256([]byte(strings.Join(kept, newline)))
	return hex.EncodeToString(sum[:])[:len(zeroStamp)]
}

// elemType is an array's C element type: bytes of packed codes, else its typed width (CL-12).
func elemType(a *clayout.Array) string {
	if a.Bytes != nil {
		return byteType
	}
	return intType(a.Width, a.Signed)
}

// arrayDef is an array's definition in .gen.c, static when no header function reads it (CL-12, CL-13).
func arrayDef(ca *cArray) string {
	storage := staticConst
	if ca.extern {
		storage = plainConst
	}
	var body writer
	vals := make([]string, 0, len(ca.a.Bytes)+len(ca.a.Words))
	for _, x := range ca.a.Bytes {
		vals = append(vals, fmt.Sprintf(byteFormat, x))
	}
	for _, w := range ca.a.Words {
		vals = append(vals, wordText(ca.a, w))
	}
	for i := 0; i < len(vals); i += valuesPerLine {
		body.text(1, strings.Join(vals[i:min(i+valuesPerLine, len(vals))], listSep+space)+listSep)
	}
	return fmt.Sprintf(arrayText, storage, elemType(ca.a), ca.name, len(vals), body.String())
}

// wordText is a typed element (CL-12): unsigned in decimal, a 64-bit one through UINT64_C; a signed one, sign-extended to 64 bits, with its sign, the smallest 64-bit one as (-INT64_C(max) - 1).
func wordText(a *clayout.Array, w uint64) string {
	neg := a.Signed && w>>(bits64-1) == 1
	switch {
	case !neg && a.Width == bits64:
		return fmt.Sprintf(intMacroFormat, upperUnsigned, bits64, w)
	case !neg:
		return strconv.FormatUint(w, decimalBase)
	case ^w+1 == w:
		return fmt.Sprintf(intMinFormat, bits64, w-1)
	}
	return minusSign + strconv.FormatUint(^w+1, decimalBase)
}
