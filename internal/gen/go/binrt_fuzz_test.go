package gogen_test

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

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
	in     io.WriteCloser
	out    *bufio.Reader
	err    error
	cmd    *exec.Cmd
	dir    string
}

// fuzzRemoveTries and fuzzRemoveWait bound the removal of the rig's directory: on Windows an executable that has just exited stays locked for a moment.
const (
	fuzzRemoveTries = 20
	fuzzRemoveWait  = 100 * time.Millisecond
	fuzzRigDirName  = "canon-fuzz-rig"
	fuzzRigExeName  = "rig.exe"
	fuzzRigExeMode  = 0o755
)

// stopFuzzRig ends the rig's driver, removes its directory and resets the rig, so a second run of the target (-count=2) starts its own: the driver's input is closed, its exit waited for (a driver that fails is reported), then the directory removed, retried while a just-exited executable is locked; a directory that cannot be removed is reported.
func stopFuzzRig(t testing.TB) {
	t.Helper()
	defer resetFuzzRig()
	if fuzzRig.cmd != nil {
		_ = fuzzRig.in.Close()
		if err := fuzzRig.cmd.Wait(); err != nil {
			t.Errorf("the fuzz driver: %v", err)
		}
	}
	var err error
	for range fuzzRemoveTries {
		if err = os.RemoveAll(fuzzRig.dir); err == nil {
			return
		}
		time.Sleep(fuzzRemoveWait)
	}
	t.Errorf("the fuzz rig's directory: %v", err)
}

// resetFuzzRig puts the rig back as it was before its first start.
func resetFuzzRig() {
	fuzzRig.once = sync.Once{}
	fuzzRig.values, fuzzRig.in, fuzzRig.out, fuzzRig.err, fuzzRig.cmd, fuzzRig.dir = nil, nil, nil, nil, nil, ""
}

// fuzzRigCopy copies the built driver exe into the rig's own directory, so that the running process never sits in a t.TempDir that a sub-test removes while it runs.
func fuzzRigCopy(exe string) (string, error) {
	b, err := os.ReadFile(exe)
	if err != nil {
		return "", err
	}
	to := filepath.Join(fuzzRig.dir, fuzzRigExeName)
	return to, os.WriteFile(to, b, fuzzRigExeMode)
}

// errFuzzRig is the rig's error until the driver has started.
var errFuzzRig = errors.New("the fuzz driver did not start")

// startFuzzRig builds the driver, starts it and sends it the site-holding templates.
func startFuzzRig(t *testing.T) {
	fuzzRig.err = errFuzzRig
	fuzzRig.values = binValues(t)
	exe, err := fuzzRigCopy(buildDriver(t))
	if err != nil {
		fuzzRig.err = err
		return
	}
	cmd := exec.Command(exe)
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
	fuzzRig.cmd = cmd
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
	dir, err := os.MkdirTemp("", fuzzRigDirName)
	if err != nil {
		f.Fatal(err)
	}
	fuzzRig.dir = dir
	f.Cleanup(func() { stopFuzzRig(f) })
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
