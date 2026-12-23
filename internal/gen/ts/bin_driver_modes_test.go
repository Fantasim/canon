package tsgen_test

import (
	"bytes"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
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

// vecSubject is the driver of the vector package vec, its files those gen/bin writes, built with plant.
func vecSubject(t *testing.T, tc tsc.Toolchain, plant ...driverPlant) *driverSubject {
	t.Helper()
	return subjectOf(t, dirSubjects(t, tc, binVectorsDir, func(p *ir.Package) map[string][]byte { return genFiles(t, p) }, plant...), "vec")
}

// TestBinDriverModes is ADR-0028 §9.6 Decision 1's two other modes, each run once: `walk` reads every row of a file and prints nothing, and `alloc` opens the first file as a warm-up, gives its heap on stderr, then prints each file's status and the bytes its reading allocated (§9.5); a file the reader refuses ends `walk` non-zero with the text on stderr.
func TestBinDriverModes(t *testing.T) {
	t.Parallel()
	vec := vecSubject(t, tsc.Find(t))
	good := []driverFile{{"statuses.good", valueNamed(t, vec, "statuses"), vec.files["statuses"]}, {"cells.good", valueNamed(t, vec, "cells"), vec.files["cells"]}}
	reqs, _ := vec.write(t, good)
	if out, errs, err := vec.raw(driverWalk, reqs); err != nil || out != "" {
		t.Fatalf("walk: %v, printed %q, stderr %q", err, out, errs)
	}
	blocks, heap := vec.alloc(t, good)
	if heap == 0 || slices.ContainsFunc(blocks, func(b bindiff.Alloc) bool { return !b.OK || b.Bytes == 0 }) {
		t.Fatalf("alloc: %+v and a heap of %d, want two files accepted, the bytes each took and the warm-up's heap", blocks, heap)
	}
	hostile, err := bindiff.Hostile(good[0].bytes, vec.p, good[0].v, nil)
	if err != nil {
		t.Fatal(err)
	}
	refused := []driverFile{{"refused", good[0].v, hostile[0].File}}
	reqs, want := vec.write(t, refused)
	_, stderr, err := vec.raw(driverWalk, reqs)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || !strings.Contains(stderr, strings.Split(want[0].Err, ": ")[0]) {
		t.Errorf("walk on a refused file: %v, stderr %q, want a non-zero exit and the refusal's text", err, stderr)
	}
}

// TestBinDriverWalkReadsEveryField is ADR-0028 §9.6 Decision 1: walk reads each field, so a getter that throws, planted in a vector's reader, ends walk non-zero and names the getter.
func TestBinDriverWalkReadsEveryField(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	tc := tsc.Find(t)
	for _, c := range []struct {
		name, value string
		driverPlant
	}{
		{"string", "opts", driverPlant{`name: $v1, hp: $v3`, `name: [$v1, 5][1] as unknown as string, hp: $v3`, true, false}},
		{"Bool", "opts", driverPlant{`hasHp: $v10`, `hasHp: [$v10, 1][1] as unknown as boolean`, true, false}},
		{"retired", "statuses", driverPlant{`retired: $rowRetired, label: $v1, next: $v5`, `retired: 1 as unknown as boolean, label: $v1, next: $v5`, true, false}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			vec := vecSubject(t, tc, c.driverPlant)
			reqs, _ := vec.write(t, []driverFile{{c.value + ".good", valueNamed(t, vec, c.value), vec.files[c.value]}})
			if _, err := vec.drive(reqs); !errors.Is(err, bindiff.ErrDriver) {
				t.Errorf("driven: %v, want a driver that fails", err)
			}
		})
	}
}

// TestBinDriverOwnFaults is CODEGEN.md §8.3: a refusal is a plain Error, so an error of another class, a RangeError while the driver formats an accepted file or a TypeError in the reader, is a fault and not a verdict: the process ends non-zero, with the fault on stderr.
func TestBinDriverOwnFaults(t *testing.T) {
	t.Parallel()
	vec := vecSubject(t, tsc.Find(t))
	reqs, _ := vec.write(t, []driverFile{vec.good(t, "opts")})
	for _, c := range []struct {
		fault string
		driverPlant
	}{
		{"RangeError: Invalid string length", driverPlant{old: `export const hex = (b) => `, new: `export const hex = (b) => "a".repeat(2 ** 30) + `}},
		{"TypeError: Cannot read properties of null", driverPlant{`export function openOpts(bytes) {`, `export function openOpts(bytes) { null.length;`, true, false}},
	} {
		t.Run(c.fault, func(t *testing.T) {
			got, err := vec.replanted(t, c.driverPlant).drive(reqs)
			if !errors.Is(err, bindiff.ErrDriver) || !strings.Contains(err.Error(), c.fault) {
				t.Errorf("driven: %+v, %v, want a driver that fails with the fault", got, err)
			}
		})
	}
}

// TestBinDriverEscapes is ADR-0028 §9.6 Decision 1: a refusal's text is one `ERR` line, a backslash, a line feed and a carriage return in it written \\, \n and \r, as bindiff writes the reference's, on a file whose refusal names a key holding the three; a driver that leaves any one as it is disagrees or breaks the protocol.
func TestBinDriverEscapes(t *testing.T) {
	t.Parallel()
	vec := vecSubject(t, tsc.Find(t))
	good := vec.good(t, "statuses")
	file := slices.Clone(good.bytes)
	copy(file[bytes.LastIndex(file, []byte("closed")):], "c\n\\\rd")
	files := []driverFile{{"escaped key", good.v, bindiff.Reseal(file)}}
	reqs, want := vec.write(t, files)
	if !strings.Contains(want[0].Err, `c\n\\\rd`) {
		t.Fatalf("the refusal %q does not name the key", want[0].Err)
	}
	got, err := vec.drive(reqs)
	if err != nil {
		t.Fatal(err)
	}
	vec.report(t, files, disagreements(t, got, want))
	for _, step := range []string{`.split("\\").join("\\\\")`, `.split("\n").join("\\n")`, `.split("\r").join("\\r")`} {
		got, err := vec.replanted(t, driverPlant{old: step}).drive(reqs)
		if err == nil && len(disagreements(t, got, want)) == 0 {
			t.Errorf("a driver without %s agrees", step)
		}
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
