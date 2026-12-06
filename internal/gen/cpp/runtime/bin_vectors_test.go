package cppruntime

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Where BINARY.md §11 lists its vectors, and how a listing line reads.
const (
	binarySpec     = "../../../../spec/BINARY.md"
	vectorHeading  = "\n### Vector "
	sectionHeading = "\n#"
	fence          = "```"
	vectorCount    = 10
	chunkedVector  = 5
	offsetDigits   = 6
	byteDigits     = 2
	headCrcBytes   = 8
	padTo          = 8
	rowEndBytes    = 4
	chunkRowsBin   = 256
)

// vectorTitle reads a vector heading: its number, its length and its SHA-256.
var vectorTitle = regexp.MustCompile("^([0-9]+): .*\\(([0-9,]+) bytes, SHA-256 `([0-9a-f]{64})`\\)")

// listed is one vector of BINARY.md §11: its stated length and SHA-256, and each listing line's offset and leading bytes.
type listed struct {
	size  int
	sum   string
	lines []listedLine
}

type listedLine struct {
	offset int
	bytes  []byte
}

// specVectors reads BINARY.md §11's ten vectors from their hex listings, each checked against its stated length and SHA-256; vector 5, whose listing elides its repeated rows, is built from its value and checked the same way.
func specVectors(t *testing.T) map[int][]byte {
	t.Helper()
	data, err := os.ReadFile(binarySpec)
	if err != nil {
		t.Fatal(err)
	}
	out := map[int][]byte{}
	for _, part := range strings.Split(string(data), vectorHeading)[1:] {
		m := vectorTitle.FindStringSubmatch(part)
		if m == nil {
			t.Fatalf("BINARY.md: an unreadable vector heading %.60q", part)
		}
		n, _ := strconv.Atoi(m[1])
		size, _ := strconv.Atoi(strings.ReplaceAll(m[2], ",", ""))
		v := listed{size: size, sum: m[3], lines: listingLines(lastFence(t, part))}
		b := v.whole(t, n)
		if n == chunkedVector {
			b = cellsVector(t, v)
		}
		if len(b) != v.size || hex.EncodeToString(sha256Of(b)) != v.sum {
			t.Fatalf("vector %d: %d bytes, SHA-256 %x; BINARY.md says %d bytes, %s", n, len(b), sha256Of(b), v.size, v.sum)
		}
		out[n] = b
	}
	if len(out) != vectorCount {
		t.Fatalf("BINARY.md §11 lists %d vectors, want %d", len(out), vectorCount)
	}
	return out
}

func sha256Of(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}

// lastFence is the last fenced block of a vector's section: its hex listing.
func lastFence(t *testing.T, part string) string {
	t.Helper()
	section, _, _ := strings.Cut(part, sectionHeading)
	blocks := strings.Split(section, fence)
	if len(blocks) < 3 {
		t.Fatalf("no listing in %.60q", part)
	}
	return blocks[len(blocks)-2]
}

// listingLines reads each line that starts with an offset: the two-digit hex tokens after it, up to the first other one.
func listingLines(block string) []listedLine {
	var out []listedLine
	for _, line := range strings.Split(block, newline) {
		fields := strings.Fields(line)
		if len(fields) == 0 || len(fields[0]) != offsetDigits {
			continue
		}
		off, err := strconv.ParseUint(fields[0], hexBase, 32)
		if err != nil {
			continue
		}
		var b []byte
		for _, f := range fields[1:] {
			x, err := hex.DecodeString(f)
			if err != nil || len(f) != byteDigits {
				break
			}
			b = append(b, x...)
		}
		out = append(out, listedLine{int(off), b})
	}
	return out
}

// whole joins a listing whose lines follow one another; nil for an elided one (vector 5).
func (v listed) whole(t *testing.T, n int) []byte {
	t.Helper()
	var b []byte
	for _, l := range v.lines {
		if l.offset != len(b) {
			if n != chunkedVector {
				t.Fatalf("vector %d: a line at %#x after %d bytes", n, l.offset, len(b))
			}
			return nil
		}
		b = append(b, l.bytes...)
	}
	return b
}

