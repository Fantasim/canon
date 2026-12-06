package bingen_test

import (
	"runtime"
	"syscall"
	"testing"
	"time"

	bingen "github.com/fantasim/canonlang/internal/gen/bin"
	jsongen "github.com/fantasim/canonlang/internal/gen/json"
	"github.com/fantasim/canonlang/internal/ir"
)

const (
	costRuns  = 5
	costBound = 1.5
)

// cpu is this process's user and system CPU time.
func cpu(t *testing.T) time.Duration {
	t.Helper()
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		t.Fatal(err)
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

// timed is the CPU time of one generation of p by gen, after a collection.
func timed(t *testing.T, gen ir.Generator, p *ir.Package, e *ir.Emit) time.Duration {
	t.Helper()
	runtime.GC()
	start := cpu(t)
	if _, err := gen(p, e); err != nil {
		t.Fatal(err)
	}
	return cpu(t) - start
}

// ADR-0028 §13.6 A-D6 (a), D-BINBENCH B8: the binary emit's generation CPU is at most 1.5 times the JSON emit's for the same value, the minimum of 5 runs in process.
func TestGenerationCostBound(t *testing.T) {
	p := demo(listValue("items", rowCount))
	jsonEmit := &ir.Emit{Target: ir.TargetJSON, Out: "data/", Dir: "data", Values: []string{"items"}}
	var jsonCPU, binCPU time.Duration
	for i := range costRuns {
		j, b := timed(t, jsongen.Generate, p, jsonEmit), timed(t, bingen.Generate, p, binEmit("items"))
		if i == 0 || j < jsonCPU {
			jsonCPU = j
		}
		if i == 0 || b < binCPU {
			binCPU = b
		}
	}
	t.Logf("json %v, bin %v, ratio %.2f (bound %.1f)", jsonCPU, binCPU, float64(binCPU)/float64(jsonCPU), costBound)
	if float64(binCPU) > costBound*float64(jsonCPU) {
		t.Errorf("bin %v is past %.1f times json %v", binCPU, costBound, jsonCPU)
	}
}
