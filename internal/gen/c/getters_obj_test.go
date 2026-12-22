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

// bounded are the operations CL-14 names as no getters, bounded and exempt by the exact last word of their name, its
// stamp removed: the boundary lookups, a map's Find, the reads that call the getters, LiveMember (DECISIONS 748 (5)) and
// the type helpers that search.
var bounded = regexp.MustCompile(`_(?:Find|FindBy[A-Z]\w*|FromWire|FromCode|LiveMember|Read|ReadRec|ReadAt|ReadValueAt)$`)

// stampSuffix is a stamped name's stamp (CS-04).
var stampSuffix = regexp.MustCompile(`_L[0-9a-f]{16}$`)

// localFn is a function symbol of objdump -t's table local to its object: a static helper.
var localFn = regexp.MustCompile(`(?m)^[0-9a-f]+ l\s+F \.text\S*\s+[0-9a-f]+ (\S+)$`)

var (
	fnStart       = regexp.MustCompile(`^([0-9a-f]+) <([A-Za-z0-9_.]+)>:$`)
	insn          = regexp.MustCompile(`^\s+([0-9a-f]+):\s+(\S+)\s*(\S*)`)
	relocTo       = regexp.MustCompile(`R_X86_64_(?:PLT32|PC32)\s+([A-Za-z0-9_.]+)`)
	ordinalDef    = regexp.MustCompile(`static inline size_t (\S+OrdinalOfCode(?:_L[0-9a-f]{16})?)\(`)
	fnDef         = regexp.MustCompile(`(?m)^\S+ (\S+)\(.*\) \{$`)
	toPositionDef = regexp.MustCompile(`static inline size_t (\S+_ToPosition)\([^)]*\) \{ return (\S+OrdinalOfCode)\(`)
	maskAtDef     = regexp.MustCompile(`(?m)^\S+ (\S+)\([^)]*\) \{\n(?:    .*\n)*?    .*canon_c_select64`)
)

// CODEGEN.md §8a.11 CT-16, DECISIONS 750 (1): out-of-line getters hold no cycle in their control-flow graph and call nothing but their object's functions and abort.
func TestGetterObjects(t *testing.T) {
	for _, p := range bakedPackages(t) {
		t.Run(p.Name, func(t *testing.T) {
			files := genWith(t, p, ir.CHeaderStable)
			last := p.Name[strings.LastIndex(p.Name, ".")+1:]
			getterObjectChecks(t, files, writeFiles(t, files, nil), last+".gen.c")
		})
	}
}

// getterObjectChecks are CT-16's checks of the getters of the object src compiles to in dir, files its output.
func getterObjectChecks(t *testing.T, files []ir.File, dir, src string) {
	t.Helper()
	row := hostedC99(t)[0]
	objdump, err := exec.LookPath("objdump")
	if err != nil {
		t.Fatal(err)
	}
	text := fileOf(t, files, ".gen.c")
	exempt := map[string]bool{}
	for _, m := range maskAtDef.FindAllStringSubmatch(text, -1) {
		exempt[m[1]] = true
	}
	for _, name := range searchCallers(fileOf(t, files, ".gen.h"), text) {
		exempt[name] = true
	}
	obj := cc.Object(t, dir, row, src, "-O2")
	out, err := exec.Command(objdump, "-dr", "--no-show-raw-insn", obj).Output()
	if err != nil {
		t.Fatal(err)
	}
	syms, err := exec.Command(objdump, "-t", obj).Output()
	if err != nil {
		t.Fatal(err)
	}
	static := map[string]bool{}
	for _, m := range localFn.FindAllStringSubmatch(string(syms), -1) {
		static[m[1]] = true
	}
	checked := checkGetters(t, string(out), static, exempt)
	if checked == 0 {
		t.Fatal("no getter checked")
	}
}

// insnAt is one instruction of a function: its address, its mnemonic, its branch target when it is one.
type insnAt struct {
	at, target uint64
	op         string
}

// checkGetters walks objdump's listing function by function and reports, in a getter, a loop (a cycle of its control
// flow: a backward branch that closes one; a backward jump of block layout is no loop) or a call to anything but a
// checked getter, a static helper and abort; it returns how many getters it checked.
func checkGetters(t *testing.T, listing string, static, exempt map[string]bool) int {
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
			if !allowedCall(fn, m[1], static, exempt) {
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
// an OrdinalOfCode of the header whose body loops, directly or through the header's ToPosition that returns it (a
// lookup's or a finite method's @codes parameter, CS-25).
func searchCallers(header, src string) []string {
	var searches []string
	for _, def := range strings.Split(header+"\n}\n"+src, "\n}\n") { // a copy of another package's codes is .gen.c's under header: stable (DECISIONS 759 (4))
		if m := ordinalDef.FindStringSubmatch(def); m != nil && strings.Contains(def, "while (") {
			searches = append(searches, m[1])
		}
	}
	for _, m := range toPositionDef.FindAllStringSubmatch(header, -1) {
		if slices.Contains(searches, m[2]) {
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

// allowedCall reports a call CL-14 lets getter fn make: a checked getter, a static helper, CANON_C_TRAP(); and a cursor's
// Next filling the view it yields (CS-14) with Read or ReadRec, or stepping a mask-form bits list through its At (a gap:
// CL-14 counts the Next step a getter).
func allowedCall(fn, callee string, static, exempt map[string]bool) bool {
	if getter(callee, exempt) || static[callee] || callee == cc.TrapSymbol || strings.HasPrefix(callee, ".text") {
		return true
	}
	return cursorNext.MatchString(stampSuffix.ReplaceAllString(fn, "")) && (cursorFill.MatchString(callee) || exempt[callee])
}

var (
	cursorNext = regexp.MustCompile(`_Next$`)
	cursorFill = regexp.MustCompile(`_(?:Read|ReadRec)$`)
)

// getter reports a function CL-14 counts as a getter: a generated accessor that is no bounded operation.
func getter(fn string, exempt map[string]bool) bool {
	if fn == "" || exempt[fn] || strings.HasPrefix(fn, "canon_") || !strings.Contains(fn, "_") {
		return false
	}
	return !bounded.MatchString(stampSuffix.ReplaceAllString(fn, ""))
}

func parseHex(s string) uint64 {
	n, _ := strconv.ParseUint(s, 16, 64)
	return n
}
