package bindiff

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
)

// edgeCandidates are the faults at the edge of a check: a String item with a surrogate or a code point past U+10FFFF after its text, an integer item at the first value past an upper bound, a single chunk shorter than its rowEnd table (lateShort is a later chunk's). Tried after the rest, so that they change no case and no tie before them.
func (h *hostile) edgeCandidates() {
	seen := map[int]int{}
	for i, it := range h.items {
		loc, start, ok := h.locate(it)
		if !ok || seen[loc] == itemsPerRow {
			continue
		}
		seen[loc]++
		s := slot{h: h, i: i, it: it, loc: loc, rel: it.at - start, row: *h.base.rowOf(loc)}
		for _, c := range badTextOps(s) {
			h.try(c)
		}
		h.pastUpper(s)
		h.pastUint64(s)
	}
	h.try(sealed(opChunkShort, firstShort))
}

// badTextOps write a String item as itself followed by bytes no UTF-8 holds: a surrogate, a code point past U+10FFFF (BINARY.md §4.1). The text is longer, so no shorter file takes a variant another operator gives.
func badTextOps(s slot) []candidate {
	if !isString(s.it.what) {
		return nil
	}
	_, k := binary.Uvarint(s.bytesOf())
	if k <= 0 || !bytes.Equal(stringBytes(string(s.bytesOf()[k:])), s.bytesOf()) {
		return nil
	}
	text := string(s.bytesOf()[k:])
	var out []candidate
	for _, f := range badTexts {
		out = append(out, s.replace(f.name, s.rel, s.it.n, stringBytes(text+string(f.b))))
	}
	return out
}

// pastUint64 keeps, for a UInt64 item, the file holding 2^63: the first value past what a reader holds in an Int, further than pastUpper's steps reach.
func (h *hostile) pastUint64(s slot) {
	if _, k := binary.Uvarint(s.bytesOf()); k != s.it.n {
		return
	}
	c := s.replace(opPast, s.rel, s.it.n, binary.AppendUvarint(nil, 1<<(intBits-1)))
	c.byType = true
	if b, ok := c.build(h.base); ok && h.typeOf(h.refusal(b, binwire.Strict, nil)) == typeUint64 {
		h.try(c)
	}
}

// pastUpper keeps, for an integer item, the file holding the least value above it that binwire refuses for a range: found by doubling the step up to 2^pastBits, then halving. A signed item is a zigzag varint, an unsigned one a plain one; 0 is both, and each is tried.
func (h *hostile) pastUpper(s slot) {
	v, err := strconv.ParseInt(strings.TrimSuffix(s.it.what, durMark), decimalBase, intBits)
	if err != nil {
		return
	}
	u, k := binary.Uvarint(s.bytesOf())
	if k != s.it.n {
		return
	}
	for _, form := range []func(x int64) []byte{
		func(x int64) []byte { return binary.AppendVarint(nil, x) },
		func(x int64) []byte {
			if x < 0 {
				return nil
			}
			return binary.AppendUvarint(nil, uint64(x))
		},
	} {
		if was, n := binary.Uvarint(form(v)); n > 0 && was == u {
			h.leastPast(s, v, form)
		}
	}
}

// leastPast tries the candidate of the least step past v that binwire refuses for a range, none when it refuses no step so.
func (h *hostile) leastPast(s slot, v int64, form func(int64) []byte) {
	at := func(step int64) candidate { return s.replace(opPast, s.rel, s.it.n, form(v+step)) }
	ranged := func(step int64) bool {
		b, ok := at(step).build(h.base)
		return ok && v+step > v && slices.Contains(rangeVariants, h.variant(b, binwire.Strict, nil))
	}
	lo, hi := int64(0), int64(1)
	for !ranged(hi) {
		if hi >= 1<<pastBits {
			return
		}
		lo, hi = hi, hi+hi
	}
	for hi-lo > 1 {
		if mid := lo + (hi-lo)/pair; ranged(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	c := at(hi)
	c.byType = true
	h.try(c)
}

// firstShort cuts a file of one chunk to that chunk's first bytes, fewer than its rowEnd table takes.
func firstShort(b []byte, pl *placed) ([]byte, bool) {
	if len(pl.chunkAt) != 1 || u32Bytes*len(pl.rowAt) <= align {
		return b, false
	}
	end := pl.chunkAt[0] + align
	put32(b, pl.dirAt, end)
	return b[:end], true
}
