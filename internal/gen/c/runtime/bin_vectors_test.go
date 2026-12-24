package cruntime_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// Where BINARY.md §11 lists its vectors, how a listing line reads, and the shape of the corpus.
const (
	binarySpec     = "../../../../spec/BINARY.md"
	vectorHeading  = "\n### Vector "
	sectionHeading = "\n#"
	fence          = "```"
	vectorCount    = 10
	fnsVector      = 6 // vector 7's reader
	offsetDigits   = 6
	hexBase        = 16
	byteDigits     = 2
	addressBits    = 32
	acceptFormat   = "ok %d %d"
	acceptedTable  = "ok %d %d %s"
	keysProject    = "testdata/keys"
	kindAt         = 12
	retiredLine    = "\nR:"
	lineBreak      = "\n"
	hostileDir     = "hostile"
	mutantsEach    = 400
	maxFileBytes   = 1 << 30
	chunkRows      = 256
	flagsAt        = 13
	headSizeAt     = 16
	rowCountAt     = 20
	sectionAlign   = 8
	fnsSectionAt   = 0x70
	headTail       = 8
)

// readerNames are the values bin_rows.h's readers read, in its order: BINARY.md §11's vectors 1 to 10, two more of its project, then testdata/keys's four.
var readerNames = []string{
	"vec.scalars", "vec.opts", "vec.drop", "vec.statuses", "vec.cells", "vec.misc", "flow.statuses", "coded.badges", "coded.streams", "coded.rewards",
	"coded.awards", "vec.probe", "keys.shades", "keys.slots", "keys.doors", "keys.steps",
}

// vectorTitle reads a vector heading: its number, its length and its SHA-256.
var vectorTitle = regexp.MustCompile("^([0-9]+): .*\\(([0-9,]+) bytes, SHA-256 `([0-9a-f]{64})`\\)")

// vector is a value one of the driver's readers reads: its package, its reader's number and its good file.
type vector struct {
	reader int
	name   string
	p      *ir.Package
	v      *ir.Value
	file   []byte
}

func (x vector) label() string { return x.v.Name + cruntime.CbinSuffix }

