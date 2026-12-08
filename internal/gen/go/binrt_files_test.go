package gogen_test

import (
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
)

// The projects whose values the runtime unit tests encode: this package's, and BINARY.md §11's vectors (binwire's).
const (
	binrtProject   = "testdata/binrt"
	vectorsProject = "../../binwire/testdata/vectors"
	binLabel       = "the/data.cbin"
	okVerdict      = "ok"
	listingSep     = "  "
	labelSep       = ": "
	headTail       = 8
	headSizeAt     = 16
	rowCountAt     = 20
	schemaLenAt    = 24
	schemaTextAt   = 26
	byteAlign      = 8
	u32Width       = 4
	dirEntryWidth  = 8
	chunkRows      = 256
)

// driverAliases are driver readers of a value under another name: coded.badges read with its codes given out of order.
var driverAliases = map[string]string{"coded.unsorted": "coded.badges"}

// binValue is one value of a project as the runtime tests read it: its package and value, and its encoded file.
type binValue struct {
	p    *ir.Package
	v    *ir.Value
	file []byte
}

// binValues analyzes both projects and encodes each of their values the driver reads, keyed `<package>.<value>`.
func binValues(t *testing.T) map[string]binValue {
	t.Helper()
	out := map[string]binValue{}
	for _, dir := range []string{binrtProject, vectorsProject} {
		a, err := openProject(t, dir).Analyze(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if res := a.Result(); res.Summary.Errors > 0 {
			var b strings.Builder
			_ = diag.Render(&b, res.Files, res.List, diag.RenderOptions{})
			t.Fatalf("%s does not check:\n%s", dir, b.String())
		}
		for _, p := range a.IR() {
			encodeValues(t, p, out)
		}
	}
	for alias, name := range driverAliases { //canon:unordered each alias alone
		out[alias] = out[name]
	}
	for _, name := range driverValues {
		if _, ok := out[name]; !ok {
			t.Fatalf("no value %s", name)
		}
	}
	return out
}

// encodeValues encodes each value of p the driver reads into out.
func encodeValues(t *testing.T, p *ir.Package, out map[string]binValue) {
	t.Helper()
	methods, _ := ir.DataMethods(p)
	for _, v := range p.Values {
		if !slices.Contains(driverValues, p.Name+"."+v.Name) {
			continue
		}
		file, err := binwire.Encode(&binwire.Input{Pkg: p, Value: v, Methods: methods})
		if err != nil {
			t.Fatalf("%s.%s: %v", p.Name, v.Name, err)
		}
		out[p.Name+"."+v.Name] = binValue{p: p, v: v, file: file}
	}
}

// verdict is binwire's verdict on file as value bv, in strict mode with no held set (BINARY.md §6): "ok", or its refusal's text and variant.
func (bv binValue) verdict(t *testing.T, file []byte) (string, string) {
	t.Helper()
	_, err := binwire.Verdict(bv.p, bv.v, file, binwire.Reader{Label: binLabel})
	if err == nil {
		return okVerdict, ""
	}
	var refusal *binwire.RefusalError
	if !errors.As(err, &refusal) {
		t.Fatalf("%s: %v", bv.v.Name, err)
	}
	return refusal.Text(binLabel), refusal.Variant
}

// itemAt is the offset of the first item binwire.Listing labels label in file, -1 for none.
func (bv binValue) itemAt(t *testing.T, label string) int {
	t.Helper()
	listing, err := binwire.Listing(bv.file, bv.p, bv.v)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(listing), "\n") {
		parts := strings.Split(line, listingSep)
		if len(parts) < 3 || !strings.HasPrefix(parts[2], label+labelSep) && parts[2] != label {
			continue
		}
		at, err := strconv.ParseInt(parts[0], 16, 64)
		if err != nil {
			t.Fatal(err)
		}
		return int(at)
	}
	t.Fatalf("%s: no item %q in its listing", bv.v.Name, label)
	return -1
}

// layout is where a file's head, directory and chunks lie, read from a valid file before an edit.
type layout struct {
	h, dir, chunks int
}

