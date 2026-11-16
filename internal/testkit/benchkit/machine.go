package benchkit

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// Machine is the line a bench prints first: CPU model, cores and load average (DECISIONS 261).
func Machine() string {
	model := unknownCPU
	if f, err := os.Open(cxx.CPUInfoPath); err == nil {
		defer func() { _ = f.Close() }()
		s := bufio.NewScanner(f)
		for s.Scan() {
			if k, v, ok := strings.Cut(s.Text(), cpuSep); ok && strings.TrimSpace(k) == cpuModelKey {
				model = strings.TrimSpace(v)
				break
			}
		}
	}
	load, _ := os.ReadFile(loadAvgPath)
	fields := strings.Fields(string(load))
	return fmt.Sprintf(machineFmt, model, runtime.NumCPU(), strings.Join(fields[:min(len(fields), loadFields)], fieldSep))
}