// loadVectors analyses the vectors' project and testdata/keys once, and reads each value's committed file, or encodes the values of testdata/keys, which has none.
var loadVectors = sync.OnceValues(func() ([]vector, error) {
	byName := map[string]vector{}
	for _, dir := range []string{cruntime.VectorsDir, keysProject} {
		if err := addValues(byName, dir); err != nil {
			return nil, err
		}
	}
	out := make([]vector, 0, len(readerNames))
	for i, name := range readerNames {
		x := byName[name]
		if x.v == nil {
			return nil, fmt.Errorf("no project has a value %s: %w", name, os.ErrNotExist)
		}
		x.reader, x.name = i, name
		var err error
		if x.file, err = os.ReadFile(filepath.Join(cruntime.VectorsDir, name+cruntime.CbinSuffix)); errors.Is(err, os.ErrNotExist) {
			x.file, err = binwire.Encode(&binwire.Input{Pkg: x.p, Value: x.v})
		}
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
})

// addValues adds the values of the project at dir to byName, by package and name.
func addValues(byName map[string]vector, dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	pr, err := build.Open(project.OS(), filepath.ToSlash(abs), build.Options{})
	if err != nil {
		return err
	}
	a, err := pr.Analyze(context.Background(), nil)
	if err != nil {
		return err
	}
	for _, p := range a.IR() {
		for _, v := range p.Values {
			byName[p.Name+"."+v.Name] = vector{p: p, v: v}
		}
	}
	return nil
}

func vectors(t *testing.T) []vector {
	t.Helper()
	out, err := loadVectors()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// judge is binwire.Verdict on file as x: the verdict dump of a file it accepts, else the refusal.
func (x vector) judge(t *testing.T, file []byte) (string, *binwire.RefusalError) {
	t.Helper()
	dump, err := binwire.Verdict(x.p, x.v, file, binwire.Reader{Label: x.label()})
	var r *binwire.RefusalError
	if err != nil && !errors.As(err, &r) {
		t.Fatalf("%s: %v", x.name, err)
	}
	return dump, r
}

// line is the driver's line of file read as x.
func (x vector) line(file []byte) string {
	return cruntime.FileLine(x.label(), x.reader, 0, cruntime.SchemaOf(x.file), file)
}

// verdict is the case of file read as x, and binwire's variant, "" for a file it accepts: the refusal's offset and its text, or its variant where that text names a site; or the rows, the chunks and a table's retired bits.
func (x vector) verdict(t *testing.T, file []byte) (cruntime.BinCase, string) {
	t.Helper()
	dump, r := x.judge(t, file)
	if r == nil {
		return cruntime.NewBinCase(x.line(file), accepted(file, dump)), ""
	}
	text := r.Text(x.label())
	if cruntime.SiteVariant(r.Variant) {
		text = r.Variant
	}
	return cruntime.NewBinCase(x.line(file), cruntime.RefusalLine(offsetOf(t, r), text)), r.Variant
}

// noByte are the variants whose text names no byte, each with canon_bin_error's offset as CBR-09 gives it: 0, but the identifier's first byte for `schema`.
var noByte = map[string]int64{"length": 0, "notData": 0, "version": 0, "noRow": 0, "schema": schemaTextAt}

// offsetOf is the offset of a refusal: binwire's, or noByte's where binwire gives none.
func offsetOf(t *testing.T, r *binwire.RefusalError) int64 {
	t.Helper()
	if at, ok := noByte[r.Variant]; ok != (r.Offset < 0) {
		t.Fatalf("%s: binwire's offset is %d", r.Variant, r.Offset)
	} else if ok {
		return at
	}
	return r.Offset
}

// accepted is the driver's line for a file it opens, whose verdict dump is dump: a table's retired bits are its `R:` line.
func accepted(file []byte, dump string) string {
	n := binary.LittleEndian.Uint32(file[rowCountAt:])
	chunks := (n + chunkRows - 1) / chunkRows
	if file[kindAt] != binwire.KindTable {
		return fmt.Sprintf(acceptFormat, n, chunks)
	}
	_, bits, _ := strings.Cut(dump, retiredLine)
	bits, _, _ = strings.Cut(bits, lineBreak)
	return fmt.Sprintf(acceptedTable, n, chunks, bits)
}

// BINARY.md §5, §6.1, §6.2, §11 (BIN-24, BIN-26), CODEGEN.md §8a.12 CBR-02, CBR-04, CBR-09: the ten vectors, their bytes those §11 lists, open; the seventh, whose head holds package functions, is `flags` to a C reader, which expects none, and opens without them; then every row and key is found where the head puts it (bin_main.c's check_open), and the values beyond them, an enum's ordinals and a negative code among their keys, open too. A table's retired bits are where the head puts them.
func TestCBinVectors(t *testing.T) {
	t.Parallel()
	listed := listedVectors(t)
	var cases []cruntime.BinCase
	for i, x := range vectors(t) {
		if i < vectorCount && !bytes.Equal(x.file, listed[i]) {
			t.Fatalf("%s: the committed file is not BINARY.md's vector %d", x.name, i+1)
		}
		dump, r := x.judge(t, x.file)
		if r != nil {
			t.Fatalf("%s: binwire refuses it: %v", x.name, r)
		}
		file := x.file
		if i == fnsVector {
			cases = append(cases, cruntime.NewBinCase(x.line(file), cruntime.RefusalLine(flagsAt, diag.E8154.TextFlags(x.label(), 1, 0))))
			file = withoutFns(file)
		}
		cases = append(cases, cruntime.NewBinCase(x.line(file), accepted(file, dump)))
	}
	cruntime.RunBinCases(t, cases)
}

// withoutFns is vector 7 without its package functions: the block from fnsSectionAt to the head's checksum cut, its flag cleared.
func withoutFns(file []byte) []byte {
	head := int(binary.LittleEndian.Uint32(file[headSizeAt:]))
	cut := head - headTail - fnsSectionAt
	out := slices.Concat(file[:fnsSectionAt], file[head-headTail:])
	out[flagsAt] = 0
	binary.LittleEndian.PutUint32(out[headSizeAt:], uint32(head-cut))
	dir := out[directoryOf(out):]
	binary.LittleEndian.PutUint32(dir, binary.LittleEndian.Uint32(dir)-uint32(cut))
	return bindiff.Reseal(out)
}

// directoryOf is where a head's directory starts: past its schema, padded.
func directoryOf(b []byte) int {
	end := len(cruntime.SchemaOf(b)) + schemaTextAt
	return (end + sectionAlign - 1) / sectionAlign * sectionAlign
}

// schemaTextAt is where a head's schema identifier starts (BINARY.md §5.1).
const schemaTextAt = 26

// listedVectors are BINARY.md §11's ten vectors: each one's committed file held against its listing's bytes, length and SHA-256 (vector 5's listing leaves its repeated rows out).
func listedVectors(t *testing.T) [][]byte {
	t.Helper()
	data, err := os.ReadFile(binarySpec)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(data), vectorHeading)[1:]
	if len(parts) != vectorCount {
		t.Fatalf("BINARY.md §11 lists %d vectors, want %d", len(parts), vectorCount)
	}
	var out [][]byte
	for i, x := range vectors(t)[:vectorCount] {
		m := vectorTitle.FindStringSubmatch(parts[i])
		if m == nil || m[1] != strconv.Itoa(i+1) {
			t.Fatalf("BINARY.md: an unreadable vector heading %.60q", parts[i])
		}
		sum := sha256.Sum256(x.file)
		if strings.ReplaceAll(m[2], ",", "") != strconv.Itoa(len(x.file)) || m[3] != hex.EncodeToString(sum[:]) {
			t.Fatalf("vector %d: %d bytes, SHA-256 %x; BINARY.md says %s, %s", i+1, len(x.file), sum, m[2], m[3])
		}
		checkListing(t, i+1, parts[i], x.file)
		out = append(out, x.file)
	}
	return out
}

// checkListing holds file to each line of its hex listing: an offset, then the bytes there up to the first word that is none.
func checkListing(t *testing.T, n int, part string, file []byte) {
	t.Helper()
	section, _, _ := strings.Cut(part, sectionHeading)
	blocks := strings.Split(section, fence)
	lines := 0
	for _, line := range strings.Split(blocks[max(len(blocks)-2, 0)], "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || len(fields[0]) != offsetDigits {
			continue
		}
		at, err := strconv.ParseUint(fields[0], hexBase, addressBits)
		if err != nil {
			continue
		}
		var want []byte
		for _, f := range fields[1:] {
			b, err := hex.DecodeString(f)
			if err != nil || len(f) != byteDigits {
				break
			}
			want = append(want, b...)
		}
		if lines++; int(at) > len(file) || !bytes.HasPrefix(file[at:], want) {
			t.Fatalf("vector %d differs from its listing at %#x", n, at)
		}
	}
	if lines == 0 {
		t.Fatalf("vector %d has no listing", n)
	}
}

