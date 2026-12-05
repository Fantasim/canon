package ir_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	addressesTSSrc  = "probe_ts.txt"
	addressesData   = "da/out/items.json"
	addressesTSOut  = "js"
	addressesTSMain = "probe.mjs"
	addressesTSPkg  = "package.json"
	addressesTSType = "{\"type\": \"module\"}\n"
	// The checks the probe holds, pinned here so that deleting one from its source fails the test.
	addressesTSChecks = 7
)

// TestStableAddressesTS is DECISIONS 401 and CODEGEN.md §5.9 (Addresses) compiled and run in TypeScript: for one row `find(k) === at(i) === all[i]`, in a baked table, a baked keyed list and a decoded data file, and a second lookup gives the same row.
func TestStableAddressesTS(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := cppRunBuild(t, addressesProject)
	gen := filepath.Join(dir, e2eGenRoot)
	tc := tsc.Find(t)
	want := addressesWant(t, addressesTSSrc, addressesTSChecks)
	for _, c := range tc.Compilers {
		js := filepath.Join(gen, addressesTSOut+"-"+c.Name)
		args := append([]string{c.Script, "--outDir", js}, tsc.Args(tc.Typings, "bk.ts", "ty.ts", "da.ts")...)
		runIn(t, gen, exec.Command(tc.Node, args...))
		addressesCopy(t, addressesTSSrc, filepath.Join(js, addressesTSMain))
		if err := os.WriteFile(filepath.Join(js, addressesTSPkg), []byte(addressesTSType), e2eFileMode); err != nil {
			t.Fatal(err)
		}
		run := exec.Command(tc.Node, filepath.Join(js, addressesTSMain), filepath.Join(dir, filepath.FromSlash(addressesData)))
		if got := strings.Join(refRunOutput(t, gen, "", run), "\n") + "\n"; got != want {
			t.Errorf("%s: got:\n%s\nwant:\n%s", c.Name, got, want)
		}
	}
}
