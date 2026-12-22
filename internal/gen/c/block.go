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
	value       *valueStamp
	global      func(name string, inline bool) (string, error)
}

// stampPair is a stamped name as written and with its stamp sixteen zeros, as a value's hash reads it (CS-04).
type stampPair struct {
	real, zero string
}

// valueStamp is what a value block adds to a type block (CS-04): its stamp object's type, the container, and the
// zeroed texts of the type blocks it names, which its stamp hashes with its own.
type valueStamp struct {
	container string
}

// typeText is a closed type block's header text, every stamp sixteen zeros, and the C names it declares, which a value block names (CS-04 rule 2).
type typeText struct {
	names       []string
	text        string
	rank        int
	pkg, object string
}

// cArray is an array a block defines in .gen.c (CL-13): its layout, its C name, whether it is read at all and from the header,
// whether it holds pool offsets of a type block's strings, and the equal extern of its block written in its place, nil for none.
type cArray struct {
	a                    *clayout.Array
	name                 string
	used, extern, pooled bool
	owner                *block
	into                 *cArray
	floats               []string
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

// own numbers the arrays of cols and lookups in emission order, a shared one read through the array it shares (CN-03, CL-07, CL-21); one merged later keeps its number, so equal arrays never renumber another (DECISIONS 766 (4)).
func (g *gen) own(b *block, arrays []*clayout.Array) {
	for _, a := range arrays {
		if a.Shares != "" || a.Bytes == nil && a.Words == nil {
			continue
		}
		ca := &cArray{a: a, name: g.stamped(b, g.pl.ArrayStem(b.owner, len(b.arrays))), owner: b}
		b.arrays = append(b.arrays, ca)
		b.byName[a.Name], g.arrays[a.Name] = ca, ca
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
	switch {
	case !ok && b.global != nil:
		return b.global(name, inline)
	case !ok:
		return "", fmt.Errorf(fmtWrap, errMalformed, name)
	}
	ca.used, ca.extern = true, ca.extern || inline
	return ca.name, nil
}

// close stamps b with the hash of its header text (CS-04: comment lines removed, every stamp sixteen zeros) and writes it: in the header its declarations, the externs its inline functions read, those functions and its prototypes; in .gen.c its stamp object, its arrays and its helpers.
func (g *gen) close(b *block) {
	merged := b.merge()
	var h, object writer
	h.write(b.h.String())
	stampType := byteType
	if b.value != nil {
		stampType = b.value.container
	}
	if b.stampObject != "" { // a block without a container is stamped by its functions' names (CS-04 rule 4)
		h.line(0, externObjectFormat, stampType, b.stampObject)
	}
	for _, ca := range b.arrays {
		if ca.used && ca.extern && ca.into == nil {
			h.line(0, externArrayFormat, elemType(ca.a), ca.name)
		}
	}
	h.write(merged.Replace(b.inl.String()))
	switch {
	case b.stampObject == "":
	case b.value != nil:
		object.line(0, objectDefFormat, stampType, b.stampObject)
	default:
		object.line(0, stampDefFormat, b.stampObject)
	}
	stamp := stampOf(h.String())
	if b.value != nil {
		stamp = stampOf(g.zeroed(h.String()) + g.namedTypes(h.String()))
	}
	hText, objectText, cText := h.String(), object.String(), merged.Replace(b.c.String())
	for _, base := range b.bases {
		zero, real := g.pl.Stamped(base, zeroStamp), g.pl.Stamped(base, stamp)
		hText, objectText, cText = strings.ReplaceAll(hText, zero, real), strings.ReplaceAll(objectText, zero, real), strings.ReplaceAll(cText, zero, real)
		g.stamps = append(g.stamps, stampPair{real, zero})
	}
	if b.value == nil {
		g.types = append(g.types, typeText{names: b.names(), text: h.String(), rank: g.declRank(b.owner), pkg: g.p.Name, object: g.real(b.stampObject)})
	}
	g.h.write(hText)
	g.h.blank()
	g.c.blank()
	g.c.write(objectText)
	for _, ca := range b.arrays {
		if ca.into != nil {
			ca.name = ca.into.name // an earlier array, its stamp written
			continue
		}
		ca.name = g.real(ca.name)
		if ca.used {
			g.c.array(ca)
		}
	}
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

// elemType is an array's C element type (CL-12): bytes of packed codes, a float's, a packed array past 57 bits uint64_t, else its typed width.
func elemType(a *clayout.Array) string {
	switch {
	case a.Bytes != nil:
		return byteType
	case a.Kind == clayout.ArrayFloat32:
		return floatType
	case a.Kind == clayout.ArrayFloat64:
		return doubleType
	case packedKinds[a.Kind]:
		return intType(bits64, false)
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
	if floatArrays[ca.a.Kind] {
		vals = ca.floats
	}
	for i := 0; i < len(vals); i += valuesPerLine {
		body.text(1, strings.Join(vals[i:min(i+valuesPerLine, len(vals))], listSep+space)+listSep)
	}
	return fmt.Sprintf(arrayText, storage, elemType(ca.a), ca.name, len(vals), body.String())
}

// wordText is a typed element (CL-12): unsigned in decimal, a 64-bit one through UINT64_C; a signed one, sign-extended to 64 bits, with its sign, the smallest 64-bit one as (-INT64_C(max) - 1).
func wordText(a *clayout.Array, w uint64) string {
	if a.Signed && a.Width > 0 && a.Width < bits64 && w>>(a.Width-1)&1 == 1 {
		w |= ^uint64(0) << a.Width // a typed element of Width bits, sign-extended (CL-12)
	}
	neg := a.Signed && w>>(bits64-1) == 1
	switch {
	case a.Kind == clayout.ArrayBitmap:
		return fmt.Sprintf(hexWordFormat, w)
	case !neg && a.Width == bits64:
		return fmt.Sprintf(intMacroFormat, upperUnsigned, bits64, w)
	case !neg:
		return strconv.FormatUint(w, decimalBase)
	case ^w+1 == w:
		return fmt.Sprintf(intMinFormat, bits64, w-1)
	}
	return minusSign + strconv.FormatUint(^w+1, decimalBase)
}

// floatTexts are a float array's elements as float or double literals computed from their bits (CL-12).
func floatTexts(a *clayout.Array) ([]string, error) {
	out := make([]string, len(a.Words))
	for i, w := range a.Words {
		text, err := literalOf(&clayout.Array{Kind: a.Kind, Base: w})
		if err != nil {
			return nil, err
		}
		out[i] = text
	}
	return out, nil
}
