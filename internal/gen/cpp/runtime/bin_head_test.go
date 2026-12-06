package cppruntime

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

// The head and chunk corpus: its driver, its sizes, and how a reader's expectation is written to it.
const (
	vectorsMain    = "bin_vectors_main.cpp"
	acceptFormat   = "ok %d %d"
	cbinSuffix     = ".cbin"
	noField        = "-"
	listSep        = ","
	maxFileBytes   = 1 << 30
	pastMaxFile    = maxFileBytes + 8
	maxRowCount    = 16777215
	schemaLenAt    = 24
	schemaTextAt   = 26
	headSizeAt     = 16
	rowCountAt     = 20
	kindAt         = 12
	flagsAt        = 13
	directoryAt    = 0x30
	elementVariant = "elementCount"
)

// binExpect is what a reader expects of a file (canon_runtime_bin.h's Expect), as the driver reads it.
type binExpect struct {
	kind, flags           int
	keys                  string
	keyMin, keyMax        int64
	ordinals              int
	codes                 []int64
	codeKeys              []string
	countMin, countMax    uint64
	countTpl, site, bound string
	fns, chunks           int
	value, schema         string
}

// vectorReaders are the readers of BINARY.md §11's vectors: each value's name, kind and keys, its id block's codes and keys in code order (vectors 8 and 9), and the domains of its package functions' lookup (vector 7).
var vectorReaders = map[int]binExpect{
	1:  {value: "scalars", chunks: 1},
	2:  {value: "opts", chunks: 1},
	3:  {value: "drop", chunks: 1},
	4:  {value: "statuses", kind: 3, keys: "s", chunks: 1},
	5:  {value: "cells", kind: 3, keys: "s", chunks: 2},
	6:  {value: "misc", chunks: 1},
	7:  {value: "statuses", kind: 3, flags: 1, keys: "s", fns: 2, chunks: 1},
	8:  {value: "badges", kind: 3, keys: "i", keyMax: 65535, codes: []int64{1, 2, 3, 7}, codeKeys: []string{"founder", "veteran", "legacy", "champion"}, chunks: 1},
	9:  {value: "streams", kind: 3, keys: "i", keyMin: -1 << 31, keyMax: 1<<31 - 1, codes: []int64{0, 5}, codeKeys: []string{"main", "side"}, chunks: 1},
	10: {value: "rewards", kind: 1, chunks: 1},
}

// line is the driver's input for bytes b read with size (0: their own length) under e.
func (e binExpect) line(b []byte, size uint64) string {
	if size == 0 {
		size = uint64(len(b))
	}
	codes, keys := noField, noField
	if e.codes != nil {
		var cs []string
		for _, c := range e.codes {
			cs = append(cs, strconv.FormatInt(c, decimalBase))
		}
		codes, keys = strings.Join(cs, listSep), strings.Join(e.codeKeys, listSep)
	}
	tpl := e.countTpl
	if tpl == "" {
		tpl = noField
	}
	fields := []string{
		e.value + cbinSuffix, strconv.Itoa(e.kind), strconv.Itoa(e.flags), e.keys, fmt.Sprint(e.keyMin), fmt.Sprint(e.keyMax),
		strconv.Itoa(e.ordinals), codes, keys, fmt.Sprint(e.countMin), fmt.Sprint(e.countMax), tpl, e.site, e.bound,
		strconv.Itoa(e.fns), fmt.Sprint(size), hex.EncodeToString(b), e.schema,
	}
	return strings.Join(fields, fieldSep) + newline
}

// headCase is one file of TestBinRuntimeVectors: a vector, an edit of its bytes before its checksums are resealed, an
// edit after (a stale checksum), a change to its reader, the length given to ReadHead, and the refusal it gives.
type headCase struct {
	name   string
	vector int
	edit   func(b []byte) []byte
	stale  func(b []byte)
	reader func(e *binExpect)
	size   uint64
	want   func(file string) string
}

