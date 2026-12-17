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
		if x < VarintMore {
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

// flipOps flip each bit of a bit area's (flipArea) or bit set's (flipSet) first bytes: a bit past its n, a value bit of an absent Bool, a presence bit, a Never? field's among them (BINARY.md §6.3 `bitSet`, `absentBit`, `neverPresent`; DECISIONS 690).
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

// deepOps nest a record that holds a record of its own type 512 levels deeper: its bytes before the inner record repeated before it, those after it repeated after (BINARY.md §6.3 `depth`; ADR-0028 §9.2: `tree`'s recursive record, written by bindiff's raw writer). The inner record is a field's, with a bit area, or an element of a list or a map, or the value of an optional, of the same fields as the outer one.
func deepOps(s slot) []candidate {
	if strings.HasPrefix(s.it.what, bitArea) {
		ot := s.spanFrom(s.i)
		for j := s.i + 1; j <= ot; j++ {
			child := s.h.items[j]
			if strings.HasPrefix(child.what, bitArea) && isField(child.path, s.it.path) {
				return s.deep(s.i, ot, j, s.spanFrom(j))
			}
		}
	}
	return s.deepThrough()
}

// deepThrough nests the record that starts at s's item, when an element of a collection under it has the same fields.
func (s slot) deepThrough() []candidate {
	rec := recordPath(s.it.path)
	if s.i > s.lo && under(s.h.items[s.i-1].path, rec) {
		return nil
	}
	from, to, ok := s.recSpan(rec)
	if !ok || from != s.i {
		return nil
	}
	for j := from + 1; j <= to; j++ {
		child := recordPath(s.h.items[j].path)
		if !strings.HasSuffix(child, elemClose) && !strings.HasSuffix(child, mapClose) || !under(child, rec) || under(s.h.items[j-1].path, child) {
			continue
		}
		if cf, ct, ok := s.recSpan(child); ok && slices.Equal(s.fieldsOf(from, to, rec), s.fieldsOf(cf, ct, child)) {
			return s.deep(from, to, cf, ct)
		}
	}
	return nil
}

// recSpan is the first and last items of s's row under the record at rec: unlike span, whose end is the last item under its first item's own path.
func (s slot) recSpan(rec string) (int, int, bool) {
	from, _, ok := s.span(rec)
	if !ok {
		return 0, 0, false
	}
	to := from
	for to+1 < s.hi && under(s.h.items[to+1].path, rec) {
		to++
	}
	return from, to, true
}

// recordPath is the path of the record an item of path lies in: the path without its last field.
func recordPath(path string) string {
	i := strings.LastIndex(path, dot)
	if i < strings.LastIndexAny(path, elemClose+mapClose) {
		return path
	}
	return path[:max(i, 0)]
}

// fieldsOf are the names of the fields, in order, of the record at rec, whose items are from to to: the first step of each item's path below rec.
func (s slot) fieldsOf(from, to int, rec string) []string {
	var out []string
	for _, it := range s.h.items[from : to+1] {
		rest := strings.TrimPrefix(it.path, rec)
		if i := strings.IndexAny(rest[min(len(dot), len(rest)):], pathSteps); i >= 0 {
			rest = rest[:i+len(dot)]
		}
		if len(out) == 0 || out[len(out)-1] != rest {
			out = append(out, rest)
		}
	}
	return out
}

// isField reports p a field of path: path, a dot, a name.
func isField(p, path string) bool {
	rest, ok := strings.CutPrefix(p, path+dot)
	return ok && rest != "" && !strings.ContainsAny(rest, pathSteps)
}

// deep is the outer record's bytes, items oFrom to oTo, with the record of items iFrom to iTo nested deepLevels times.
func (s slot) deep(oFrom, oTo, iFrom, iTo int) []candidate {
	outer, oAt, ok1 := s.bytesIn(oFrom, oTo)
	in, iAt, ok2 := s.bytesIn(iFrom, iTo)
	if !ok1 || !ok2 {
		return nil
	}
	before, after := outer[:iAt-oAt], outer[iAt-oAt+len(in):]
	with := slices.Concat(bytes.Repeat(before, deepLevels), in, bytes.Repeat(after, deepLevels))
	return []candidate{s.replace(opDeep, oAt, len(outer), with)}
}