// BINARY.md §6 (BIN-24, BIN-26; ADR-0028 §9.6), CODEGEN.md §8a.12 CBR-02, CBR-08, CBR-09, CBR-15: of every directed hostile file of each vector's value, every tie of the total order the vectors have room for, and seeded mutants of one to three faults, the C runtime gives binwire's verdict: the same first failure at the same offset, its text byte for byte. Every head and chunk variant and every item's is met.
func TestCBinVerdicts(t *testing.T) {
	t.Parallel()
	var cases []cruntime.BinCase
	met := map[string]bool{}
	add := func(x vector, file []byte) {
		c, variant := x.verdict(t, file)
		met[variant] = true
		cases = append(cases, c)
	}
	for _, x := range vectors(t) {
		if x.reader == fnsVector {
			continue
		}
		hostile, err := bindiff.Hostile(x.file, x.p, x.v, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range hostile {
			if c.Mode == binwire.Strict && c.Held == nil {
				add(x, c.File)
			}
		}
		for _, m := range bindiff.Mutants(x.file, mutantsEach) {
			add(x, m.File)
		}
		for _, file := range hostileFiles(t, x.name) {
			add(x, file)
		}
		for _, file := range slices.Concat(headFaults(x), rowFaults(x), shortFiles(x)) {
			add(x, file)
		}
	}
	for _, v := range cruntime.HeldVariants() {
		if !met[v] && !slices.Contains(unmet, v) {
			t.Errorf("no file gives %s", v)
		}
	}
	cruntime.RunBinCases(t, cases)
}

// unmet are the variants no value of the vectors can give, held by the package's item tests or by the generated readers': absent forms (a Bool outside a bit area, a Never? field, an arm, a union over String, a lookup's domain, a recursive type) and `scratch`.
var unmet = []string{"boolByte", "neverPresent", "arm", "literal", "cells", "depth", "scratch"}

// hostileFiles are the committed hostile files of a value, the ties of the order among them.
func hostileFiles(t *testing.T, name string) [][]byte {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(cruntime.VectorsDir, hostileDir, name+".*"+cruntime.CbinSuffix))
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	return out
}

