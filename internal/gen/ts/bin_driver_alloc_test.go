package tsgen_test

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	driverMiB      = 1 << 20
	driverMinHeap  = 64 * driverMiB
	driverSlot     = 8
	none8xTail     = 1 << 21
	claimedRows    = 1<<24 - 1
	driverFixtures = "../../binwire/testdata/fixtures"
	heapFlag       = "--max-old-space-size="
	// driverRowsLine reads a head's row count in the reader, before any check of it; driverRefusedHead is the case whose head claims the most rows.
	driverRowsLine    = `const rows = binU32At(u8, 20);`
	driverRefusedHead = "claim16M"
	// driverRefusedCount is the hostile case whose collection claims the most elements, refused for it.
	driverRefusedCount = "count.count16M"
)

var heapLine = regexp.MustCompile(`(?m)^heap ([0-9]+)$`)

// fixSubject is the driver of the fixture package fix, its files those gen/bin writes.
func fixSubject(t *testing.T, tc tsc.Toolchain) *driverSubject {
	t.Helper()
	return subjectOf(t, dirSubjects(t, tc, driverFixtures, func(p *ir.Package) map[string][]byte { return genFiles(t, p) }), "fix")
}

// replanted is s with plant in its compiled driver, or in its compiled module: a copy of its scripts, which needs no compiler.
func (s *driverSubject) replanted(t *testing.T, plant driverPlant) *driverSubject {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(s.cwd)); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(s.cwd, s.js)
	if err != nil {
		t.Fatal(err)
	}
	out := *s
	out.cwd, out.js = dir, filepath.Join(dir, rel)
	script := out.js
	if plant.module {
		script = strings.TrimSuffix(out.js, driverJSSuffix) + binJSExt
	}
	body, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, script, plant.apply(t, body, plant.module))
	return &out
}

// good is the driver's file of value name: the one gen/bin writes.
func (s *driverSubject) good(t *testing.T, name string) driverFile {
	t.Helper()
	return driverFile{name + ".good", valueNamed(t, s, name), s.files[name]}
}

// hostile is the directed hostile set of value name.
func (s *driverSubject) hostile(t *testing.T, name string) []driverFile {
	t.Helper()
	good := s.good(t, name)
	cases, err := bindiff.Hostile(good.bytes, s.p, good.v, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]driverFile, len(cases))
	for i, c := range cases {
		out[i] = driverFile{c.Name, good.v, c.File}
	}
	return out
}

// alloc runs the alloc mode on files, the first its warm-up: each file's block, its verdict binwire.Verdict's, and the heap after the warm-up.
func (s *driverSubject) alloc(t *testing.T, files []driverFile, flags ...string) (blocks []bindiff.Alloc, heap int) {
	t.Helper()
	reqs, want := s.write(t, files)
	out, errs, err := s.raw(driverAlloc, reqs, flags...)
	if err != nil {
		t.Fatalf("alloc %v: %v %s", flags, err, errs)
	}
	blocks, err = bindiff.ParseAlloc(strings.NewReader(out))
	if err != nil || len(blocks) != len(reqs) {
		t.Fatalf("%d alloc blocks for %d files: %v", len(blocks), len(reqs), err)
	}
	for i, b := range blocks {
		if b.Path != reqs[i].Path || b.OK != want[i].OK || b.Err != want[i].Err {
			t.Fatalf("%s: %+v, want %+v", files[i].name, b, want[i])
		}
	}
	if m := heapLine.FindStringSubmatch(errs); m != nil {
		heap, _ = strconv.Atoi(m[1])
	}
	return blocks, heap
}

// bounds are n × S of each file, S the constant its value's module exports (CODEGEN.md §8.3).
func (s *driverSubject) bounds(t *testing.T, files []driverFile) []uint64 {
	t.Helper()
	module, err := tsgen.Generate(s.p, s.e)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]uint64, len(files))
	for i, f := range files {
		m := regexp.MustCompile(`export const ` + f.v.Name + `AllocPerByte = ([0-9]+);`).FindSubmatch(module[0].Content)
		if m == nil {
			t.Fatalf("the module exports no S of %s", f.v.Name)
		}
		perByte, _ := strconv.Atoi(string(m[1]))
		out[i] = uint64(len(f.bytes) * perByte)
	}
	return out
}

// pastBound names each file but the warm-up whose reading allocated more than n × S bytes.
func (s *driverSubject) pastBound(t *testing.T, files []driverFile, blocks []bindiff.Alloc) []string {
	t.Helper()
	var past []string
	for i, most := range s.bounds(t, files) {
		if i > 0 && blocks[i].Bytes > most {
			past = append(past, fmt.Sprintf("%s: %d bytes allocated, past n × S = %d", files[i].name, blocks[i].Bytes, most))
		}
	}
	return past
}

