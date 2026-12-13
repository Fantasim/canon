package tsgen_test

import (
	"bytes"
	"errors"
	"math"
	"os/exec"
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
	// driverHeapMB is the heap the alloc mode's run is allowed, in megabytes.
	driverHeapMB = 256
	// driverPlantedBytes is what a planted reader allocates in a typed array: a Uint32Array of this many elements.
	driverPlantedBytes = 4_000_000
	driverMiB          = 1 << 20
	none8xTail         = 1 << 21
	driverFixtures     = "../../binwire/testdata/fixtures"
)

// subjectOf is the driver of package name among s.
func subjectOf(t *testing.T, subs []*driverSubject, name string) *driverSubject {
	t.Helper()
	for _, s := range subs {
		if s.p.Name == name {
			return s
		}
	}
	t.Fatalf("no package %s", name)
	return nil
}

// valueNamed is the value of s's package named name.
func valueNamed(t *testing.T, s *driverSubject, name string) *ir.Value {
	t.Helper()
	i := slices.IndexFunc(s.p.Values, func(v *ir.Value) bool { return v.Name == name })
	if i < 0 {
		t.Fatalf("no value %s", name)
	}
	return s.p.Values[i]
}

// raw runs the driver in mode on reqs: its stdout, its stderr and how it ended.
func (s *driverSubject) raw(mode string, reqs []bindiff.Request, flags ...string) (stdout, stderr string, err error) {
	cmd := s.command(mode, flags...)
	var in, out, errs bytes.Buffer
	for _, r := range reqs {
		in.WriteString(r.Value + " " + r.Path + "\n")
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = &in, &out, &errs
	err = cmd.Run()
	return out.String(), errs.String(), err
}

// allocBlock is a file's block of the alloc mode: its status line, the bytes its typed arrays took, and the heap after the warm-up (0 for another file).
type allocBlock struct {
	status    string
	buf, heap int
}

var allocLine = regexp.MustCompile(`(?m)^(buf|heap) ([0-9]+)$`)

// allocBlocks parses the alloc mode's output: `== path`, the status line, `buf <n>`, and for the warm-up `heap <n>`.
func allocBlocks(t *testing.T, out string) []allocBlock {
	t.Helper()
	var blocks []allocBlock
	for _, part := range strings.Split(out, "== ")[1:] {
		lines := strings.Split(part, "\n")
		b := allocBlock{status: lines[1]}
		for _, m := range allocLine.FindAllStringSubmatch(part, -1) {
			n, _ := strconv.Atoi(m[2])
			if m[1] == "buf" {
				b.buf = n
			} else {
				b.heap = n
			}
		}
		blocks = append(blocks, b)
	}
	return blocks
}

// vecSubject is the driver of the vector package vec, its files those gen/bin writes, built with plant.
func vecSubject(t *testing.T, tc tsc.Toolchain, plant ...driverPlant) *driverSubject {
	t.Helper()
	return subjectOf(t, dirSubjects(t, tc, binVectorsDir, func(p *ir.Package) map[string][]byte { return genFiles(t, p) }, plant...), "vec")
}

// TestBinDriverModes is ADR-0028 §9.6 Decision 1's two other modes, each run once: `walk` reads every row of a file and prints nothing, and `alloc` opens the first file as a warm-up, prints its heap after its `OK`, then each file's status and the bytes its typed arrays took (R2, R3); a file the reader refuses ends `walk` non-zero with the text on stderr.
func TestBinDriverModes(t *testing.T) {
	vec := vecSubject(t, tsc.Find(t))
	good := []driverFile{{"statuses.good", valueNamed(t, vec, "statuses"), vec.files["statuses"]}, {"cells.good", valueNamed(t, vec, "cells"), vec.files["cells"]}}
	reqs, want := vec.write(t, good)
	if out, errs, err := vec.raw(driverWalk, reqs); err != nil || out != "" {
		t.Fatalf("walk: %v, printed %q, stderr %q", err, out, errs)
	}
	out, _, err := vec.raw(driverAlloc, reqs, "--max-old-space-size="+strconv.Itoa(driverHeapMB))
	if err != nil {
		t.Fatal(err)
	}
	blocks := allocBlocks(t, out)
	if len(blocks) != len(reqs) || blocks[0].status != "OK" || blocks[0].heap == 0 || blocks[1].status != "OK" || blocks[1].heap != 0 || !want[0].OK {
		t.Fatalf("alloc printed %q, want an OK and a heap line, then an OK, for %d files", out, len(reqs))
	}
	hostile, err := bindiff.Hostile(good[0].bytes, vec.p, good[0].v, nil)
	if err != nil {
		t.Fatal(err)
	}
	refused := []driverFile{{"refused", good[0].v, hostile[0].File}}
	reqs, want = vec.write(t, refused)
	_, stderr, err := vec.raw(driverWalk, reqs)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || !strings.Contains(stderr, strings.Split(want[0].Err, ": ")[0]) {
		t.Errorf("walk on a refused file: %v, stderr %q, want a non-zero exit and the refusal's text", err, stderr)
	}
}

// TestBinDriverWalkReadsEveryField is ADR-0028 §9.6 Decision 1: walk reads each field, so a getter that throws, planted in a vector's reader, ends walk non-zero and names the getter.
func TestBinDriverWalkReadsEveryField(t *testing.T) {
	plant := driverPlant{old: `name: $v1, hp: $v3`, new: `name: $v1, get hp(): number | null { void $v3; throw new Error("planted getter"); }`, module: true}
	vec := vecSubject(t, tsc.Find(t), plant)
	reqs, _ := vec.write(t, []driverFile{{"opts.good", valueNamed(t, vec, "opts"), vec.files["opts"]}})
	_, stderr, err := vec.raw(driverWalk, reqs)
	if err == nil || !strings.Contains(stderr, "planted getter") {
		t.Errorf("walk: %v, stderr %q, want it to fail on the planted getter", err, stderr)
	}
}

// TestBinDriverWrongTypes is ADR-0028 §9.6 Decision 1: a value of the wrong type, a string, a Bool or a retired mark that is none, is the driver's own error, not a refusal: the process ends non-zero, planted in a vector's reader.
func TestBinDriverWrongTypes(t *testing.T) {
	tc := tsc.Find(t)
	for _, c := range []struct {
		name, value string
		driverPlant
	}{
		{"string", "opts", driverPlant{`name: $v1, hp: $v3`, `name: [$v1, 5][1] as unknown as string, hp: $v3`, true}},
		{"Bool", "opts", driverPlant{`hasHp: $v10`, `hasHp: [$v10, 1][1] as unknown as boolean`, true}},
		{"retired", "statuses", driverPlant{`retired: $rowRetired, label: $v1, next: $v5`, `retired: 1 as unknown as boolean, label: $v1, next: $v5`, true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			vec := vecSubject(t, tc, c.driverPlant)
			reqs, _ := vec.write(t, []driverFile{{c.value + ".good", valueNamed(t, vec, c.value), vec.files[c.value]}})
			if _, err := vec.drive(reqs); !errors.Is(err, bindiff.ErrDriver) {
				t.Errorf("driven: %v, want a driver that fails", err)
			}
		})
	}
}

// slotsFile is the file of fix.slots whose one row is claimed as 2^28-1 optional elements and has 2 MiB of zeros after: none8x of binwire's TestAllocBound (ADR-0028 §9.5).
func slotsFile(t *testing.T, s *driverSubject) []byte {
	t.Helper()
	row := append([]byte{0, 0xff, 0xff, 0xff, 0x07}, make([]byte, none8xTail)...)
	return binValueFile(valueNamed(t, s, "slots").Schema, row)
}

var allocPerByte = regexp.MustCompile(`slotsAllocPerByte = ([0-9]+);`)

// TestBinDriverAllocBound is ADR-0028 §9.5 (R2, R3): the alloc mode reads a file without formatting it, so a correct reader on none8x, 2,097,232 bytes the format claims 2^28 elements of, runs under --max-old-space-size = the warm-up's heap + n × S, and its typed arrays took at most n × S.
func TestBinDriverAllocBound(t *testing.T) {
	tc := tsc.Find(t)
	fix := subjectOf(t, dirSubjects(t, tc, driverFixtures, func(p *ir.Package) map[string][]byte { return genFiles(t, p) }), "fix")
	slots := valueNamed(t, fix, "slots")
	module, err := tsgen.Generate(fix.p, fix.e)
	if err != nil {
		t.Fatal(err)
	}
	perByte, _ := strconv.Atoi(string(allocPerByte.FindSubmatch(module[0].Content)[1]))
	hostile := slotsFile(t, fix)
	reqs, _ := fix.write(t, []driverFile{{"slots.good", slots, fix.files["slots"]}, {"none8x", slots, hostile}})
	out, errs, err := fix.raw(driverAlloc, reqs[:1])
	if err != nil {
		t.Fatalf("baseline: %v %s", err, errs)
	}
	base := allocBlocks(t, out)[0].heap
	bound := base + len(hostile)*perByte
	flag := "--max-old-space-size=" + strconv.Itoa(int(math.Ceil(float64(bound)/driverMiB)))
	out, errs, err = fix.raw(driverAlloc, reqs, flag)
	if err != nil {
		t.Fatalf("under %s: %v %s", flag, err, errs)
	}
	blocks := allocBlocks(t, out)
	if len(blocks) != len(reqs) || blocks[1].buf > len(hostile)*perByte {
		t.Errorf("none8x under %s: %+v, want %d blocks and its typed arrays at most n × S = %d", flag, blocks, len(reqs), len(hostile)*perByte)
	}
}

// TestBinDriverAllocCountsTypedArrays is R2: a reader that allocates a Uint32Array of 4,000,000 elements, planted at the open of fix.slots, shows its 16,000,000 bytes in the file's buf line.
func TestBinDriverAllocCountsTypedArrays(t *testing.T) {
	tc := tsc.Find(t)
	open := `export function openSlots(bytes: ArrayBuffer | Uint8Array): Slots {`
	plant := driverPlant{old: open, new: open + "\n  void new Uint32Array(" + strconv.Itoa(driverPlantedBytes) + ");", module: true}
	var buf [2]int
	for i, p := range [][]driverPlant{nil, {plant}} {
		fix := subjectOf(t, dirSubjects(t, tc, driverFixtures, func(q *ir.Package) map[string][]byte { return genFiles(t, q) }, p...), "fix")
		reqs, _ := fix.write(t, []driverFile{{"slots.good", valueNamed(t, fix, "slots"), fix.files["slots"]}})
		out, errs, err := fix.raw(driverAlloc, reqs)
		if err != nil {
			t.Fatalf("%v %s", err, errs)
		}
		buf[i] = allocBlocks(t, out)[0].buf
	}
	if buf[1]-buf[0] < 4*driverPlantedBytes {
		t.Errorf("buf is %d, and %d with the planted array: it counts less than the 16,000,000 bytes the array took", buf[0], buf[1])
	}
}

// TestBinDriverSourceRefuses is the refusals of DriverSource (CODEGEN.md §2.3): a nil package or emit, an emit of another target, an emit without a file name, each ErrTarget or ErrMalformed, and a mode that is not data, unsupported.
func TestBinDriverSourceRefuses(t *testing.T) {
	p := &ir.Package{Name: "p", Dir: "p"}
	emit := func(mut func(e *ir.Emit)) *ir.Emit {
		e := &ir.Emit{Target: ir.TargetTS, Dir: "web", FileName: "p.ts", Mode: ir.ModeData}
		mut(e)
		return e
	}
	for _, c := range []struct {
		name string
		p    *ir.Package
		e    *ir.Emit
		want error
	}{
		{"nil package", nil, emit(func(*ir.Emit) {}), tsgen.ErrTarget},
		{"nil emit", p, nil, tsgen.ErrTarget},
		{"another target", p, emit(func(e *ir.Emit) { e.Target = ir.TargetGo }), tsgen.ErrTarget},
		{"no file name", p, emit(func(e *ir.Emit) { e.FileName = "" }), tsgen.ErrMalformed},
		{"baked mode", p, emit(func(e *ir.Emit) { e.Mode = ir.ModeBaked }), tsgen.ErrUnsupported},
		{"types mode", p, emit(func(e *ir.Emit) { e.Mode = ir.ModeTypes }), tsgen.ErrUnsupported},
	} {
		t.Run(c.name, func(t *testing.T) {
			if files, err := tsgen.DriverSource(c.p, c.e); !errors.Is(err, c.want) || files != nil {
				t.Errorf("DriverSource: %v, %d files, want %v", err, len(files), c.want)
			}
		})
	}
}