// shortFiles are x's file with no row, its head alone with an empty directory and no key, and with its last chunk cut to one word and its padding; the last also with row counts whose key ends, no longer than the head or the file, end past the file from where the key column starts.
func shortFiles(x vector) [][]byte {
	dir, head := directoryOf(x.file), int(binary.LittleEndian.Uint32(x.file[headSizeAt:]))
	empty := append(slices.Clone(x.file[:dir]), make([]byte, headTail)...)
	binary.LittleEndian.PutUint32(empty[rowCountAt:], 0)
	binary.LittleEndian.PutUint32(empty[headSizeAt:], uint32(len(empty)))
	start, last := head, dir
	for rows := binary.LittleEndian.Uint32(x.file[rowCountAt:]); rows > chunkRows; rows -= chunkRows {
		start, last = int(binary.LittleEndian.Uint32(x.file[last:])), last+2*wordBytes
	}
	cut := slices.Clone(x.file[:start+sectionAlign])
	binary.LittleEndian.PutUint32(cut[last:], uint32(len(cut)))
	counts := lies(cut, rowCountAt, uint32(head-headTail)/wordBytes, uint32(head)/wordBytes, uint32(len(cut))/wordBytes)
	return append(counts, bindiff.Reseal(empty), bindiff.Reseal(cut))
}

// headFaults are heads that lie in one word, sealed again where the seal still fits: a row count about a chunk's, a section's, the head's, the file's and the format's bounds; a head size below the least, about its own and the file's, and past the format's; a schema identifier too short to be one; each of the first section words about them and about the bytes a String key column leaves its keys.
func headFaults(x vector) [][]byte {
	var out [][]byte
	lie := func(at int, words ...uint32) { out = append(out, lies(x.file, at, words...)...) }
	n, head, size := binary.LittleEndian.Uint32(x.file[rowCountAt:]), binary.LittleEndian.Uint32(x.file[headSizeAt:]), uint32(len(x.file))
	tail, dir := head-headTail, directoryOf(x.file)
	lie(rowCountAt, 0, 1, 2, n-1, n+1, 2*n, 8*n, chunkRows-1, chunkRows, chunkRows+1, 1<<16, 1<<24-1, 1<<24, 1<<32-1)
	lie(rowCountAt, tail/wordBytes, head/wordBytes, size/wordBytes)
	for low := uint32(0); low < binwire.MinHeadBytes; low += sectionAlign {
		lie(headSizeAt, low)
	}
	lie(headSizeAt, head-sectionAlign, head+sectionAlign, size, size+sectionAlign, maxFileBytes, 1<<32-sectionAlign)
	id := binary.LittleEndian.Uint32(x.file[schemaLenAt:]) >> 16 << 16
	for n := range uint32(maxShortID) {
		lie(schemaLenAt, id|n)
	}
	room := tail - uint32(dir) - 2*wordBytes*((n+chunkRows-1)/chunkRows) - wordBytes*n
	for at := dir; at < int(tail) && at < dir+maxWords*wordBytes; at += wordBytes {
		lie(at, 0, 1, head, head+sectionAlign, size, 1<<31-1, 1<<31, 1<<32-1, room, room+1, room+sectionAlign)
	}
	return out
}

