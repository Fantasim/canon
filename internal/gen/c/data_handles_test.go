package cgen_test

import (
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/each"
)

// probesName is the fixture of the review's inputs, which has no golden; probePairs is how many pairs of 0, -1 its row a holds, bytes that read as a value of as many levels; probeLevels the levels its row deep's read as, one fewer than its row over's; probeSiblings how many trees its row wide holds side by side, more than levels.
const (
	probesName    = "probes"
	probePairs    = 1200
	probeLevels   = 512
	probeSiblings = 600
	// handlePool is how many handles of a file the driver keeps, handleRandom how many made ones each accessor is given, twice; handleParts how many processes share the values.
	handlePool, handleRandom, handleParts = 240, 500, 4
)

// probeRows are the rows of probes: numbers whose bytes read as trees of many levels, or as strings longer than the file.
func probeRows() string {
	levels := func(n int) string { return strings.Repeat("0, -1, ", n-1) + "0, 0, 0, 0" } // a tree of n levels, then one of one
	cross := func(n, below int) string {                                                  // a chain of n links, each numbered 0, whose last holds one of below links of another cycle, then a chain of one, numbered 1
		return strings.Repeat("-1, 0, ", n-1) + "1, 0, " + strings.Repeat("-1, ", below-1) + "0, 0, 1"
	}
	row := func(key, ns, more string) string {
		return fmt.Sprintf("  %s { tree: { name: \"t\", kids: [%s] }, ns: [%s], names: [\"x\", \"yy\"], pairs: { \"one\": 1, \"two\": 2 }, "+
			"piers: [{ id: 5, next: { id: 6, quay: {} } }], kinds: [text], kind: num, picks: [3], held: [{ kind: text, pick: \"h\" }], shapes: [line { n: 1 }, dot], marks: [num, \"none\"], marked: { text: 1, \"none\": 2 }, codes: [P_ONE], gaps: [none, 5], flags: [one, eight], gates: [{ kind: num, odd: 7 }], z: -2.0 }\n", key, more, ns)
	}
	kids := "{ name: \"u\", kids: [{ name: \"below\", kids: [] }] }, { name: \"w\", kids: [] }"
	return "package " + probesName + "\n\n/// The rows.\nlet rows: table Row = {\n" +
		row("a", strings.Repeat("0, -1, ", probePairs), kids) + row("deep", levels(probeLevels), "") + row("over", levels(probeLevels+1), "") +
		row("wide", "", "{ name: \"u\", kids: ["+strings.Repeat("{ name: \"\", kids: [] }, ", probeSiblings)+"] }, { name: \"w\", kids: [] }") +
		row("lone", cross(probeLevels-1, 1), "") + row("past", cross(probeLevels, 1), "") + row("half", cross(probeLevels/2, probeLevels/2), "") + row("more", cross(probeLevels/2, probeLevels/2+1), "") +
		row("bytes", "0, 1, 0, 0, -1, 0", "") + row("b", "-64, -64, 63", "") + "}\n"
}

// wrapper is one accessor a header writes: its return type, its name, the container it reads and its other parameters.
type wrapper struct {
	ret, name, container string
	params               []cParam
}

// cParam is a parameter: its type, a pointer's without its star, and its name.
type cParam struct {
	typ, name string
	pointer   bool
}

var (
	wrapperPattern = regexp.MustCompile(`(?m)^static inline (\w+) (\w+)\(const (\w+) \*v((?:, [^,()]+)*)\) \{`)
	paramPattern   = regexp.MustCompile(`, ([^,]+?) (\*?)(\w+)`)
	// takers are the driver's macros making an argument of a handle's type from a probe.
	takers = map[string]string{"canon_list": "HANDLE", "canon_map": "HANDLE", "canon_rec": "RECORD", "canon_cursor": "CURSOR"}
)

// wrappersOf are the accessors of container in header, by name.
func wrappersOf(header, container string) map[string]wrapper {
	out := map[string]wrapper{}
	for _, m := range wrapperPattern.FindAllStringSubmatch(header, -1) {
		if m[3] != container {
			continue
		}
		w := wrapper{ret: m[1], name: m[2], container: m[3]}
		for _, p := range paramPattern.FindAllStringSubmatch(m[4], -1) {
			w.params = append(w.params, cParam{p[1], p[3], p[2] != ""})
		}
		out[w.name] = w
	}
	return out
}

// takesHandle reports an accessor given a handle or a cursor; Len gives the handle's own count.
func (w wrapper) takesHandle() bool {
	return !strings.HasSuffix(w.name, "_Len") && slices.ContainsFunc(w.params, func(p cParam) bool { return takers[p.typ] != "" })
}

