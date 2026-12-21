package cgen_test

import (
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// boundedWords are the operations CL-14 names as no getters, bounded and exempt by name: the boundary lookups, a
// map's Find, the reads that call the getters, LiveMember (DECISIONS 748 (5)) and the type helpers that search.
var boundedWords = []string{"_Find", "_FindBy", "_FromWire", "_FromCode", "_LiveMember", "_Read", "_ReadRec", "_ReadAt", "_ReadValueAt"}

var (
	fnStart    = regexp.MustCompile(`^([0-9a-f]+) <([A-Za-z0-9_.]+)>:$`)
	insn       = regexp.MustCompile(`^\s+([0-9a-f]+):\s+(\S+)\s*(\S*)`)
	relocTo    = regexp.MustCompile(`R_X86_64_(?:PLT32|PC32)\s+([A-Za-z0-9_.]+)`)
	ordinalDef = regexp.MustCompile(`static inline size_t (\S+OrdinalOfCode)\(`)
	fnDef      = regexp.MustCompile(`(?m)^\S+ (\S+)\(.*\) \{$`)
	maskAtDef  = regexp.MustCompile(`(?m)^\S+ (\S+)\([^)]*\) \{\n(?:    .*\n)*?    .*canon_c_select64`)
)

// CODEGEN.md §8a.11 CT-16: out-of-line getters hold no loop and call nothing but their object's functions and abort.
func TestGetterObjects(t *testing.T) {
	row := hostedC99(t)[0]
	objdump, err := exec.LookPath("objdump")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range bakedPackages(t) {
		t.Run(p.Name, func(t *testing.T) {
			files := genWith(t, p, ir.CHeaderStable)
			last := p.Name[strings.LastIndex(p.Name, ".")+1:]
			src := fileOf(t, files, ".gen.c")
			exempt := map[string]bool{}
			for _, m := range maskAtDef.FindAllStringSubmatch(src, -1) {
				exempt[m[1]] = true
			}
			for _, name := range searchCallers(fileOf(t, files, ".gen.h"), src) {
				exempt[name] = true
			}
			obj := cc.Object(t, writeFiles(t, files, nil), row, last+".gen.c", "-O2")
			out, err := exec.Command(objdump, "-dr", "--no-show-raw-insn", obj).Output()
			if err != nil {
				t.Fatal(err)
			}
			defined := map[string]bool{}
			for _, s := range strings.Fields(string(out)) {
				if m := regexp.MustCompile(`^<([A-Za-z0-9_.]+)>:$`).FindStringSubmatch(s); m != nil {
					defined[m[1]] = true
				}
			}
			checked := checkGetters(t, string(out), defined, exempt)
			if checked == 0 {
				t.Fatal("no getter checked")
			}
		})
	}
}

// insnAt is one instruction of a function: its address, its mnemonic, its branch target when it is one.
type insnAt struct {
	at, target uint64
	op         string
}

// checkGetters walks objdump's listing function by function and reports, in a getter, a loop (a cycle of its control
// flow: a backward branch that closes one; a backward jump of block layout is no loop) or a call to a symbol the object
// does not define but abort; it returns how many getters it checked.
func checkGetters(t *testing.T, listing string, defined, exempt map[string]bool) int {
	t.Helper()
	fn, checked := "", 0
	var body []insnAt
	flush := func() {
		if getter(fn, exempt) && loops(body) {
			t.Errorf("%s loops", fn)
		}
		body = nil
	}
	for _, line := range strings.Split(listing, "\n") {
		if m := fnStart.FindStringSubmatch(line); m != nil {
			flush()
			if fn = m[2]; getter(fn, exempt) {
				checked++
			}
			continue
		}
		if m := relocTo.FindStringSubmatch(line); m != nil && getter(fn, exempt) && len(body) > 0 && (strings.HasPrefix(body[len(body)-1].op, "call") || strings.HasPrefix(body[len(body)-1].op, "jmp")) {
			if !defined[m[1]] && m[1] != cc.TrapSymbol && !strings.HasPrefix(m[1], ".text") {
				t.Errorf("%s calls %s", fn, m[1])
			}
			continue
		}
		if m := insn.FindStringSubmatch(line); m != nil {
			target, _ := strconv.ParseUint(m[3], 16, 64)
			body = append(body, insnAt{at: parseHex(m[1]), target: target, op: m[2]})
		}
	}
	flush()
	return checked
}

// loops reports a cycle in a function's control flow: each instruction falls through to the next unless it returns,
// traps or jumps unconditionally, and a jump goes to its target inside the function.
func loops(body []insnAt) bool {
	index := map[uint64]int{}
	for i, in := range body {
		index[in.at] = i
	}
	next := func(i int) []int {
		in := body[i]
		var out []int
		if j, ok := index[in.target]; ok && strings.HasPrefix(in.op, "j") {
			out = append(out, j)
		}
		if in.op != "jmp" && in.op != "ret" && in.op != "ud2" && i+1 < len(body) {
			out = append(out, i+1)
		}
		return out
	}
	state := make([]int, len(body))
	var visit func(int) bool
	visit = func(i int) bool {
		state[i] = 1
		for _, j := range next(i) {
			if state[j] == 1 || state[j] == 0 && visit(j) {
				return true
			}
		}
		state[i] = 2
		return false
	}
	return len(body) > 0 && visit(0)
}

// searchCallers are the .gen.c functions that call a code-to-position in CL-17's search form (exempt by name, CL-14):
// an OrdinalOfCode of the header whose body loops.
func searchCallers(header, src string) []string {
	var searches []string
	for _, def := range strings.Split(header, "\n}\n") {
		if m := ordinalDef.FindStringSubmatch(def); m != nil && strings.Contains(def, "while (") {
			searches = append(searches, m[1])
		}
	}
	var out []string
	for _, def := range strings.Split(src, "\n}\n") {
		m := fnDef.FindStringSubmatch(def)
		if m != nil && slices.ContainsFunc(searches, func(s string) bool { return strings.Contains(def, s+"(") }) {
			out = append(out, m[1])
		}
	}
	return out
}

// getter reports a function CL-14 counts as a getter: a generated accessor that is no bounded operation.
func getter(fn string, exempt map[string]bool) bool {
	if fn == "" || exempt[fn] || strings.HasPrefix(fn, "canon_") || !strings.Contains(fn, "_") {
		return false
	}
	return !slices.ContainsFunc(boundedWords, func(w string) bool { return strings.Contains(fn, w) })
}

func parseHex(s string) uint64 {
	n, _ := strconv.ParseUint(s, 16, 64)
	return n
}
