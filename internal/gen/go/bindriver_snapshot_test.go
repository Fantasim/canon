package gogen_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	gogen "github.com/fantasim/canonlang/internal/gen/go"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// The emits of gen/c's snapshot fixtures.
var (
	snapCEmit   = regexp.MustCompile(`(?m)^emit c \{ out: "@out/c/(\w+)"`)
	snapCppEmit = regexp.MustCompile(`(?m)^emit cpp .*\n`)
)

// bdSnaps makes gen/c's snapshot fixtures data emits of Go: the emit go of each package holds the values its emit c does.
func bdSnaps(name string, s []byte) []byte {
	if name == dataProjectFile {
		return []byte(dataProjectHead)
	}
	text := snapCEmit.ReplaceAllString(string(s), `emit go { out: "@out/go/$1", package: "$1"`)
	return []byte(snapCppEmit.ReplaceAllString(text, ""))
}

// bdSnapshot are the lines asking for the values of package pkg's snapshot (bindiff.Snapshot.Ask).
func bdSnapshot(t *testing.T, b *bdBuilt, pkg string) *bindiff.Asked {
	t.Helper()
	p := b.d.pkgs[pkg]
	values := bdReloaded(p)
	files := make([][]byte, len(values))
	for i, v := range values {
		files[i] = bdValue(t, b.d, pkg, v.Name).file
	}
	ref, err := bindiff.NewSnapshot(p, values, files, bdDifferential(t, b, pkg).held)
	if err != nil {
		t.Fatal(err)
	}
	asked, err := ref.Ask(t.TempDir(), bdMutants)
	if err != nil {
		t.Fatal(err)
	}
	return asked
}

// bdSnapshotDiffers says how the driver exe differs from what each of asked is to be answered.
func bdSnapshotDiffers(t *testing.T, exe string, asked *bindiff.Asked) []string {
	t.Helper()
	bad, err := asked.Differ(bdCmd(exe)())
	if err != nil {
		t.Fatal(err)
	}
	return bad
}

// CODEGEN.md §5.8, §5.11, BINARY.md §6, DECISIONS 688, 774, 788 (ADR-0031 §5.2): of every package with @reload values, gen/c's snapshot fixtures among them, the Go snapshot of files one or two of which are damaged gives the refusal of the first of them a reader refuses, their heads in the values' order and then their rows, its text whole: binwire's on that file, or, where a ref into another value of the snapshot misses its key, `noEntry` at the ref, wherever it stands and whatever other value holds its class; and the dump of the value asked for where none is, every ref resolved.
func TestBinDriverSnapshot(t *testing.T) {
	t.Parallel()
	for _, pr := range bdProjects {
		t.Run(pr.name, func(t *testing.T) {
			t.Parallel()
			b := bdBuild(t, pr)
			for _, pkg := range bdPackages(b.d) {
				if len(bdReloaded(b.d.pkgs[pkg])) == 0 {
					continue
				}
				t.Run(pkg, func(t *testing.T) {
					t.Parallel()
					asked := bdSnapshot(t, b, pkg)
					bad := bdSnapshotDiffers(t, bdExeOf(t, b, pkg), asked)
					t.Logf("%d lines, %d refused at a ref of the file asked for and %d of another, %d differ", len(asked.Requests), asked.Own, asked.Other, len(bad))
					for _, s := range bad[:min(len(bad), diffShown)] {
						t.Error(s)
					}
				})
			}
		})
	}
}

// bdCrossed is the build holding package crossed, and the lines asking for the values of its snapshot.
func bdCrossed(t *testing.T) (*bdBuilt, *bindiff.Asked) {
	t.Helper()
	for _, pr := range bdProjects {
		if pr.name == "snaps" {
			b := bdBuild(t, pr)
			return b, bdSnapshot(t, b, "crossed")
		}
	}
	t.Fatal("no project snaps")
	return nil, nil
}

// bdSnapshotPlants are readers of crossed wrong in one way each.
var bdSnapshotPlants = []struct{ name, from, to string }{
	{"looks up no ref of a class a value opened alone holds", "if ctx != nil {", "if ctx != nil && out == nil {"},
	{"gives a class it holds no snapshot", "binValues(r, v5, ctx)", "binValues(r, v5, nil)"},
	{"looks a ref up in another value's file", "ctx.rights.file.", "ctx.roads.file."},
}

// CODEGEN.md §5.8, DECISIONS 788: the lines of TestBinDriverSnapshot tell each reader of bdSnapshotPlants from a right one.
func TestBinDriverSnapshotPlanted(t *testing.T) {
	t.Parallel()
	b, asked := bdCrossed(t)
	for _, p := range bdSnapshotPlants {
		t.Run(strings.ReplaceAll(p.name, " ", "_"), func(t *testing.T) {
			t.Parallel()
			bad := bdSnapshotDiffers(t, bdPlanted(t, b, "crossed", bdReplace("go/crossed/crossed.gen.go", p.from, p.to)), asked)
			t.Logf("%d of %d lines differ", len(bad), len(asked.Requests))
			if len(bad) == 0 {
				t.Errorf("no line tells a reader that %s", p.name)
			}
		})
	}
}

// ADR-0031 §5.2, ADR-0028 §9.6 Decision 1: the line of a @reload value in the other modes: `walk` prints nothing of good files, `alloc` their status and what the load allocates; a line that lacks the file of a value of the snapshot, or names one that is not there, exits 1 in every mode; no copy of a file stays behind.
func TestBinDriverSnapshotModes(t *testing.T) {
	b, asked := bdCrossed(t)
	exe, temp := bdExeOf(t, b, "crossed"), t.TempDir()
	t.Setenv("TMPDIR", temp)
	good := asked.Requests[0]
	line := good.Value + " " + good.Path + " " + good.With + "\n"
	if o := bdExec(t, exe, line, "walk"); o != (bdOutcome{}) {
		t.Errorf("walk: %+v", o)
	}
	if o := bdExec(t, exe, line+line, "alloc"); o.status != 0 || strings.Count(o.out, "== "+good.Path+"\nOK\nalloc ") != 2 || strings.Contains(o.out, "alloc 0\n") {
		t.Errorf("alloc: %+v", o)
	}
	first, rest, _ := strings.Cut(good.With, " ")
	name, path, _ := strings.Cut(first, "=")
	for _, mode := range [][]string{nil, {"walk"}, {"alloc"}} {
		if o := bdExec(t, exe, good.Value+" "+good.Path+" "+rest+"\n", mode...); o.status != 1 || o.out != "" || o.err != ": "+gogen.DriverUnreadText+"\n" {
			t.Errorf("%v: a line without the file of %s: %+v", mode, name, o)
		}
		if o := bdExec(t, exe, strings.Replace(line, path, path+".gone", 1), mode...); o.status != 1 || o.out != "" || o.err != path+".gone: "+gogen.DriverUnreadText+"\n" {
			t.Errorf("%v: a file that is not there: %+v", mode, o)
		}
	}
	if left, err := os.ReadDir(temp); err != nil || len(left) != 0 {
		t.Errorf("left behind: %v (%v)", left, err)
	}
}
