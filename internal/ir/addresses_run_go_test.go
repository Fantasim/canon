package ir_test

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	addressesGoSrc   = "probe_go.txt"
	addressesGoProbe = "probe"
	addressesGoFile  = "probe_test.go"
	// The checks the probe holds, pinned here so that deleting one from its source fails the test.
	addressesGoChecks = 18
)

// addressesLine is a line a probe prints for a check that holds.
var addressesLine = regexp.MustCompile(`^[a-z0-9-]+ ok$`)

// TestStableAddressesGo is DECISIONS 401 and CODEGEN.md §5.9 (Addresses) built and run in Go: in baked data `At(0)` is `Find(k)`, `Get(id)`, the first of `All()`, a copied KeyedList gives the same pointer, a resolved getter and a resolved element are `Find` on their target; a decoded holder's keyed list gives one pointer per row however it is reached; a pointer into a snapshot survives `Store.Reload` and the held snapshot still gives it.
func TestStableAddressesGo(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := cppRunBuild(t, addressesProject)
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