// statusesFiles are the warm-up, then vec.statuses' good file, its hostile set, and claim16M of binwire's TestAllocBound, a head of 16,777,215 rows in a file of a few.
func statusesFiles(t *testing.T, vec *driverSubject) []driverFile {
	t.Helper()
	good := vec.good(t, "statuses")
	claim := slices.Clone(good.bytes)
	binary.LittleEndian.PutUint32(claim[binRowsAt:], claimedRows)
	return slices.Concat([]driverFile{good, good}, vec.hostile(t, "statuses"), []driverFile{{driverRefusedHead, good.v, bindiff.Reseal(claim)}})
}

// fixFiles are the warm-up, then none8x and count16M of binwire's TestAllocBound: fix.slots' one row claiming 16,777,215 optional records with 2 MiB of zeros after, and fix.probe's list claiming as many elements with a few bytes after.
func fixFiles(t *testing.T, fix *driverSubject) []driverFile {
	t.Helper()
	good := fix.good(t, "slots")
	row := append([]byte{0, 0xff, 0xff, 0xff, 0x07}, make([]byte, none8xTail)...)
	probe := fix.hostile(t, "probe")
	i := slices.IndexFunc(probe, func(f driverFile) bool { return f.name == driverRefusedCount })
	if i < 0 {
		t.Fatalf("no %s file", driverRefusedCount)
	}
	return []driverFile{good, good, {"none8x", good.v, binValueFile(good.v.Schema, row)}, probe[i]}
}

// TestBinDriverAllocBound is ADR-0028 §9.5: reading a file of n bytes allocates at most n × S, counted by the alloc mode as the bytes of every array, buffer and typed array the reader builds by length, for each file, accepted or refused: none8x, claim16M, count16M, and vec.statuses' good file and hostile set. The heap flag, at least 64 MB and the warm-up's heap plus n × S, is a backstop: node lets one large array past it, so that the run ends says nothing. It is below the 128 MB of one array sized by a claimed count of 16,777,215, so a by-length plant ends as a count failure or as V8's heap abort, as V8 chooses; the test fails either way, and TestBinDriverAllocPlanted is what proves the counter sees it.
func TestBinDriverAllocBound(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	vec, fix := vecSubject(t, tc), fixSubject(t, tc)
	for _, c := range []struct {
		s     *driverSubject
		files []driverFile
	}{{vec, statusesFiles(t, vec)}, {fix, fixFiles(t, fix)}} {
		_, heap := c.s.alloc(t, c.files[:1])
		if heap == 0 {
			t.Fatalf("%s: no heap after the warm-up", c.s.p.Name)
		}
		limit := max(driverMinHeap, heap+int(slices.Max(c.s.bounds(t, c.files))))
		blocks, _ := c.s.alloc(t, c.files, heapFlag+strconv.Itoa(int(math.Ceil(float64(limit)/driverMiB))))
		past := c.s.pastBound(t, c.files, blocks)
		for _, p := range past {
			t.Errorf("%s.%s", c.s.p.Name, p)
		}
		t.Logf("%s: %d files within n × S", c.s.p.Name, len(blocks)-1-len(past))
	}
}

// TestBinDriverAllocPlanted is ADR-0028 §9.5's guard: a reader that sizes an array or a typed array by a count before its bytes are known to be there, planted at a head's row count and at a collection's count, is past n × S on the file that claims 16,777,215, which it still refuses with the same text.
func TestBinDriverAllocPlanted(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	vec, fix := vecSubject(t, tc), fixSubject(t, tc)
	claimed, counted := statusesFiles(t, vec), fixFiles(t, fix)
	count := `const u = binUv(c);
    if (u < 0 || u > binMaxCount`
	for _, c := range []struct {
		name  string
		s     *driverSubject
		files []driverFile
		plant driverPlant
	}{
		{"new Array at a head's rows", vec, claimed, driverPlant{driverRowsLine, driverRowsLine + " void new Array(rows);", true, false}},
		{"Array at a head's rows", vec, claimed, driverPlant{driverRowsLine, driverRowsLine + " void Array(rows);", true, false}},
		{"Uint32Array at a head's rows", vec, claimed, driverPlant{driverRowsLine, driverRowsLine + " void new Uint32Array(rows);", true, false}},
		{"new Array at a collection's count", fix, counted, driverPlant{count, strings.Replace(count, ";", "; void new Array(u);", 1), true, false}},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := []driverFile{c.files[0], c.files[len(c.files)-1]}
			blocks, _ := c.s.replanted(t, c.plant).alloc(t, files)
			if past := c.s.pastBound(t, files, blocks); len(past) != 1 {
				t.Errorf("%s: %d bytes allocated, within n × S = %v: the planted array is not counted", files[1].name, blocks[1].Bytes, c.s.bounds(t, files))
			}
		})
	}
}

