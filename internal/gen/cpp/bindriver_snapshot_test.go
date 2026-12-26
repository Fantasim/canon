package cppgen_test

import (
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// bdSnapsDir holds gen/c's snapshot fixtures; realm, whose baked table some of them name, is read with each.
const bdSnapsDir = "../c/testdata/snaps"

// bdSnapProject is gen/c's snapshot fixture pkg, built by g++ alone.
func bdSnapProject(pkg string) bdProject {
	return bdProject{name: "snaps." + pkg, src: bdSnapsDir, pkg: pkg, one: true, edit: func(name string, s []byte) []byte {
		switch {
		case name == "project.canon":
			return []byte(stProject)
		case strings.HasPrefix(name, "realm/"): // brTree makes every emit a data one
			return []byte(strings.ReplaceAll(string(s), "mode: "+brData, stBaked))
		case strings.HasPrefix(name, pkg+"/"):
			return s
		}
		return nil
	}}
}

// bdSnapshot are the lines asking for the values of pr's snapshot (bindiff.Snapshot.Ask).
func bdSnapshot(t *testing.T, pr bdProject, mutants int) *bindiff.Asked {
	t.Helper()
	b := bdProjectOf(t, pr)
	p := bdPackage(t, b, pr.pkg)
	values := slices.DeleteFunc(bdEmitted(p), func(v *ir.Value) bool { return !v.Reload })
	files := make([][]byte, len(values))
	for i, v := range values {
		files[i] = b.bins[v.Name]
	}
	ref, err := bindiff.NewSnapshot(p, values, files, brHeld(b.pkgs, p, nil))
	if err != nil {
		t.Fatal(err)
	}
	asked, err := ref.Ask(t.TempDir(), mutants)
	if err != nil {
		t.Fatal(err)
	}
	return asked
}

// bdSnapshotDiffers says how each driver of bins differs from what each of asked is to be answered.
func bdSnapshotDiffers(t *testing.T, bins map[string]string, asked *bindiff.Asked) []string {
	t.Helper()
	var out []string
	for _, cc := range slices.Sorted(maps.Keys(bins)) {
		bad, err := asked.Differ(exec.Command(bins[cc]))
		if err != nil {
			t.Fatalf("%s: %v", cc, err)
		}
		out = append(out, bad...)
	}
	return out
}

// CODEGEN.md §5.11, BINARY.md §6, DECISIONS 688, 774, 788 (ADR-0031 §5.2): of the package r and of gen/c's snapshot fixtures, the C++ snapshot of files one or two of which are damaged gives the refusal of the first of them a reader refuses, their heads in the values' order and then their rows, its text whole: binwire's on that file, or, where a ref into another value of the snapshot misses its key, `noEntry` at the ref, wherever it stands and whatever other value holds its class; and the dump of the value asked for where none is, every ref resolved.
func TestBinDriverSnapshot(t *testing.T) {
	t.Parallel()
	for _, pr := range []bdProject{bdProjectNamed(t, "r"), bdSnapProject("chained"), bdSnapProject("crossed"), bdSnapProject("paths"), bdSnapProject("snaps"), bdSnapProject("solo")} {
		t.Run(pr.name, func(t *testing.T) {
			t.Parallel()
			bins, _ := bdBinaries(t, pr, nil)
			asked := bdSnapshot(t, pr, bdMutants)
			bad := bdSnapshotDiffers(t, bins, asked)
			t.Logf("%d lines, %d refused at a ref of the file asked for and %d of another, %d differ", len(asked.Requests), asked.Own, asked.Other, len(bad))
			for _, s := range bad[:min(len(bad), 12)] {
				t.Error(s)
			}
		})
	}
}

// CODEGEN.md §5.11, DECISIONS 788: the lines of TestBinDriverSnapshot tell from a right one a reader that looks up no key read as an element of a map or a list, and one that looks up no ref into the rights.
func TestBinDriverSnapshotPlanted(t *testing.T) {
	t.Parallel()
	pr := bdSnapProject("crossed")
	b, asked := bdProjectOf(t, pr), bdSnapshot(t, pr, 0)
	for _, p := range []struct{ name, from, to string }{
		{"looks up no element", "!HasKey(*heads_[0], e1)", "false"},
		{"looks up no ref into the rights", "heads_[1] != nullptr &&", "false &&"},
	} {
		t.Run(strings.ReplaceAll(p.name, " ", "_"), func(t *testing.T) {
			t.Parallel()
			planted := 0
			plant := func(name, text string) string {
				if !strings.HasSuffix(name, "crossed.gen.cpp") {
					return text
				}
				planted = strings.Count(text, p.from)
				return strings.ReplaceAll(text, p.from, p.to)
			}
			bins, _, err := bdCompile(t, b, pr, bdBuildOpts{plant: plant, one: true})
			if err != nil || planted == 0 {
				t.Fatalf("%d places planted: %v", planted, err)
			}
			bad := bdSnapshotDiffers(t, bins, asked)
			t.Logf("%d places, %d of %d lines differ", planted, len(bad), len(asked.Requests))
			if len(bad) == 0 {
				t.Errorf("no line tells a reader that %s", p.name)
			}
		})
	}
}

// bdRefuses fails each driver of bins that does not exit 1 at line c in the mode args name, or says another thing than c's on stderr or any on stdout.
func bdRefuses(t *testing.T, bins map[string]string, c bindiff.RefusedLine, args ...string) {
	t.Helper()
	for cc, o := range bdExecText(t, bins, c.Line, args...) { //canon:unordered each compiler alone
		if o != (bdOutcome{status: 1, err: c.Err}) {
			t.Errorf("%s: %v: %s: %+v, want %q", cc, args, c.Name, o, c.Err)
		}
	}
}

// ADR-0031 §5.2, ADR-0028 §9.6 Decision 1: the line of a @reload value in the other modes: `walk` prints nothing of good files, `alloc` what the load allocates; a line that lacks the file of a value of the snapshot, or names one that is not there, names no value of it or one twice, or holds a word that names none, exits 1 in every mode; no copy of a file stays behind.
func TestBinDriverSnapshotModes(t *testing.T) {
	pr := bdSnapProject("crossed")
	bins, _ := bdBinaries(t, pr, nil)
	good, temp := bdSnapshot(t, pr, 0).Requests[0], t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} { // Go on Windows reads the last two
		t.Setenv(name, temp)
	}
	line := good.Value + " " + good.Path + " " + good.With + "\n"
	for cc, o := range bdExecText(t, bins, line, "walk") { //canon:unordered each compiler alone
		if o != (bdOutcome{}) {
			t.Errorf("%s: walk: %+v", cc, o)
		}
	}
	for cc, o := range bdExecText(t, bins, line+line, "alloc") { //canon:unordered each compiler alone
		if o.status != 0 || o.err != "" || !strings.HasPrefix(o.out, good.Path+" ") {
			t.Errorf("%s: alloc: %+v", cc, o)
		}
	}
	for _, c := range good.RefusedLines(cppgen.DriverUnreadText, cppgen.DriverOtherText, cppgen.DriverNoPathText) {
		for _, mode := range [][]string{nil, {"walk"}, {"alloc"}} {
			bdRefuses(t, bins, c, mode...)
		}
	}
	if left, err := os.ReadDir(temp); err != nil || len(left) != 0 {
		t.Errorf("left behind: %v (%v)", left, err)
	}
}