// cellsVector builds vector 5 from its value (cells c000 … c299, n = 0 … 299, sq = n² when 3 divides n) and its
// listing's schema, and checks every byte its listing shows.
func cellsVector(t *testing.T, v listed) []byte {
	t.Helper()
	const rows, schemaAt = 300, 24
	var prefix []byte
	for _, l := range v.lines {
		if l.offset == len(prefix) {
			prefix = append(prefix, l.bytes...)
		}
	}
	schema := prefix[schemaAt+2 : schemaAt+2+int(binary.LittleEndian.Uint16(prefix[schemaAt:]))]
	var chunks [][]byte
	for first := 0; first < rows; first += chunkRowsBin {
		var ends, body []byte
		for n := first; n < min(first+chunkRowsBin, rows); n++ {
			present := n%3 == 0
			body = append(body, b2byte(present))
			body = binary.AppendVarint(body, int64(n))
			if present {
				body = binary.AppendVarint(body, int64(n*n))
			}
			ends = binary.LittleEndian.AppendUint32(ends, uint32(len(body)))
		}
		chunks = append(chunks, padded(append(ends, body...)))
	}
	head := []byte{0x89, 0x43, 0x4e, 0x42, 0x0d, 0x0a, 0x1a, 0x0a, 1, 0, 0, 0, 3, 0, 0, 0, 0, 0, 0, 0}
	head = binary.LittleEndian.AppendUint32(head, rows)
	head = padded(append(binary.LittleEndian.AppendUint16(head, uint16(len(schema))), schema...))
	dir := len(head)
	head = append(head, make([]byte, padTo*len(chunks))...)
	var keys, order []byte
	for n := range rows {
		head = binary.LittleEndian.AppendUint32(head, uint32(rowEndBytes*(n+1)))
		keys = fmt.Appendf(keys, "c%03d", n)
		order = binary.LittleEndian.AppendUint32(order, uint32(n))
	}
	head = padded(append(padded(append(head, keys...)), order...))
	head = padded(append(head, make([]byte, (rows+7)/padTo)...))
	file := append(head, make([]byte, headCrcBytes)...)
	binary.LittleEndian.PutUint32(file[16:], uint32(len(file)))
	for i, c := range chunks {
		file = append(file, c...)
		binary.LittleEndian.PutUint32(file[dir+padTo*i:], uint32(len(file)))
	}
	reseal(file, dir, len(chunks))
	for _, l := range v.lines {
		if !bytes.HasPrefix(file[min(l.offset, len(file)):], l.bytes) {
			t.Fatalf("vector 5 built from its value differs from its listing at %#x", l.offset)
		}
	}
	return file
}

func b2byte(b bool) byte { return byte(b2i(b)) }

// padded appends zero bytes up to a multiple of 8.
func padded(b []byte) []byte { return append(b, make([]byte, (padTo-len(b)%padTo)%padTo)...) }

var castagnoliTable = crc32.MakeTable(crc32.Castagnoli)

// reseal writes every checksum of a file from its bytes (BINARY.md §5.4, §5.8): each of the chunks entries of the directory at dir whose range lies in the file, then the head's at H - 8 when H does.
func reseal(b []byte, dir, chunks int) {
	h := int(binary.LittleEndian.Uint32(b[16:]))
	prev := h
	for c := range chunks {
		at := dir + padTo*c
		if at+padTo > len(b) {
			return
		}
		end := int(binary.LittleEndian.Uint32(b[at:]))
		if prev < end && end <= len(b) {
			binary.LittleEndian.PutUint32(b[at+rowEndBytes:], crc32.Checksum(b[prev:end], castagnoliTable))
		}
		prev = end
	}
	if h >= headCrcBytes && h <= len(b) {
		binary.LittleEndian.PutUint32(b[h-headCrcBytes:], crc32.Checksum(b[:h-headCrcBytes], castagnoliTable))
	}
}
