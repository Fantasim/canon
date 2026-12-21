package cruntime

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The measurement of CL-11's windows (ADR-0030 §10.1, CRT): window.c's getters, the rows they are built on, and how nm and objdump print them.
const (
	windowSource = "window.c"
	windowObject = "window.o"
	optO1        = "-O1"
	m4Row        = "cortex-m4 clang -Os"
	gccO1Row     = "x86-64 gcc -O1"
	gccOsRow     = "x86-64 gcc -Os"
	totalName    = "all functions"
	getter32Of7  = "w32_7"
	getter32Of25 = "w32_25"
	getter64Of7  = "w64_7"
	getter64Of25 = "w64_25"
	sizeFlag     = "-S"
	disassemble  = "-d"
	noRawInsn    = "--no-show-raw-insn"
	nmSizeFields = 4
	bytesFmt     = "%-20s %-7s %3d B little-endian load, %3d B portable shifts"
	costFmt      = "%-20s %-7s %3d B %2d insns little-endian load, %3d B %2d insns portable shifts"
)

var (
	// windowGetters are window.c's getters: the 32-bit window at widths 7 and 25, the 8-byte one at 7, 25, 33 and 57.
	windowGetters = []string{getter32Of7, getter32Of25, getter64Of7, getter64Of25, "w64_33", "w64_57"}
	// reFunction is a function's heading in objdump -d's output; reInstruction one instruction line.
	reFunction    = regexp.MustCompile(`^[0-9a-f]+ <([^>]+)>:$`)
	reInstruction = regexp.MustCompile(`^\s+[0-9a-f]+:\s`)
)

// windowRow is one compiler and its flags, and whether objdump reads its instructions (x86-64).
type windowRow struct {
	name, compiler string
	flags          []string
	x86            bool
}

// windowRows are the rows measured: CL-11's microcontroller (Cortex-M4 at -Os, code bytes) and x86-64 (instructions) at the levels where the little-endian load changes the code or does not.
var windowRows = []windowRow{
	{m4Row, clangName, []string{thumbTarget, cortexM4, freestanding, noStdlibInc, optOs}, false},
	{"x86-64 gcc -O2", gccName, []string{optO2}, true},
	{"x86-64 clang -O2", clangName, []string{optO2}, true},
	{gccOsRow, gccName, []string{optOs}, true},
	{gccO1Row, gccName, []string{optO1}, true},
}

// cost is a function's code bytes and instructions.
type cost struct{ bytes, insns int }

// CODEGEN.md §8a.2.3 CL-11 (DECISIONS 723, 739; ADR-0030 §10.1's CRT measurement): on Cortex-M4 the 32-bit window's getter is smaller than the 8-byte window's at widths 7 and 25, which is why widths up to 25 read through it; the little-endian load is kept because it makes the code smaller, getter and object (its local helpers counted): canon_c_bits32's under gcc -O1, canon_c_bits64's on Cortex-M4. Under gcc -Os the portable object is the smaller (canon_c_bits64 outlined), so that row is logged, not a reason. Every row's costs are logged.
func TestWindowCosts(t *testing.T) {
	t.Parallel()
	costs := map[string][2]map[string]cost{}
	for _, row := range windowRows {
		le, portable := windowCost(t, row, nil), windowCost(t, row, []string{portableFlag})
		costs[row.name] = [2]map[string]cost{le, portable}
		for _, g := range append(slices.Clone(windowGetters), totalName) {
			if row.x86 {
				t.Logf(costFmt, row.name, g, le[g].bytes, le[g].insns, portable[g].bytes, portable[g].insns)
			} else {
				t.Logf(bytesFmt, row.name, g, le[g].bytes, portable[g].bytes)
			}
		}
	}
	m4 := costs[m4Row][0]
	for _, pair := range [][2]string{{getter32Of7, getter64Of7}, {getter32Of25, getter64Of25}} {
		if m4[pair[0]].bytes >= m4[pair[1]].bytes {
			t.Errorf("Cortex-M4: %s holds %d B, %s %d: the 32-bit window saves nothing", pair[0], m4[pair[0]].bytes, pair[1], m4[pair[1]].bytes)
		}
	}
	for _, c := range []struct{ row, getter string }{{gccO1Row, getter32Of7}, {m4Row, getter64Of25}} {
		for _, name := range []string{c.getter, totalName} {
			if le, portable := costs[c.row][0][name].bytes, costs[c.row][1][name].bytes; le >= portable {
				t.Errorf("%s: %s holds %d B with the little-endian load, %d B without: the load no longer makes it smaller", c.row, name, le, portable)
			}
		}
	}
}

// windowCost builds window.c on row with extra and returns each function's bytes (nm -S, local helpers such as gcc -Os's outlined canon_c_bits64.constprop.0 included) and, on x86-64, its instructions, with their sum under totalName.
func windowCost(t *testing.T, row windowRow, extra []string) map[string]cost {
	t.Helper()
	path := tool(t, row.compiler)
	targetRow(t, path, row.flags)
	dir := scratch(t, Header, windowSource)
	args := append(append(append(slices.Clone(row.flags), std99, noProtector), cStrict()...), extra...)
	mustCC(t, dir, path, append(args, compileOnly, outFlag, windowObject, windowSource)...)
	out := map[string]cost{}
	for _, line := range strings.Split(output(t, dir, nmName, sizeFlag, windowObject), newline) {
		if f := strings.Fields(line); len(f) == nmSizeFields {
			n, err := strconv.ParseUint(f[1], hexBase, sizeBits)
			if err == nil {
				out[f[3]] = cost{bytes: int(n)}
			}
		}
	}
	if row.x86 {
		countInstructions(output(t, dir, objdumpName, disassemble, noRawInsn, windowObject), out)
	}
	if len(out) < len(windowGetters) {
		t.Fatalf("%s: nm -S lists %d functions of %d", row.name, len(out), len(windowGetters))
	}
	var total cost
	for _, c := range out { //canon:unordered a sum
		total.bytes += c.bytes
		total.insns += c.insns
	}
	out[totalName] = total
	return out
}

// countInstructions adds to costs each function's instruction count from objdump -d's output.
func countInstructions(dump string, costs map[string]cost) {
	fn := ""
	for _, line := range strings.Split(dump, newline) {
		if m := reFunction.FindStringSubmatch(line); m != nil {
			fn = m[1]
			continue
		}
		if c, ok := costs[fn]; ok && reInstruction.MatchString(line) {
			c.insns++
			costs[fn] = c
		}
	}
}