// local declares the argument p is given: a handle of the probe, a place to write to, the probe's index, else a small number or a short text.
func (p cParam) local() string {
	switch {
	case takers[p.typ] != "":
		return fmt.Sprintf("    %s(%s, x_%s);\n", takers[p.typ], p.typ, p.name)
	case p.pointer:
		return fmt.Sprintf("    OUT(%s, x_%s);\n", p.typ, p.name)
	case p.typ == "canon_str":
		return fmt.Sprintf("    const canon_str x_%s = canon_str_of((h->i & 1u) != 0u ? \"a\" : \"\");\n", p.name)
	case p.name == "i":
		return "    const uint32_t x_i = h->i;\n"
	}
	return fmt.Sprintf("    const %[1]s x_%[2]s = (%[1]s)(h->i %% 2u);\n", p.typ, p.name)
}

// use is w's call with its locals, and the looks at what it writes; its cursor's aside.
func (w wrapper) use() (call, looks string) {
	args := []string{"&v_" + w.container}
	for _, p := range w.params {
		mark := ""
		if p.pointer {
			mark = "&"
			if p.typ != "canon_cursor" {
				looks += fmt.Sprintf(" SEEN(x_%s);", p.name)
			}
		}
		args = append(args, mark+"x_"+p.name)
	}
	return fmt.Sprintf("%s(%s)", w.name, strings.Join(args, ", ")), looks
}

// probe is the C function making w's call of a probe and looking at what it gives; a Begin's goes on through the Next beside it.
func (w wrapper) probe(all map[string]wrapper) string {
	params := w.params
	call, looks := w.use()
	body := fmt.Sprintf("    %s got = %s;\n    SEEN(got);%s\n", w.ret, call, looks)
	base := w.name[:strings.LastIndex(w.name, "_")]
	next, _ := all[base+"_Next"].use()
	steps := fmt.Sprintf("    for (k = 0u; k < STEPS && stepped(&x_cur, %s); ++k) {", next)
	switch {
	case strings.HasSuffix(w.name, "_Begin"):
		_, looks = all[base+"_Next"].use()
		params = slices.Concat(params, all[base+"_Next"].params[1:])
		body = "    uint32_t k;\n    " + call + ";\n" + steps + looks + " }\n"
	case strings.HasSuffix(w.name, "_Next"):
		body = "    uint32_t k;\n" + steps + looks + " }\n"
	case w.partial():
		body = fmt.Sprintf("    found(%s, &x_out);\n", call)
	case w.ret == "void":
		body = fmt.Sprintf("    %s;\n   %s\n", call, looks)
	}
	var locals strings.Builder
	for _, p := range params {
		locals.WriteString(p.local())
	}
	return fmt.Sprintf("static void call_%s(const probe *h) {\n%s%s}\n", w.name, locals.String(), body)
}

// partial reports a Find.
func (w wrapper) partial() bool { return strings.HasSuffix(w.name, "_Find") }

// The driver's part of a value: its container, its open, the read of its rows, and the accessors given probes.
const (
	probedText = `static %[1]s v_%[1]s;
static bool open_%[1]s(const uint8_t *bytes, size_t len, canon_bin_error *err) { return %[1]s_Open(&v_%[1]s, bytes, len, %[2]serr); }
static void rows_%[1]s(void) {
%[3]s}
%[4]sstatic const accessor list_%[1]s[] = {
%[5]s    {NULL, false, NULL}
};
`
	probedRowText   = "    OUT(%[2]s, out);\n    %[1]s_Read(&v_%[1]s, &out);\n    SEEN(out);\n"
	probedRowsText  = "    uint32_t i;\n    for (i = 0u; i < %[1]s_Len(&v_%[1]s); ++i) {\n        OUT(%[2]s, out);\n        %[1]s_Read(&v_%[1]s, %[1]s_At(&v_%[1]s, i), &out);\n        SEEN(out);\n    }\n"
	probedEntryText = "    {\"%[1]s\", %[2]t, call_%[1]s},\n"
	probedValueText = "    {\"%[1]s\", open_%[2]s, rows_%[2]s, list_%[2]s},\n"
)

// probed is the driver's part of the value whose container has that name in header, and how many of its accessors take a handle.
func probed(header, container string) (text string, calls int) {
	all := wrappersOf(header, container)
	var fns, list strings.Builder
	for _, name := range slices.Sorted(maps.Keys(all)) {
		if w := all[name]; w.takesHandle() {
			fns.WriteString(w.probe(all))
			fmt.Fprintf(&list, probedEntryText, name, w.partial())
			calls++
		}
	}
	scratch, rows := "", ""
	if strings.Contains(header, " "+container+"_ScratchSize(") {
		scratch = "scratch, sizeof scratch, "
	}
	switch read := all[container+"_Read"]; len(read.params) {
	case 0: // rows that hold nothing
	case 1:
		rows = fmt.Sprintf(probedRowText, container, read.params[0].typ)
	default:
		rows = fmt.Sprintf(probedRowsText, container, read.params[1].typ)
	}
	return fmt.Sprintf(probedText, container, scratch, rows, fns.String(), list.String()), calls
}