func layoutOf(b []byte) layout {
	l := int(binary.LittleEndian.Uint16(b[schemaLenAt:]))
	dir := padTo8(schemaTextAt + l)
	chunks := 1
	if b[12] != 0 {
		chunks = (int(binary.LittleEndian.Uint32(b[rowCountAt:])) + chunkRows - 1) / chunkRows
	}
	return layout{h: int(binary.LittleEndian.Uint32(b[headSizeAt:])), dir: dir, chunks: chunks}
}

func padTo8(n int) int { return (n + byteAlign - 1) / byteAlign * byteAlign }

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// seal rewrites the checksums of b at the places l names: each chunk's whose range lies in b, then the head's.
func (l layout) seal(b []byte) []byte {
	start := l.h
	for c := range l.chunks {
		entry := l.dir + c*dirEntryWidth
		if entry+dirEntryWidth > len(b) {
			break
		}
		end := int(binary.LittleEndian.Uint32(b[entry:]))
		if start <= end && end <= len(b) {
			binary.LittleEndian.PutUint32(b[entry+u32Width:], crc32.Checksum(b[start:end], castagnoli))
		}
		start = end
	}
	if l.h >= headTail && l.h <= len(b) {
		binary.LittleEndian.PutUint32(b[l.h-headTail:], crc32.Checksum(b[:l.h-headTail], castagnoli))
	}
	return b
}

// edit is a change to a file's bytes.
type edit func(b []byte) []byte

// sealed applies the edits to a copy of file, then rewrites its checksums where file had them.
func sealed(file []byte, edits ...edit) []byte {
	b := slices.Clone(file)
	for _, e := range edits {
		b = e(b)
	}
	return layoutOf(file).seal(b)
}

// stale applies the edits to a copy of file and keeps its checksums.
func stale(file []byte, edits ...edit) []byte {
	b := slices.Clone(file)
	for _, e := range edits {
		b = e(b)
	}
	return b
}

func setByte(at int, v byte) edit { return func(b []byte) []byte { b[at] = v; return b } }

func setU16(at int, v uint16) edit {
	return func(b []byte) []byte { binary.LittleEndian.PutUint16(b[at:], v); return b }
}

func setU32(at int, v uint32) edit {
	return func(b []byte) []byte { binary.LittleEndian.PutUint32(b[at:], v); return b }
}

func setU64(at int, v uint64) edit {
	return func(b []byte) []byte { binary.LittleEndian.PutUint64(b[at:], v); return b }
}

func appendBytes(tail ...byte) edit { return func(b []byte) []byte { return append(b, tail...) } }

func cut(n int) edit { return func(b []byte) []byte { return b[:n] } }

// splice replaces the n bytes at at with with, then moves every later end a kind-0 file holds: its row's end and the file's end, both in its one chunk, and the chunk's padding (BINARY.md §5.4).
func splice(at, n int, with ...byte) edit {
	return func(b []byte) []byte {
		l := layoutOf(b)
		rowEnd := l.h + u32Width + int(binary.LittleEndian.Uint32(b[l.h:]))
		row := slices.Concat(b[l.h+u32Width:at], with, b[at+n:rowEnd])
		out := slices.Concat(b[:l.h], binary.LittleEndian.AppendUint32(nil, uint32(len(row))), row)
		out = append(out, make([]byte, padTo8(len(out))-len(out))...)
		binary.LittleEndian.PutUint32(out[l.dir:], uint32(len(out)))
		return out
	}
}

// shiftHead inserts n zero bytes before the head's checksum, moving H and every directory end by n.
func shiftHead(n int) edit {
	return func(b []byte) []byte {
		l := layoutOf(b)
		out := slices.Concat(b[:l.h-headTail], make([]byte, n), b[l.h-headTail:])
		binary.LittleEndian.PutUint32(out[headSizeAt:], uint32(l.h+n))
		for c := range l.chunks {
			at := l.dir + c*dirEntryWidth
			binary.LittleEndian.PutUint32(out[at:], binary.LittleEndian.Uint32(out[at:])+uint32(n))
		}
		return out
	}
}

// replace is the edit writing with at at, the same length.
func replace(at int, with ...byte) edit {
	return func(b []byte) []byte { copy(b[at:], with); return b }
}
