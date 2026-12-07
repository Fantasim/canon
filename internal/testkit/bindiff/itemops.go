package bindiff

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"math"
	"slices"
	"strconv"
	"strings"
)

// setOps set each of an item's first bytes to each byte of the alphabet, and to one more and one less: a form, a range, an ordinal, a tag, a key, a refinement (BINARY.md §6.3).
func setOps(s slot) []candidate {
	var out []candidate
	for j := range min(s.it.n, itemBytes) {
		cur := s.row[s.rel+j]
		for _, x := range append(slices.Clone(alphabet), cur+1, cur-1) {
			if x != cur {
				out = append(out, s.replace(opSet, s.rel+j, 1, []byte{x}))
			}
		}
	}
	return out
}

// varintOps write an item's leading varint in another form: past a type's range, padded, ten bytes long, a count past the bytes left, a lookup's cell count past 8,192, a code past Int32 (BINARY.md §3, §6.3); in TypeScript mode, an integer past 2^53 (§6.4).
func varintOps(s slot) []candidate {
	lead := varintLen(s.bytesOf())
	out := make([]candidate, 0, len(varintForms)+1)
	for _, f := range varintForms {
		out = append(out, s.replace(f.name, s.rel, lead, f.b))
	}
	return append(out, inTS(s.replace(opInt60, s.rel, lead, binary.AppendUvarint(nil, tsUnsafeZigzag))))
}

// varintLen is the length of the varint b starts with, at most 10 bytes, all of b when none ends in it.
func varintLen(b []byte) int {
	for i, x := range b[:min(len(b), maxVarint)] {
		if x < varintMore {
			return i + 1
		}
	}
	return len(b)
}

// stringOps write a string item as each literal of the value's literal unions and as a long string (BINARY.md §6.3 `literal`, `byteLength`, `noEntry`).
func stringOps(s slot) []candidate {
	if !isString(s.it.what) {
		return nil
	}
	var out []candidate
	for _, l := range s.h.lits {
		out = append(out, s.replace(opLiteral, s.rel, s.it.n, stringBytes(l)))
	}
	return append(out, s.replace(opLong, s.rel, s.it.n, stringBytes(strings.Repeat(longChar, longString))))
}

// stringBytes is a String's encoding: its length, then its bytes (BINARY.md §4.1).
func stringBytes(l string) []byte { return append(binary.AppendUvarint(nil, uint64(len(l))), l...) }

// heldOps write an item, a ref's key among them, as a long string or with another first byte, read with the value's own tables held: kept only for a key no held table holds (BINARY.md §6.3 `unknownValue`; ADR-0028 §9.2: a ref key no baked id holds). The listing shows a key, not a ref, so every item is tried.
func heldOps(s slot) []candidate {
	if s.h.held == nil {
		return nil
	}
	var out []candidate
	if isString(s.it.what) {
		out = append(out, s.replace(opHeldKey, s.rel, s.it.n, stringBytes(strings.Repeat(longChar, longString))))
	}
	for _, x := range alphabet {
		out = append(out, s.replace(opHeldKey, s.rel, 1, []byte{x}))
	}
	for i := range out {
		out[i].held = true
	}
	return out
}

// isString reports a listing's String or ref-to-String item: `s` then hex digits, after `@` for a ref.
func isString(what string) bool {
	hexText, ok := strings.CutPrefix(strings.TrimPrefix(what, refMark), strMark)
	_, err := hex.DecodeString(hexText)
	return ok && err == nil
}

// floatOps write a float item as NaN and as negative zero (BINARY.md §4.1).
func floatOps(s slot) []candidate {
	if !strings.HasPrefix(s.it.what, floatMark) {
		return nil
	}
	var out []candidate
	for _, f := range badFloats {
		if len(f.b) == s.it.n {
			out = append(out, s.replace(f.name, s.rel, s.it.n, f.b))
		}
	}
	return out
}

// flipOps flip each bit of a bit area's (flipArea) or bit set's (flipSet) first bytes: a bit past its n, a value bit of an absent Bool, a presence bit (BINARY.md §6.3 `bitSet`, `absentBit`).
func flipOps(s slot) []candidate {
	if !strings.Contains(s.it.what, bitWord) {
		return nil
	}
	name := opFlipSet
	if strings.HasPrefix(s.it.what, bitArea) {
		name = opFlipArea
	}
	var out []candidate
	for bit := range bitsPerByte * min(s.it.n, itemBytes) {
		x := s.row[s.rel+bit/bitsPerByte] ^ 1<<(bit%bitsPerByte)
		out = append(out, s.replace(name, s.rel+bit/bitsPerByte, 1, []byte{x}))
	}
	return out
}

