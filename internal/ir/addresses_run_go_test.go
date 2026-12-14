package ir_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
)

const (
	addressesGoSrc   = "probe_go.txt"
	addressesGoProbe = "probe"
	addressesGoFile  = "probe_test.go"
	// The checks the probe holds, pinned here so that deleting one from its source fails the test.
	addressesGoChecks = 18
	// The reloadable value's source: the changed file the probe reloads is built from it with the first quantity 9.
	addressesDA      = "da/da.canon"
	addressesQty1    = "qty: 1"
	addressesQty9    = "qty: 9"
	addressesItems   = "da/out/items.cbin"
	addressesChanged = "da/out/items-changed.cbin"
)

// addressesLine is a line a probe prints for a check that holds.
var addressesLine = regexp.MustCompile(`^[a-z0-9-]+ ok$`)

// addressesChangedBin is items.cbin of the project built again with the first quantity 9: the file a reload swaps in.
func addressesChangedBin(t *testing.T) []byte {
	t.Helper()
	dir := writeCase(t, addressesProject)
	src := filepath.Join(dir, filepath.FromSlash(addressesDA))
	text, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(text), addressesQty1, addressesQty9, 1)
	if changed == string(text) {
		t.Fatalf("%s holds no %q", addressesDA, addressesQty1)
	}
	if err := os.WriteFile(src, []byte(changed), e2eFileMode); err != nil {
		t.Fatal(err)
	}
	p, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Build(context.Background(), build.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.Errors > 0 {
		t.Fatalf("build findings:\n%s", renderFindings(t, res.Findings))
	}
	file, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(addressesItems)))
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// TestStableAddressesGo is DECISIONS 401 and CODEGEN.md §5.9 (Addresses) built and run in Go: in baked data `At(0)` is `Find(k)`, `Get(id)`, the first of `All()`, a copied KeyedList gives the same pointer, a resolved getter and a resolved element are `Find` on their target; a decoded holder's keyed list gives one pointer per row however it is reached; a pointer into a snapshot survives `Store.Reload` and the held snapshot still gives it.
func TestStableAddressesGo(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := cppRunBuild(t, addressesProject)
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(addressesChanged)), addressesChangedBin(t), e2eFileMode); err != nil {
		t.Fatal(err)
	}
	gen := filepath.Join(dir, e2eGenRoot)
	writeGoMod(t, gen, e2eGoModule)
	addressesCopy(t, addressesGoSrc, filepath.Join(gen, addressesGoProbe, addressesGoFile))
	runIn(t, gen, exec.Command(goRunBinary, goRunVet, goRunAll))
	var got strings.Builder
	for _, line := range refRunOutput(t, gen, "", exec.Command(goRunBinary, goRunTest, goRunNoCache, addressesVerbose, goRunAll)) {
		if addressesLine.MatchString(line) {
			got.WriteString(line + "\n")
		}
	}
	if want := addressesWant(t, addressesGoSrc, addressesGoChecks); got.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", got.String(), want)
	}
}
