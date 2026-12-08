package gogen_test

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

// fuzzMode is the driver's mode that answers each case at once; fuzzSealBit, set in a fuzz input's flags, reseals
// its checksums before the file is read.
const (
	fuzzMode    = "fuzz"
	fuzzSealBit = 1
)

// fuzzRig is one driver process per fuzz worker, and the values it reads, built once.
var fuzzRig struct {
	once   sync.Once
	values map[string]binValue
	in     io.Writer
	out    *bufio.Reader
	err    error
}

// errFuzzRig is the rig's error until the driver has started.
var errFuzzRig = errors.New("the fuzz driver did not start")

// startFuzzRig builds the driver, starts it and sends it the site-holding templates.
func startFuzzRig(t *testing.T) {
	fuzzRig.err = errFuzzRig
	fuzzRig.values = binValues(t)
	cmd := exec.Command(buildDriver(t))
	in, err := cmd.StdinPipe()
	if err != nil {
		fuzzRig.err = err
		return
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		fuzzRig.err = err
		return
	}
	if fuzzRig.err = cmd.Start(); fuzzRig.err != nil {
		return
	}
	fuzzRig.in, fuzzRig.out = in, bufio.NewReader(out)
	for _, v := range diag.E8154.Def().Variants {
		if slices.ContainsFunc(v.Args, func(a diag.Arg) bool { return a.Name == siteArg }) {
			_, fuzzRig.err = io.WriteString(in, tplMode+fieldSep+v.Name+fieldSep+v.Template+lineSep)
		}
	}
}

// fuzzVerdict is the driver's verdict on file read as value name.
func fuzzVerdict(t *testing.T, name string, file []byte) string {
	t.Helper()
	line := strings.Join([]string{fuzzMode, name, fuzzRig.values[name].v.Schema, hex.EncodeToString(file)}, fieldSep)
	if _, err := io.WriteString(fuzzRig.in, line+lineSep); err != nil {
		t.Fatal(err)
	}
	got, err := fuzzRig.out.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(got, lineSep)
}

// fuzzSeal rewrites the checksums of b where its own head places them: its chunks by its kind and row count, as
// many as its head holds directory entries for, then its head.
func fuzzSeal(b []byte) {
	if len(b) < schemaTextAt+headTail {
		return
	}
	h := int(binary.LittleEndian.Uint32(b[headSizeAt:]))
	l := layout{h: h, dir: padTo8(schemaTextAt + int(binary.LittleEndian.Uint16(b[schemaLenAt:]))), chunks: 1}
	if h < l.dir+headTail || h > len(b) {
		return
	}
	if b[kindAt] != 0 {
		l.chunks = (int(binary.LittleEndian.Uint32(b[rowCountAt:])) + chunkRows - 1) / chunkRows
	}
	l.chunks = min(l.chunks, (h-headTail-l.dir)/dirEntryWidth)
	l.seal(b)
}

// BINARY.md §6 (BIN-24, BIN-26): on any bytes, read as any value the driver holds, rt/bin.go's verdict equals binwire.Verdict's, byte for byte, and it never panics (the driver exits on a panic).
func FuzzBinRuntime(f *testing.F) {
	for i := range driverValues {
		f.Add(uint8(i), uint8(fuzzSealBit), []byte(nil))
	}
	f.Fuzz(func(t *testing.T, value, flags uint8, edit []byte) {
		fuzzRig.once.Do(func() { startFuzzRig(t) })
		if fuzzRig.err != nil {
			t.Fatal(fuzzRig.err)
		}
		name := driverValues[int(value)%len(driverValues)]
		bv := fuzzRig.values[name]
		file := fuzzEdit(bv.file, edit)
		if flags&fuzzSealBit != 0 {
			fuzzSeal(file)
		}
		want, _ := bv.verdict(t, file)
		if got := fuzzVerdict(t, name, file); got != want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, want)
		}
	})
}

// fuzzEdit applies edit to a copy of file: each three bytes an offset (two, little-endian, modulo the length plus
// one) and a byte written there, the file growing by one when the offset is its length.
func fuzzEdit(file, edit []byte) []byte {
	b := slices.Clone(file)
	for i := 0; i+2 < len(edit); i += 3 {
		at := int(binary.LittleEndian.Uint16(edit[i:])) % (len(b) + 1)
		if at == len(b) {
			b = append(b, edit[i+2])
			continue
		}
		b[at] = edit[i+2]
	}
	return b
}
