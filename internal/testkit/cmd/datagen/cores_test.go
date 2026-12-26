//go:build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The threads the timed programs are held to (DECISIONS 797): the tool, the kernel's files, the tenth past which two
// max frequencies are two kinds of cores, and what the bench says it did.
const (
	tasksetBin     = "taskset"
	tasksetCPUs    = "-c"
	selfStatus     = "/proc/self/status"
	allowedPrefix  = "Cpus_allowed_list:"
	maxFreqFmt     = "/sys/devices/system/cpu/cpu%d/cpufreq/cpuinfo_max_freq"
	cpuSep         = ","
	rangeSep       = "-"
	coreTenths     = 10
	coresHeld      = "timed programs are held to threads %s (taskset -c), those of the highest cpuinfo_max_freq, %d kHz"
	coresOneKind   = "one kind of thread (cpuinfo_max_freq within a tenth): programs run as before"
	coresNoFigure  = "no cpufreq figure for any thread this process may use: programs run as before"
	coresNoTaskset = "two kinds of threads and no taskset on PATH: programs run as before"
)

// coreChoice is how the bench starts the programs it times: held by taskset to the threads of list, or, with no
// taskset, as any program. note says which and why.
type coreChoice struct{ taskset, list, note string }

// chooseCores is DECISIONS 797: where the max frequencies (kHz, by thread) of the threads the process may run on differ
// by more than a tenth, the programs are held to the threads of the highest; a thread without a figure is left out.
func chooseCores(allowed []int, freqs map[int]int64, taskset string) coreChoice {
	var known []int64
	for _, cpu := range allowed {
		if f := freqs[cpu]; f > 0 {
			known = append(known, f)
		}
	}
	if len(known) == 0 {
		return coreChoice{note: coresNoFigure}
	}
	top := slices.Max(known)
	if least := slices.Min(known); top*coreTenths <= least*(coreTenths+1) {
		return coreChoice{note: coresOneKind}
	}
	if taskset == "" {
		return coreChoice{note: coresNoTaskset}
	}
	var fast []string
	for _, cpu := range slices.Sorted(slices.Values(allowed)) {
		if freqs[cpu] == top {
			fast = append(fast, strconv.Itoa(cpu))
		}
	}
	list := strings.Join(fast, cpuSep)
	return coreChoice{taskset: taskset, list: list, note: fmt.Sprintf(coresHeld, list, top)}
}

// held makes cmd, not started yet, run under taskset on the chosen threads; as it was when none are chosen.
func (c coreChoice) held(cmd *exec.Cmd) {
	if c.taskset == "" || cmd.Err != nil {
		return
	}
	cmd.Args = append([]string{c.taskset, tasksetCPUs, c.list, cmd.Path}, cmd.Args[1:]...)
	cmd.Path = c.taskset
}

// parseCPUList is the threads of a kernel list such as `0-3,8`; a part that is no number or range is left out.
func parseCPUList(list string) []int {
	var out []int
	for part := range strings.SplitSeq(strings.TrimSpace(list), cpuSep) {
		low, high, ranged := strings.Cut(part, rangeSep)
		if !ranged {
			high = low
		}
		from, err := strconv.Atoi(low)
		to, toErr := strconv.Atoi(high)
		if err != nil || toErr != nil {
			continue
		}
		for cpu := from; cpu <= to; cpu++ {
			out = append(out, cpu)
		}
	}
	return out
}

// hostCores is chooseCores on this machine, read once: the process's affinity, cpufreq's figures and taskset on PATH.
var hostCores = sync.OnceValue(func() coreChoice {
	var allowed []int
	status, err := os.ReadFile(selfStatus)
	if err == nil {
		for line := range strings.Lines(string(status)) {
			if list, ok := strings.CutPrefix(line, allowedPrefix); ok {
				allowed = parseCPUList(list)
			}
		}
	}
	freqs := map[int]int64{}
	for _, cpu := range allowed {
		if b, err := os.ReadFile(fmt.Sprintf(maxFreqFmt, cpu)); err == nil {
			freqs[cpu], _ = strconv.ParseInt(strings.TrimSpace(string(b)), decimal, int64Bits)
		}
	}
	taskset, err := exec.LookPath(tasksetBin)
	if err != nil {
		taskset = ""
	}
	return chooseCores(allowed, freqs, taskset)
})

