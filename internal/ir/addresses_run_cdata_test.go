package ir_test

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

const (
	addressesCDataSrc     = "probe_cdata.txt"
	addressesCDataProject = "cdata.txtar"
	addressesCDataFiles   = "gen/cabin"
	addressesCBinRuntime  = "canon_c_bin.c"
	addressesCNeighbour   = "-DNEIGHBOUR=%d"
	addressesCFailed      = " FAIL"
	// addressesCDataChecks pins the checks the probe holds; addressesCNeighbours is its lookups: At, Find and Get.
	addressesCDataChecks = 5
	addressesCNeighbours = 3
	addressesCCompilers  = 2
)

// TestCDataAddresses is DECISIONS 401 as amended and CODEGEN.md §5.9 (Addresses) for a C data emit: for one row, Find(key), At(i) and a coded table's Get(id) give one handle, across calls and after other reads; a build of the probe in which one of the three gives the neighbouring row fails.
func TestCDataAddresses(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := cppRunBuild(t, filepath.Join(addressesDir, addressesCDataProject))
	addressesCopy(t, addressesCDataSrc, filepath.Join(dir, addressesCProbe))
	want := addressesWant(t, addressesCDataSrc, addressesCDataChecks)
	compilers := map[string]bool{}
	for _, row := range cc.StandardRows(t) {
		if !strings.HasSuffix(row.Name, addressesCStd) {
			continue
		}
		compilers[row.Compiler] = true
		if got := addressesCDataRun(t, dir, row, 0); got != want {
			t.Errorf("%s got:\n%s\nwant:\n%s", row.Name, got, want)
		}
		for n := 1; n <= addressesCNeighbours; n++ {
			if got := addressesCDataRun(t, dir, row, n); !strings.Contains(got, addressesCFailed) {
				t.Errorf("%s: neighbour %d went unseen:\n%s", row.Name, n, got)
			}
		}
	}
	if len(compilers) < addressesCCompilers {
		t.Fatalf("C99 rows of %d compilers, want gcc and clang", len(compilers))
	}
}

// addressesCDataRun builds the probe with NEIGHBOUR n, the generated source and the binary runtime on row, runs it beside the data files and returns what it prints.
func addressesCDataRun(t *testing.T, dir string, row cc.Row, n int) string {
	t.Helper()
	args := []string{addressesCInc + addressesCOut, addressesCOpt, fmt.Sprintf(addressesCNeighbour, n)}
	var objs []string
	for _, src := range []string{addressesCProbe, filepath.Join(addressesCOut, addressesCGenC), filepath.Join(addressesCOut, addressesCBinRuntime)} {
		objs = append(objs, cc.Object(t, dir, row, src, args...))
	}
	bin := filepath.Join(dir, fmt.Sprintf("%s%d%s", addressesCBin, n, filepath.Base(row.Compiler)))
	if out, err := exec.Command(row.Compiler, append(objs, addressesCOutFlg, bin)...).CombinedOutput(); err != nil {
		t.Fatalf("link %s: %v\n%s", row.Name, err, out)
	}
	cmd := exec.Command(bin)
	cmd.Dir = filepath.Join(dir, filepath.FromSlash(addressesCDataFiles))
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("run %s: %v", row.Name, err)
	}
	return string(out)
}