// countedCalls are constructions a reader may hold and the bytes the alloc mode counts for each: a slot of 8 bytes per element of an array built by length, the bytes of a buffer or a typed array, nothing for a list of elements.
var countedCalls = []struct {
	js    string
	bytes int
}{
	{`new Array(1000)`, 1000 * driverSlot},
	{`Array(30)`, 30 * driverSlot},
	{`Array.from({ length: 7 })`, 7 * driverSlot},
	{`new ArrayBuffer(100000)`, 100000},
	{`new Uint8Array(300000)`, 300000},
	{`new Uint32Array(4000000)`, 16000000},
	{`new Float64Array([1, 2, 3])`, 24},
	{`new Uint8Array(new ArrayBuffer(50), 8, 4)`, 50},
	{`new Array(5, 6)`, 0},
	{`new Array("5")`, 0},
	{`Array.from([1, 2, 3])`, 0},
	{`[1, 2, 3]`, 0},
}

// arrayHolds are what stays true of Array in the alloc mode, where a counting constructor takes its place.
var arrayHolds = []string{
	`Array.isArray(new Array(2))`, `Array.isArray(Array(2))`, `Array.isArray([])`, `!Array.isArray({ length: 2 })`,
	`new Array(2) instanceof Array`, `[] instanceof Array`, `new Array(2).length === 2`, `new Array(5, 6)[1] === 6`,
	`Array.from([1, 2, 3]).join() === "1,2,3"`, `Array.isArray(Array.from(new Set([1])))`, `Object.getPrototypeOf(new Array(2)) === Object.getPrototypeOf([])`,
	`new Uint8Array(2) instanceof Uint8Array`, `new ArrayBuffer(2) instanceof ArrayBuffer`,
}

// TestBinDriverAllocCounts is ADR-0028 §9.5: the alloc mode counts each construction by length at its exact bytes, and the constructors it replaces behave as before: planted at the opening of fix.slots, whose second file runs them (the warm-up is opened twice, the first uncounted) and whose third does not.
func TestBinDriverAllocCounts(t *testing.T) {
	t.Parallel()
	fix := fixSubject(t, tsc.Find(t))
	open := `export function openSlots(bytes) {`
	calls, want := make([]string, len(countedCalls)), uint64(0)
	for i, c := range countedCalls {
		calls[i] = "void (" + c.js + ");"
		want += uint64(c.bytes)
	}
	good := fix.good(t, "slots")
	files := []driverFile{good, good, good}
	at := func(body string) driverPlant {
		return driverPlant{open, "let $opened = 0;\n" + open + "\n  if (++$opened === 3) { " + body + " }", true, false}
	}
	blocks, _ := fix.replanted(t, at(strings.Join(calls, " "))).alloc(t, files)
	if got := blocks[1].Bytes - blocks[2].Bytes; got != want {
		t.Errorf("%d bytes counted for the planted constructions, want %d", got, want)
	}
	holds := `for (const [i, ok] of [` + strings.Join(arrayHolds, ", ") + `].entries()) if (!ok) throw new TypeError("not held: " + i);`
	fix.replanted(t, at(holds)).alloc(t, files)
}

// TestBinDriverAllocWarmUp is ADR-0028 §9.5: the alloc mode's first file is its warm-up, so one the reader refuses, or that cannot be read, ends the process non-zero with the text on stderr and prints no block.
func TestBinDriverAllocWarmUp(t *testing.T) {
	t.Parallel()
	vec := vecSubject(t, tsc.Find(t))
	files := statusesFiles(t, vec)
	refused, want := vec.write(t, []driverFile{files[len(files)-1], files[0]})
	missing := []bindiff.Request{{Value: "statuses", Path: filepath.Join(t.TempDir(), "missing.cbin")}}
	for _, c := range []struct {
		name string
		reqs []bindiff.Request
		text string
	}{{"refused", refused, want[0].Err}, {"unreadable", missing, "ENOENT"}} {
		t.Run(c.name, func(t *testing.T) {
			out, errs, err := vec.raw(driverAlloc, c.reqs)
			var exit *exec.ExitError
			if !errors.As(err, &exit) || out != "" || !strings.Contains(errs, c.text) {
				t.Errorf("alloc: %v, printed %q, stderr %q, want a non-zero exit, nothing printed and %q on stderr", err, out, errs, c.text)
			}
		})
	}
}