// DECISIONS 797: the threads held to are those of the highest kind among the threads the process may use.
func TestChooseCores(t *testing.T) {
	const fast, slow, near = 5_160_000, 3_290_000, 5_000_000
	two := map[int]int64{0: fast, 1: slow, 2: fast, 3: slow}
	all := []int{0, 1, 2, 3}
	for _, c := range []struct {
		name    string
		allowed []int
		freqs   map[int]int64
		taskset string
		list    string
		note    string
	}{
		{"two kinds", all, two, "ts", "0,2", fmt.Sprintf(coresHeld, "0,2", fast)},
		{"one kind", all, map[int]int64{0: fast, 1: fast, 2: fast, 3: fast}, "ts", "", coresOneKind},
		{"within a tenth", []int{0, 1}, map[int]int64{0: fast, 1: near}, "ts", "", coresOneKind},
		{"a thread offline or without a figure", all, map[int]int64{1: slow, 2: fast}, "ts", "2", fmt.Sprintf(coresHeld, "2", fast)},
		{"an affinity of one kind", []int{1, 3}, two, "ts", "", coresOneKind},
		{"an affinity of one fast thread", []int{1, 2}, two, "ts", "2", fmt.Sprintf(coresHeld, "2", fast)},
		{"an affinity without a fast thread of the machine", []int{1, 4}, map[int]int64{0: fast, 1: slow, 4: near}, "ts", "4", fmt.Sprintf(coresHeld, "4", near)},
		{"no figure", all, nil, "ts", "", coresNoFigure},
		{"no affinity read", nil, two, "ts", "", coresNoFigure},
		{"no taskset", all, two, "", "", coresNoTaskset},
	} {
		got := chooseCores(c.allowed, c.freqs, c.taskset)
		if got.list != c.list || got.note != c.note || (got.taskset != "") != (c.list != "") {
			t.Errorf("%s: %+v, want list %q, note %q", c.name, got, c.list, c.note)
		}
	}
}

// The kernel's list form, and a command held or left as it is.
func TestHeld(t *testing.T) {
	if got := parseCPUList(" 0-2,8,10-11\n"); !slices.Equal(got, []int{0, 1, 2, 8, 10, 11}) {
		t.Errorf("threads %v", got)
	}
	cmd := exec.Command("/bin/true", "a")
	coreChoice{}.held(cmd)
	if !slices.Equal(cmd.Args, []string{"/bin/true", "a"}) {
		t.Errorf("unheld: %v", cmd.Args)
	}
	coreChoice{taskset: "/bin/taskset", list: "0,2"}.held(cmd)
	if want := []string{"/bin/taskset", tasksetCPUs, "0,2", "/bin/true", "a"}; cmd.Path != want[0] || !slices.Equal(cmd.Args, want) {
		t.Errorf("held: %s %v", cmd.Path, cmd.Args)
	}
}

// DECISIONS 797 on this machine: a program start makes runs on the chosen threads, where some are chosen.
func TestStartHolds(t *testing.T) {
	c := hostCores()
	t.Log(c.note)
	if c.taskset == "" {
		t.Skip("this machine holds nothing to any thread")
	}
	out := start(t, exec.Command("cat", selfStatus), "").stdout
	for line := range strings.Lines(out) {
		if list, ok := strings.CutPrefix(line, allowedPrefix); ok {
			if got, want := parseCPUList(list), parseCPUList(c.list); !slices.Equal(got, want) {
				t.Errorf("started on %v, want %v", got, want)
			}
			return
		}
	}
	t.Errorf("no %q in %s", allowedPrefix, out)
}