// copyOps write an item as the earlier item of the same path in its row, a map's repeated key (`keyRepeat`).
func copyOps(s slot) []candidate {
	for j := s.i - 1; j >= 0; j-- {
		prev := s.h.items[j]
		if prev.path != s.it.path {
			continue
		}
		b, _, ok := s.bytesIn(j, j)
		if !ok || bytes.Equal(b, s.bytesOf()) {
			return nil
		}
		return []candidate{s.replace(opCopyKey, s.rel, s.it.n, b)}
	}
	return nil
}

// elemOps write element k as element k − 1, and swap the two when adjacent, at the first item of element k: a keyed list's or nested table's repeated key, a ref domain out of order (BINARY.md §6.3 `keyRepeat`, `domainOrder`).
func elemOps(s slot) []candidate {
	e, ok := elemOf(s.it.path)
	if !ok || e.k == 0 || s.i > s.lo && under(s.h.items[s.i-1].path, e.path) {
		return nil
	}
	pf, pt, ok1 := s.span(e.base + strconv.Itoa(e.k-1) + elemClose)
	cf, ct, ok2 := s.span(e.path)
	if !ok1 || !ok2 {
		return nil
	}
	prev, pAt, ok1 := s.bytesIn(pf, pt)
	cur, cAt, ok2 := s.bytesIn(cf, ct)
	if !ok1 || !ok2 || pAt >= cAt {
		return nil
	}
	out := []candidate{s.replace(opCopyElem, cAt, len(cur), prev)}
	if pAt+len(prev) == cAt {
		out = append(out, s.replace(opSwap, pAt, len(prev)+len(cur), slices.Concat(cur, prev)))
	}
	return out
}

// elemAt is an element's path, `p[k]`, the path before its index, `p[`, and k.
type elemAt struct {
	path, base string
	k          int
}

// elemOf is the innermost element a path lies in: `p[k]` for `p[k].f`.
func elemOf(path string) (elemAt, bool) {
	end := strings.LastIndex(path, elemClose)
	i := strings.LastIndex(path[:max(end, 0)], elemOpen)
	if end < 0 || i < 0 {
		return elemAt{}, false
	}
	k, err := strconv.Atoi(path[i+len(elemOpen) : end])
	return elemAt{path: path[:end+len(elemClose)], base: path[:i+len(elemOpen)], k: k}, err == nil
}

// dupOps repeat a collection's first element, its count one more: a count refinement passed (`elementCount`), a repeated key (BINARY.md §6.3).
func dupOps(s slot) []candidate {
	n, ok := countOf(s.it.what)
	if !ok || n == 0 || n == math.MaxUint64 {
		return nil
	}
	f, t, ok := s.span(s.it.path + elemOpen + strconv.Itoa(0) + elemClose)
	if !ok || f <= s.i {
		return nil
	}
	elem, at, ok := s.bytesIn(f, t)
	if !ok {
		return nil
	}
	lead := varintLen(s.bytesOf())
	with := slices.Concat(binary.AppendUvarint(nil, n+1), s.row[s.rel+lead:at], elem, elem)
	return []candidate{s.replace(opDup, s.rel, at+len(elem)-s.rel, with)}
}

// countOf is a listing's count item's number: `count <n>`.
func countOf(what string) (uint64, bool) {
	rest, ok := strings.CutPrefix(what, countMark)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseUint(rest, decimalBase, intBits)
	return n, err == nil
}

// deepOps nest a record that holds a record of its own type through a field 512 levels deeper: its bytes before the inner record repeated before it, those after it repeated after (BINARY.md §6.3 `depth`; ADR-0028 §9.2: `tree`'s recursive record, written by bindiff's raw writer).
func deepOps(s slot) []candidate {
	if !strings.HasPrefix(s.it.what, bitArea) {
		return nil
	}
	ot := s.spanFrom(s.i)
	for j := s.i + 1; j <= ot; j++ {
		child := s.h.items[j]
		if strings.HasPrefix(child.what, bitArea) && isField(child.path, s.it.path) {
			return s.deep(ot, j)
		}
	}
	return nil
}

// isField reports p a field of path: path, a dot, a name.
func isField(p, path string) bool {
	rest, ok := strings.CutPrefix(p, path+dot)
	return ok && rest != "" && !strings.ContainsAny(rest, pathSteps)
}

// deep is the outer record's bytes, items s.i to ot, with the record at item inner nested deepLevels times.
func (s slot) deep(ot, inner int) []candidate {
	outer, oAt, ok1 := s.bytesIn(s.i, ot)
	in, iAt, ok2 := s.bytesIn(inner, s.spanFrom(inner))
	if !ok1 || !ok2 {
		return nil
	}
	before, after := outer[:iAt-oAt], outer[iAt-oAt+len(in):]
	with := slices.Concat(bytes.Repeat(before, deepLevels), in, bytes.Repeat(after, deepLevels))
	return []candidate{s.replace(opDeep, oAt, len(outer), with)}
}