// rowFaults are files whose first chunk lies about its first or its last row end, about the end it has and past the chunk, though not always past the file; TestCBinReadShape lies about the later chunks of a table.
func rowFaults(x vector) [][]byte {
	rows := int(min(binary.LittleEndian.Uint32(x.file[rowCountAt:]), chunkRows))
	first := int(binary.LittleEndian.Uint32(x.file[headSizeAt:]))
	var out [][]byte
	for _, at := range []int{first, first + (rows-1)*wordBytes} {
		end := binary.LittleEndian.Uint32(x.file[at:])
		out = append(out, lies(x.file, at, 0, end-1, end+1, end+sectionAlign, uint32(len(x.file)), 1<<32-1)...)
	}
	return out
}

// lies are file with each of words written at byte at, sealed again.
func lies(file []byte, at int, words ...uint32) [][]byte {
	var out [][]byte
	for _, word := range words {
		b := slices.Clone(file)
		binary.LittleEndian.PutUint32(b[at:], word)
		out = append(out, bindiff.Reseal(b))
	}
	return out
}

// maxWords bounds the words of a head headFaults replaces, each of wordBytes; maxShortID bounds the schema lengths it writes at schemaLenAt, the word that starts with one.
const (
	maxWords    = 40
	wordBytes   = 4
	maxShortID  = 11
	schemaLenAt = 24
)

// CODEGEN.md §8a.12 CBR-01, DECISIONS 786: canon_bin_read_head traps on a NULL file whose length is not 0, before it judges the length or reads a byte, and refuses one of no byte as any file too short.
func TestCBinNull(t *testing.T) {
	t.Parallel()
	var cases []cruntime.BinCase
	for _, x := range vectors(t) {
		for _, claimed := range []uint64{0, 1, binwire.MinHeadBytes, 39, uint64(len(x.file)), maxFileBytes, maxFileBytes + 1} {
			line, want := cruntime.FileLine(x.label(), x.reader, claimed, cruntime.SchemaOf(x.file), nil), "trap"
			if claimed == 0 {
				want = cruntime.RefusalLine(0, diag.E8154.TextNotData(x.label()))
			}
			cases = append(cases, cruntime.NewBinCase(strings.Replace(line, "file", "null", 1), want))
		}
	}
	cruntime.RunBinCases(t, cases)
}

// CODEGEN.md §8a.12 CBR-02, CBR-10, BINARY.md §6.1 steps 1 to 4: a length past 2^30 is refused before any byte is read (the block holds none), whatever the magic; a file cut at every length is refused without a read past it.
func TestCBinLength(t *testing.T) {
	t.Parallel()
	var cases []cruntime.BinCase
	for _, x := range vectors(t) {
		for _, claimed := range []uint64{maxFileBytes + 1, maxFileBytes + 8, 1 << 32, 1<<32 + 104, 1 << 62} {
			cases = append(cases, cruntime.NewBinCase(cruntime.FileLine(x.label(), x.reader, claimed, cruntime.SchemaOf(x.file), nil), cruntime.RefusalLine(0, diag.E8154.TextLength(x.label(), int64(claimed)))))
		}
		if x.reader == fnsVector {
			continue
		}
		step := 1 + len(x.file)/chunkRows
		for n := 0; n < len(x.file); n += step {
			c, _ := x.verdict(t, slices.Clone(x.file[:n]))
			sealed, _ := x.verdict(t, bindiff.Reseal(slices.Clone(x.file[:n])))
			cases = append(cases, c, sealed)
		}
	}
	cruntime.RunBinCases(t, cases)
}
