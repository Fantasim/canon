package tsgen_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/build"
	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
	"github.com/fantasim/canonlang/internal/types"
)

const (
	binDrivers   = "testdata/bindrivers"
	binCasesJS   = "bincases.js"
	binCasesJSON = "cases.json"
	binCasesBlob = "cases.bin"
	binDataMod   = "_data"
	binBakedMod  = "_baked"
	binOK        = "ok"
	binTSExt     = ".ts"
	binJSExt     = ".js"
	binHeadAt    = 16
	binSchemaAt  = 24
	binKindAt    = 12
	binRowsAt    = 20
	binFixed     = 26
	binAlign     = 8
	binTail      = 8
	binDirEntry  = 8
	binU32       = 4
	binChunk     = 256
)

// binCase is one file a binary driver opens (CODEGEN.md §8.3): its name, the module and the opener reading it, its bytes (a range of the cases' blob), the verdict binwire.Verdict gives it in TypeScript mode (its refusal's text, or "ok"), and, for the file the build wrote, the module and value of its baked copy, which it must equal; when Keys is set, the object at Path in the value has those keys, in that order.
type binCase struct {
	Name   string   `json:"name"`
	Module string   `json:"module"`
	Open   string   `json:"open"`
	At     int      `json:"at"`
	Len    int      `json:"len"`
	Want   string   `json:"want"`
	Baked  string   `json:"baked,omitempty"`
	Value  string   `json:"value,omitempty"`
	Path   []string `json:"path,omitempty"`
	Keys   []string `json:"keys,omitempty"`
}

// binCases collects the cases of one driver run, the blob of their bytes, and the modules they read.
type binCases struct {
	cases   []binCase
	blob    []byte
	modules []string
}

// binRead is a file of value v of package p, read with the held set held (BINARY.md §6.3).
type binRead struct {
	p    *ir.Package
	v    *ir.Value
	file []byte
	held binwire.Held
}

// add records r's file as a case, its verdict binwire.Verdict's in TypeScript mode with r's held set as the reader's (BINARY.md §6.4).
func (b *binCases) add(t *testing.T, c binCase, r binRead) {
	t.Helper()
	p, v, file := r.p, r.v, r.file
	c.At, c.Len, c.Want = len(b.blob), len(file), binOK
	_, err := binwire.Verdict(p, v, file, binwire.Reader{Label: v.Name + types.BinaryDataExt, Mode: binwire.TypeScript, Held: r.held})
	var refusal *binwire.RefusalError
	switch {
	case errors.As(err, &refusal):
		c.Want = refusal.Text(v.Name + types.BinaryDataExt)
	case err != nil:
		t.Fatalf("%s: %v", c.Name, err)
	}
	b.blob = append(b.blob, file...)
	b.cases = append(b.cases, c)
}

// write writes the cases and their blob into dir, beside the driver.
func (b *binCases) write(t *testing.T, dir string) {
	t.Helper()
	data, err := json.Marshal(b.cases)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, binCasesJSON), data)

	writeFile(t, filepath.Join(dir, binCasesBlob), b.blob)
}

// binAnalyze is stage E of the project in dir, read in place, failing on any error finding.
func binAnalyze(t *testing.T, dir string) []*ir.Package {
	t.Helper()
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := build.Open(project.OS(), filepath.ToSlash(abs), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.Analyze(context.Background(), nil)
	if err != nil || a.Result().Summary.Errors > 0 {
		t.Fatalf("%s does not check: %v", dir, err)
	}
	return a.IR()
}

// binEmit is a TypeScript module a test generates: its mode, its file name's suffix, its values.
type binEmit struct {
	mode   ir.Mode
	suffix string
	values []string
}

// binModule generates p's TypeScript module of be's values, in its mode, as `<pkg><suffix>.ts` under out (CODEGEN.md §8.3); its path.
func binModule(t *testing.T, out string, p *ir.Package, be binEmit) string {
	t.Helper()
	mode := be.mode
	name := strings.ReplaceAll(p.Name, ".", "_") + be.suffix
	e := &ir.Emit{Target: ir.TargetTS, Mode: mode, Dir: out, FileName: name + binTSExt, Values: be.values}
	files, err := tsgen.Generate(p, e)
	if err != nil {
		t.Fatalf("%s %d: %v", p.Name, mode, err)
	}
	path := filepath.Join(out, name+binTSExt)
	writeFile(t, path, files[0].Content)
	return path
}

// binRun compiles the cases' modules under src with the driver beside them and runs it under node --test.
func binRun(t *testing.T, tc tsc.Toolchain, src string, cases *binCases, driver string) {
	t.Helper()
	out := compile(t, tc, src, cases.modules...)
	for _, n := range []string{driver, binCasesJS} {
		body, err := os.ReadFile(filepath.Join(binDrivers, n))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(out, n), body)
	}
	cases.write(t, out)
	runTests(t, tc, out)
}

// binSelectable are the values of p a data-mode TypeScript emit can select (CODEGEN.md §2.2, E8015, E8013, E8012): tables, keyed lists and records, none carrying package functions or a stored Never? result.
func binSelectable(p *ir.Package) []*ir.Value {
	return slices.DeleteFunc(slices.Clone(p.Values), func(v *ir.Value) bool {
		plain := v.Type.Kind == types.List && v.Type.KeyedBy == nil
		return plain || v.Name == p.FnsValue && len(p.Fns) > 0 || v.Type.Kind != types.Table && v.Type.Kind != types.List && v.Type.Kind != types.Record || neverResult(v)
	})
}

// neverResult reports a record value with a stored Never? result, which no code emit holds (E8012): binwire's fixture nfn.r, read by binwire alone (DECISIONS 690).
func neverResult(v *ir.Value) bool {
	rec, ok := v.Type.Named.(*ir.Record)
	return ok && slices.ContainsFunc(rec.Methods, func(fn *ir.ExportFn) bool {
		return fn.Result.Kind == types.Optional && fn.Result.Elem != nil && fn.Result.Elem.Kind == types.Never
	})
}

// binReseal rewrites file's chunk checksums, then its head checksum, wherever its head still says where they are (BINARY.md §5.4, §5.8): a mutation then reaches the checks past them.
func binReseal(file []byte) {
	h := int(binary.LittleEndian.Uint32(file[binHeadAt:]))
	if h%binAlign != 0 || h < binFixed || h > len(file) {
		return
	}
	l := int(binary.LittleEndian.Uint16(file[binSchemaAt:]))
	dir := (binFixed + l + binAlign - 1) / binAlign * binAlign
	chunks := (int(binary.LittleEndian.Uint32(file[binRowsAt:])) + binChunk - 1) / binChunk
	if file[binKindAt] == binwire.KindValue {
		chunks = 1
	}
	crc := crc32.MakeTable(crc32.Castagnoli)
	start := h
	for i := range chunks {
		at := dir + i*binDirEntry
		if at+binDirEntry > h-binTail {
			break
		}
		end := int(binary.LittleEndian.Uint32(file[at:]))
		if end < start || end > len(file) {
			break
		}
		binary.LittleEndian.PutUint32(file[at+binU32:], crc32.Checksum(file[start:end], crc))
		start = end
	}
	binary.LittleEndian.PutUint32(file[h-binTail:], crc32.Checksum(file[:h-binTail], crc))
}
