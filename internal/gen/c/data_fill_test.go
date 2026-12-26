package cgen

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// hasTerm is a term of a byte of has_: a byte of the bit area, the bits taken of it, and how far they move to the right or to the left.
var hasTerm = regexp.MustCompile(`^canon_bin_bits\(bits, (\d+)u, 0x([0-9a-f]{2})u\)$|^\(canon_bin_bits\(bits, (\d+)u, 0x([0-9a-f]{2})u\) (>>|<<) ([1-7])\)$`)

// hasTerms reads the C expression of a byte of has_: its terms, false where it is anything else.
func hasTerms(text string) ([]bitRun, bool) {
	terms := []string{text}
	if strings.Contains(text, binBitOr) {
		inner, opened := strings.CutPrefix(text, "(")
		inner, closed := strings.CutSuffix(inner, ")")
		if !opened || !closed {
			return nil, false
		}
		terms = strings.Split(inner, binBitOr)
	}
	out := make([]bitRun, len(terms))
	for i, term := range terms {
		m := hasTerm.FindStringSubmatch(term)
		if m == nil {
			return nil, false
		}
		from, _ := strconv.Atoi(m[1] + m[3])
		mask, _ := strconv.ParseUint(m[2]+m[4], 16, bitsPerByte)
		right, _ := strconv.Atoi("0" + m[6])
		if m[5] == "<<" {
			right = -right
		}
		out[i] = bitRun{from, right, int(mask)}
	}
	return out, true
}

// hasOf is the byte the terms give for an area, as C works it out: in 32 bits, then cut to a byte.
func hasOf(terms []bitRun, area []byte) byte {
	var all uint32
	for _, r := range terms {
		moved := uint32(area[r.from]) & uint32(r.mask)
		all |= moved >> max(r.right, 0) << max(-r.right, 0)
	}
	return byte(all)
}

// misread tells where text, the C expression of a byte of has_, does not give the area's bit bits[j] as its bit j, "" where it does. A term reads each bit of the area by itself, so the areas of one bit show every fault.
func misread(text string, bits []int) string {
	terms, ok := hasTerms(text)
	if !ok {
		return "no byte of has_"
	}
	area := make([]byte, slices.Max(bits)/bitsPerByte+1)
	for _, r := range terms {
		if r.from >= len(area) {
			return fmt.Sprintf("reads byte %d", r.from)
		}
	}
	for b := range len(area) * bitsPerByte {
		area[b/bitsPerByte] = 1 << (b % bitsPerByte)
		var want byte
		if j := slices.Index(bits, b); j >= 0 {
			want = 1 << j
		}
		if got := hasOf(terms, area); got != want {
			return fmt.Sprintf("bit %d of the area gives %#02x, want %#02x", b, got, want)
		}
		area[b/bitsPerByte] = 0
	}
	return ""
}

// CODEGEN.md §8a.6 CS-21, BINARY.md §4.5's bit area: bit j of byte i of has_ is the area's bit of the optional member 8i+j, whatever Bools and other presence bits stand between them; terms is how many masks each byte takes.
func TestCBinHasByte(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		bits  []int
		terms []int
	}{
		{"the first bit", []int{0}, []int{1}},
		{"a single bit, moved to the right", []int{5}, []int{1}},
		{"a single bit of a later byte", []int{23}, []int{1}},
		{"a whole byte in place", []int{0, 1, 2, 3, 4, 5, 6, 7}, []int{1}},
		{"a byte that is not full", []int{0, 1, 2}, []int{1}},
		{"a run after a Bool", []int{1, 2, 3}, []int{1}},
		{"a gap in one byte", []int{0, 1, 3, 4}, []int{2}},
		{"every other bit", []int{0, 2, 4, 6}, []int{4}},
		{"across two bytes, the later moved to the left", []int{6, 7, 8, 9}, []int{2}},
		{"across two bytes with a gap in each", []int{3, 5, 6, 9, 10, 12}, []int{4}},
		{"across three bytes", []int{7, 8, 9, 10, 11, 12, 13, 16}, []int{3}},
		{"a byte of the area with no optional member", []int{2, 17}, []int{2}},
		{"a later byte in place", []int{0, 9, 10}, []int{2}},
		{"two bytes in place", []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}, []int{1, 1}},
		{"two bytes, the last not full", []int{0, 1, 2, 4, 5, 6, 7, 8, 9, 11, 12}, []int{3, 2}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var terms []int
			for bits := range slices.Chunk(c.bits, bitsPerByte) {
				text := hasByte(bits)
				if fault := misread(text, bits); fault != "" {
					t.Errorf("%v: %s: %s", bits, text, fault)
				}
				runs, _ := hasTerms(text)
				terms = append(terms, len(runs))
			}
			if !slices.Equal(terms, c.terms) {
				t.Errorf("terms %v, want %v", terms, c.terms)
			}
		})
	}
}

// CODEGEN.md §8a.6 CS-21: the rule holds for every choice of optional members' bits in an area of 16.
func TestCBinHasByteEveryArea(t *testing.T) {
	t.Parallel()
	const area = 2 * bitsPerByte
	for set := 1; set < 1<<area; set++ {
		var bits []int
		for b := range area {
			if set>>b&1 == 1 {
				bits = append(bits, b)
			}
		}
		for part := range slices.Chunk(bits, bitsPerByte) {
			if fault := misread(hasByte(part), part); fault != "" {
				t.Fatalf("%v: %s: %s", part, hasByte(part), fault)
			}
		}
	}
}

// CODEGEN.md §8a.6 CS-21: the check of a byte of has_ finds a wrong distance, a wrong mask, two runs taken as one over the Bool between them, a lost term and another byte.
func TestCBinHasBytePlanted(t *testing.T) {
	t.Parallel()
	bits := []int{0, 1, 3, 4, 8}
	good := hasByte(bits)
	for _, c := range []struct{ name, old, put string }{
		{"a distance to the right", ">> 1", ">> 2"},
		{"a distance to the left", "<< 4", "<< 3"},
		{"a direction", ">> 1", "<< 1"},
		{"a mask with a bit less", "0x18u", "0x10u"},
		{"a mask with the Bool's bit", "0x18u", "0x1cu"},
		{"two runs taken as one", "canon_bin_bits(bits, 0u, 0x03u) | (canon_bin_bits(bits, 0u, 0x18u) >> 1)", "canon_bin_bits(bits, 0u, 0x1bu)"},
		{"a term lost", " | (canon_bin_bits(bits, 1u, 0x01u) << 4)", ""},
		{"another byte", "bits, 1u", "bits, 0u"},
		{"a byte past the area", "bits, 1u", "bits, 2u"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if strings.Count(good, c.old) != 1 {
				t.Fatalf("%s does not hold %q once", good, c.old)
			}
			if misread(strings.Replace(good, c.old, c.put, 1), bits) == "" {
				t.Errorf("%s with %q for %q is not found", good, c.put, c.old)
			}
		})
	}
}