func put16(at int, v uint16) func([]byte) []byte {
	return func(b []byte) []byte { binary.LittleEndian.PutUint16(b[at:], v); return b }
}

func put32(at int, v uint32) func([]byte) []byte {
	return func(b []byte) []byte { binary.LittleEndian.PutUint32(b[at:], v); return b }
}

func put64(at int, v uint64) func([]byte) []byte {
	return func(b []byte) []byte { binary.LittleEndian.PutUint64(b[at:], v); return b }
}

func set(at int, v byte) func([]byte) []byte {
	return func(b []byte) []byte { b[at] = v; return b }
}

func flip(at int) func([]byte) { return func(b []byte) { b[at] ^= 0xFF } }

// both applies edits in order.
func both(edits ...func([]byte) []byte) func([]byte) []byte {
	return func(b []byte) []byte {
		for _, e := range edits {
			b = e(b)
		}
		return b
	}
}

func appendZeros(n int) func([]byte) []byte {
	return func(b []byte) []byte { return append(b, make([]byte, n)...) }
}

// mutant is case c's bytes: the vector edited, its checksums resealed at its own directory, then made stale.
func (c headCase) mutant(v []byte, e binExpect) []byte {
	b := slices.Clone(v)
	if c.edit != nil {
		b = c.edit(b)
	}
	if len(b) > rowCountAt {
		reseal(b, directoryAt, e.chunks)
	}
	if c.stale != nil {
		c.stale(b)
	}
	return b
}

// TestBinRuntimeVectors proves BINARY.md §6.1-§6.2 (BIN-24, BIN-26) and CODEGEN.md §7.5a on every compiler row: ReadHead and ReadChunk accept the ten vectors of BINARY.md §11, and refuse each mutant with diag's E8154 text, byte for byte, the earlier step winning each tie of the total order.
func TestBinRuntimeVectors(t *testing.T) {
	vectorBytes := specVectors(t)
	var cases []probeCase
	for n := 1; n <= vectorCount; n++ {
		e := reader(n, vectorBytes)
		cases = append(cases, probeCase{e.line(vectorBytes[n], 0), fmt.Sprintf(acceptFormat, rows(vectorBytes[n]), e.chunks)})
	}
	for _, c := range slices.Concat(headCases(), sectionCases(), chunkCases(), codedCases()) {
		e := reader(c.vector, vectorBytes)
		if c.reader != nil {
			c.reader(&e)
		}
		want := fmt.Sprintf(acceptFormat, rows(c.mutant(vectorBytes[c.vector], e)), e.chunks)
		if c.want != nil {
			want = c.want(e.value + cbinSuffix)
		}
		cases = append(cases, probeCase{e.line(c.mutant(vectorBytes[c.vector], e), c.size), want})
	}
	eachCompiler(t, vectorsMain, checkedFlags(), func(t *testing.T, exe string) {
		compareOutput(t, vectorsMain, exe, cases)
	})
}

func rows(b []byte) uint32 { return binary.LittleEndian.Uint32(b[rowCountAt:]) }

// reader is vector n's reader, its identifier the vector's.
func reader(n int, vectors map[int][]byte) binExpect {
	e, b := vectorReaders[n], vectors[n]
	e.schema = string(b[schemaTextAt : schemaTextAt+int(binary.LittleEndian.Uint16(b[schemaLenAt:]))])
	return e
}

// elementCount is the reader of a value whose count refinement is lo..=hi, with diag's raw template (BINARY.md §6.1 step 14).
func elementCount(lo, hi uint64, site, bound string) func(e *binExpect) {
	return func(e *binExpect) {
		i := slices.IndexFunc(diag.E8154.Def().Variants, func(v diag.Variant) bool { return v.Name == elementVariant })
		e.countMin, e.countMax, e.countTpl, e.site, e.bound = lo, hi, diag.E8154.Def().Variants[i].Template, site, bound
	}
}