// handleProgram is the program giving every accessor of every data fixture that takes a handle what it never gave, whose traps come back; and the values that have such accessors.
func handleProgram(t *testing.T) (prog, dir string, handled []string) {
	t.Helper()
	b := dataProject(t)
	names := append(slices.Clone(hostileNames), probesName)
	var includes, parts, values strings.Builder
	for _, name := range names {
		p := b.pkg(t, name)
		header, pl := string(b.c[name+"/"+name+".gen.h"]), ir.PlanCNames(p, cEmit(p))
		fmt.Fprintf(&includes, "#include \"%[1]s/%[1]s.gen.h\"\n", name)
		for _, v := range p.Values {
			text, n := probed(header, pl.Container(v))
			parts.WriteString(text)
			fmt.Fprintf(&values, probedValueText, name+"."+v.Name, pl.Container(v))
			if n > 0 {
				handled = append(handled, name+"."+v.Name)
			}
		}
	}
	parts.WriteString("static const value values[] = {\n" + values.String() + "    {NULL, NULL, NULL, NULL}\n};\n")
	review := driver(t, "data_handles_review.c")
	main := driver(t, "data_handles.c", includes.String(), handlePool, handleRandom, parts.String(), review)
	flags := slices.Concat(sanitized, []string{"-include", "trap.h", "-DCANON_C_TRAP()=data_trap()"})
	files := maps.Clone(b.c)
	maps.Copy(files, map[string][]byte{"handles.c": []byte(main), "trap.h": []byte("void data_trap(void) __attribute__((noreturn));\n")})
	sources := []string{"handles.c", dataNames[0] + "/" + binRuntime + "c", "far/far.gen.c", "own/own.gen.c"}
	for _, name := range names {
		sources = append(sources, name+"/"+name+".gen.c")
	}
	dir = t.TempDir()
	return cProgram{dir, flags, files, sources}.linked(t), dir, handled
}

// other is another file of g's value that its reader accepts: a shorter one, with one item replaced, or else one with a byte of the last quarter changed; its own when it has neither.
func other(t *testing.T, b *dataBuild, g asked) []byte {
	t.Helper()
	held := heldBy(b.pkgs, g.p)
	for _, c := range swapCuts(t, g) {
		if len(c.put) >= c.n {
			continue
		}
		if a := (asked{g.name, g.p, g.v, spliced(g.bytes, c.splice)}); refusalOf(a, held) == nil {
			return a.bytes
		}
	}
	for at := 3 * len(g.bytes) / 4; at < len(g.bytes); at++ {
		for _, a := range pokesAt(g, at) {
			if refusalOf(a, held) == nil {
				return a.bytes
			}
		}
	}
	return g.bytes
}

// DECISIONS 784 (1), CODEGEN.md §8a.9, §8a.12 CBR-04: every accessor of every data fixture that takes a canon_list, a canon_map, a canon_rec or a canon_cursor, given the handles of every other field of its file, of another value's file, those kept from before other bytes were opened in the same place, and ones with members of any value, traps or gives places inside the file, under -fsanitize=address,undefined with the bytes in an allocation of their size; a Find gives an index below the count, or false and the count, and never traps; the review's own inputs end as named.
func TestCBinHandles(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	prog, dir, handled := handleProgram(t)
	var args []string
	for _, g := range b.good(t, append(slices.Clone(hostileNames), probesName)...) {
		if !slices.Contains(handled, g.name) {
			continue
		}
		first, second := g.name+binExt, g.name+"_other"+binExt
		writeInto(t, dir, map[string][]byte{first: g.bytes, second: other(t, b, g)})
		args = append(args, g.name, filepath.Join(dir, first), filepath.Join(dir, second))
	}
	if out, err := exec.Command(prog, filepath.Join(dir, probesName+".rows"+binExt)).CombinedOutput(); err != nil || strings.Contains(string(out), "not") || strings.Contains(string(out), "gives") {
		t.Errorf("the review's inputs: %v\n%s", err, out)
	}
	each.Row(t, slices.Collect(slices.Chunk(args, 3*(len(args)/3/handleParts+1))), func(part []string) string { return part[0] }, func(t *testing.T, _ int, part []string) {
		last := part[len(part)-3:] // read first too, for its handles to be the first value's foreign ones
		out, err := exec.Command(prog, slices.Concat(last, part)...).CombinedOutput()
		if err != nil {
			t.Errorf("%v\n%s", err, out)
		}
		t.Logf("%s", out)
	})
}
