package golden

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

const (
	staleRows      = "rows"
	staledepPkg    = "features.binary.staledep"
	staledepSource = "features/binary/staledep/staledep.canon"
	staleSpecs     = "  x { kind: text }\n  y { kind: sound }\n"
	staleSwapped   = "  x { kind: sound }\n  y { kind: text }\n"
)

// staleBuilt is staledep rebuilt with the kinds of its specs swapped (ADR-0028 §9.3's Gap 3): the data of its v2, the code and files of v1 being the acceptance package's.
func staleBuilt(t *testing.T) *binBuilt {
	t.Helper()
	root, err := filepath.Abs(examplesDir)
	if err != nil {
		t.Fatal(err)
	}
	proj := exampleCopy(t.TempDir())
	if err := copyProject(proj, root); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(proj, filepath.FromSlash(staledepSource))
	src, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), staleSpecs) {
		t.Fatalf("%s no longer declares its specs as the test swaps them", staledepSource)
	}
	if err := os.WriteFile(name, []byte(strings.Replace(string(src), staleSpecs, staleSwapped, 1)), filePerm); err != nil {
		t.Fatal(err)
	}
	_, read := exampleRoots(t, proj)
	p, err := build.Open(project.OS(), filepath.ToSlash(proj), build.Options{Roots: read})
	if err != nil {
		t.Fatal(err)
	}
	return buildBinary(t, p, proj, []string{staledepPkg})
}

// ADR-0028 §9.3, §9.6 Decision 6 (D-BINDEPTAG; BIN-12): the Go, C++, C and TypeScript readers built from the acceptance package's staledep (v1) read the files of its data rebuilt with the kinds of its specs swapped (v2) by the tag each row holds, never by a table baked into code: each value's dump is binwire's of the v2 file, which differs from the v1 file's dump (a reader that took the arm from a baked table would print v1's arms). It fails when a reader holds a key to branch table: the rows' arms in its dump are then the specs' old kinds'.
func TestBinaryStaleReader(t *testing.T) {
	t.Parallel()
	v1, v2 := acceptance(t), staleBuilt(t)
	read := map[ir.Target]int{}
	for _, x := range v1.readers(t) {
		if x.p.Name != staledepPkg {
			continue
		}
		for _, bad := range x.staleDifferences(t, v1, v2) {
			t.Error(bad)
		}
		read[x.target] += len(x.values(t))
	}
	for _, target := range readerTargets {
		if read[target] == 0 {
			t.Errorf("no %s reader of staledep ran", readerNames[target])
		}
	}
}

// staleDifferences says, for each value of x's package, how x's reader of v1 reads v2's file otherwise than binwire does.
func (x *binExe) staleDifferences(t *testing.T, v1, v2 *binBuilt) []string {
	t.Helper()
	var out []string
	for _, v := range x.values(t) {
		old, _ := v1.valueOf(x.p.Name, v.Name)
		swapped, ok := v2.valueOf(x.p.Name, v.Name)
		if !ok {
			t.Fatalf("v2 has no file for %s", v.Name)
		}
		want := staleWant(t, x, old, swapped)
		got, err := x.drive([]bindiff.Request{{Value: v.Name, Path: writeOne(t, swapped.file)}})
		if err != nil {
			t.Fatalf("%s: %v", x.name, err)
		}
		if !bindiff.Agree(got[0], want) {
			out = append(out, fmt.Sprintf("%s reads v2's %s as\n%s\nwant binwire's\n%s", x.name, v.Name, clip(got[0].Text()), clip(want.Text())))
		}
	}
	return out
}

// staleWant is binwire's verdict on the v2 file, read by x's reader: in the mode and with the held set of x, over v1's package and over v2's, which must agree; and not v1's file's dump.
func staleWant(t *testing.T, x *binExe, old, swapped binValue) bindiff.Result {
	t.Helper()
	want, err := bindiff.Reference(old.p, old.v, swapped.file, x.mode, x.held)
	if err != nil {
		t.Fatal(err)
	}
	other, err := bindiff.Reference(swapped.p, swapped.v, swapped.file, x.mode, x.held)
	if err != nil {
		t.Fatal(err)
	}
	was, err := bindiff.Reference(old.p, old.v, old.file, x.mode, x.held)
	if err != nil {
		t.Fatal(err)
	}
	if !want.OK || !bindiff.Agree(want, other) {
		t.Fatalf("%s: binwire reads v2's file as %s over v1's package and %s over v2's", old.v.Name, clip(want.Text()), clip(other.Text()))
	}
	if old.v.Name == staleRows && bindiff.Agree(want, was) {
		t.Fatalf("v2's rows dump as v1's: the swap changes no arm, and the test proves nothing")
	}
	return want
}

// writeOne writes file in a new directory and returns its path.
func writeOne(t *testing.T, file []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "v2.cbin")
	if err := os.WriteFile(p, file, filePerm); err != nil {
		t.Fatal(err)
	}
	return p
}
