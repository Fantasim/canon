package cgen_test

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// bulkLimitKB is DECISIONS 392's bound on a compile of bulk generated code: 1.5 GB.
const bulkLimitKB = 1536 * 1024

// DECISIONS 392: bulk baked values compile at clang -O3 -g in less than 1.5 GB, the peak logged.
func TestBulkCompileMemory(t *testing.T) {
	timer, err := exec.LookPath("time")
	if err != nil {
		timer = "/usr/bin/time"
	}
	ps := analyzed(t, "testdata/bulk", map[string]string{"out": t.TempDir()}, true)
	files := generate(t, subject{ps[0], cEmit(ps[0])})
	pl := ir.PlanCNames(ps[0], cEmit(ps[0]))
	for _, v := range ps[0].Values {
		if !strings.Contains(fileOf(t, files, ".gen.h"), pl.Acquire(v)) {
			t.Fatalf("value %s is not written", v.Name)
		}
	}
	dir := writeFiles(t, files, nil)
	var row cc.Row
	for _, r := range hostedC99(t) {
		if strings.Contains(r.Name, "clang") {
			row = r
		}
	}
	if row.Compiler == "" {
		t.Fatal("no clang row")
	}
	args := append([]string{"-f", "%M", row.Compiler}, append(row.Flags, "-O3", "-g", "-c", "-o", "bulk.o", "bulk.gen.c")...)
	cmd := exec.Command(timer, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	lines := strings.Fields(string(out))
	kb, err := strconv.Atoi(lines[len(lines)-1])
	if err != nil {
		t.Fatalf("no peak in %q", out)
	}
	t.Logf("clang -O3 -g peak %d KB on %d bytes of .gen.c", kb, len(fileOf(t, files, ".gen.c")))
	if kb >= bulkLimitKB {
		t.Errorf("the bulk value compiled in %d KB, over %d", kb, bulkLimitKB)
	}
}
