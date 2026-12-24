package lane

import (
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestToolEnv: a child tool takes the audit's own limits whatever the caller set, exec keeping the last value of a key,
// and asks for no more CPUs than there are.
func TestToolEnv(t *testing.T) {
	t.Setenv("GOGC", "off")
	t.Setenv("GOMAXPROCS", "1000")
	last := map[string]string{}
	for _, kv := range ToolEnv() {
		k, v, _ := strings.Cut(kv, "=")
		last[k] = v
	}
	if n := ToolProcs(); n < 1 || n > min(runtime.NumCPU(), maxToolProcs) {
		t.Errorf("%d CPUs", n)
	}
	for _, kv := range append(slices.Clone(toolLimits), procsEnv+strconv.Itoa(ToolProcs())) {
		if k, v, _ := strings.Cut(kv, "="); last[k] != v {
			t.Errorf("%s=%s, want %s", k, last[k], kv)
		}
	}
}
