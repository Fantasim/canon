package cgen_test

import (
	"fmt"
	"maps"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	cgen "github.com/fantasim/canonlang/internal/gen/c"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// mostStack is the stack an open may take before it is a finding (CODEGEN.md §8a.12 CBR-07), a reader of no collection.
const mostStack = 2400

// The functions of a C text, the names a body holds, the object's own spelling of a function's parts, and the figure an open's comment states.
var (
	cFunction   = regexp.MustCompile("(?ms)^[a-zA-Z][^\n;{}]*?\\b(\\w+)\\([^;{}]*\\) (?:\\{ (.*?) \\}$|\\{\n(.*?)^\\})")
	cName       = regexp.MustCompile("[A-Za-z_]\\w*")
	stackStated = regexp.MustCompile("it takes at most (\\d+) bytes of stack; an unoptimized build takes more\\.\n(?:///.*\n)*static inline bool (\\w+)\\(")
)

// frames are the bytes of stack each function src defines takes, its parts the compiler split off added to it (-fstack-usage).
func frames(t *testing.T, dir string, row cc.Row, src, opt string) map[string]int {
	t.Helper()
	obj := cc.Object(t, dir, row, src, opt, "-fstack-usage")
	for _, s := range row.Unexpected(cc.UndefinedSymbols(t, obj)) {
		if strings.HasPrefix(s, "mem") { // CBR-13
			t.Errorf("%s %s: %s calls %s", row.Name, opt, src, s)
		}
	}
	text, err := os.ReadFile(strings.TrimSuffix(obj, ".o") + ".su")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for line := range strings.Lines(string(text)) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) != 3 || f[2] == "dynamic" {
			t.Fatalf("%s: a frame of no bound: %q", src, line)
		}
		n, err := strconv.Atoi(f[1])
		if err != nil {
			t.Fatal(err)
		}
		name, _, _ := strings.Cut(f[0][strings.LastIndex(f[0], ":")+1:], ".")
		out[strings.TrimSuffix(name, "_"+cruntime.BinStamp)] += n + pushed(row)
	}
	return out
}

// calls are the functions of the C of the packages names, the runtime among them, and what each one's body names, a call through a pointer to a test of codes naming every one of those.
func (b *dataBuild) calls(names ...string) map[string][]string {
	files := []string{names[0] + "/canon_c.h", names[0] + "/" + binRuntime + "h", names[0] + "/" + binRuntime + "c"}
	for _, name := range names {
		files = append(files, name+"/"+name+".gen.h", name+"/"+name+".gen.c")
	}
	bodies := map[string]string{}
	var held []string
	for _, f := range files {
		for _, m := range cFunction.FindAllStringSubmatch(string(b.c[f]), -1) {
			bodies[m[1]] += m[2] + m[3]
			if strings.Contains(m[1], "_d_held_") {
				held = append(held, m[1])
			}
		}
	}
	out := map[string][]string{}
	for name, body := range bodies { //canon:unordered a map of its own keys
		for _, callee := range cName.FindAllString(body, -1) {
			if _, ok := bodies[callee]; ok && callee != name && !slices.Contains(out[name], callee) {
				out[name] = append(out[name], callee)
			}
		}
		if strings.Contains(body, "held(") {
			out[name] = append(out[name], held...)
		}
	}
	return out
}

// deepest is the most stack a call of fn takes.
func deepest(fn string, frame map[string]int, graph map[string][]string, met map[string]int) int {
	if n, ok := met[fn]; ok {
		return n
	}
	most := 0
	for _, callee := range graph[fn] {
		most = max(most, deepest(callee, frame, graph, met))
	}
	met[fn] = most + frame[fn]
	return met[fn]
}

// pushed is what a call puts on the stack that the callee's frame leaves out: clang's figures on x86 hold no return address, and on i386 no argument pushed for it, at most five in a multiple of 16 bytes.
func pushed(row cc.Row) int {
	switch {
	case !strings.Contains(row.Name, "clang"):
		return 0
	case strings.HasSuffix(row.Name, "i386"):
		return 36
	case strings.HasSuffix(row.Name, "x86-64"):
		return 8
	}
	return 0
}

// stackRow is a row the readers' stack is measured on: a tree of C there, the row and its level, the build's calls, and the frames of what every reader may call.
type stackRow struct {
	b     *dataBuild
	dir   string
	row   cc.Row
	opt   string
	graph map[string][]string
	frame map[string]int
}

// shared is r with what every reader of its build may call: the runtime, in the directory of package first, and the packages owners, whose tables they name.
func (r stackRow) shared(t *testing.T, first string, owners ...string) stackRow {
	t.Helper()
	r.frame = map[string]int{}
	r.add(t, r.frame, first+"/"+binRuntime+"c")
	for _, owner := range owners {
		r.add(t, r.frame, owner+"/"+owner+".gen.c")
	}
	return r
}

// add adds to frame the frames of src's functions on the row.
func (r stackRow) add(t *testing.T, frame map[string]int, src string) {
	t.Helper()
	unit := fmt.Sprintf("%s_%s%s.c", strings.TrimSuffix(src, ".c"), strings.ReplaceAll(r.row.Name, " ", "_"), r.opt) // rows share the tree
	writeInto(t, r.dir, map[string][]byte{unit: r.b.c[src]})
	maps.Copy(frame, frames(t, r.dir, r.row, unit, r.opt))
}

// check fails each value of p whose open takes more than its header states, or whose header states more than most.
func (r stackRow) check(t *testing.T, p *ir.Package, most int) {
	t.Helper()
	src, header := p.Name+"/"+p.Name+".gen.c", string(r.b.c[p.Name+"/"+p.Name+".gen.h"])
	frame := maps.Clone(r.frame)
	r.add(t, frame, src)
	r.checkClasses(t, p, frame)
	stated := stackStated.FindAllStringSubmatch(header, -1)
	if len(stated) != len(p.Values) {
		t.Fatalf("%s states %d figures for %d values", src, len(stated), len(p.Values))
	}
	for _, m := range stated {
		said, err := strconv.Atoi(m[1])
		if err != nil {
			t.Fatal(err)
		}
		takes := deepest(m[2], frame, r.graph, map[string]int{})
		t.Logf("%s %s: %s takes %d bytes, %d stated", r.row.Name, r.opt, m[2], takes, said)
		if takes == 0 || takes > said {
			t.Errorf("%s %s: %s takes %d bytes, %d stated", r.row.Name, r.opt, m[2], takes, said)
		}
		if said > most {
			t.Errorf("%s is stated to take %d bytes, more than %d", m[2], said, most)
		}
	}
}

// checkClasses fails each class of p whose checks, its own function and the largest of its parts, take more than the generator allots them.
func (r stackRow) checkClasses(t *testing.T, p *ir.Package, frame map[string]int) {
	t.Helper()
	allotted, err := cgen.DataFrames(p, cEmit(p))
	if err != nil {
		t.Fatal(err)
	}
	for _, class := range slices.Sorted(maps.Keys(allotted)) {
		name := p.Name + "_d_judge_" + strings.ReplaceAll(class, ".", "_")
		own, part := frame[name], 0
		for i := 1; ; i++ {
			n, ok := frame[fmt.Sprintf("%s_%d", name, i)]
			if !ok && i > 1 {
				break
			}
			part = max(part, n)
		}
		if own+part > allotted[class] {
			t.Errorf("%s %s: the checks of %s take %d bytes and %d in a part, %d allotted", r.row.Name, r.opt, class, own, part, allotted[class])
		}
	}
}

// CODEGEN.md §8a.12 CBR-07 (ADR-0031 §9.2 TestCBinStack): the figure the header states beside each value's Open is no less than what gcc -O2 on x86-64, clang -O2 there and clang -Os on a Cortex-M4 give its frames, every function it can reach counted along the deepest call, and past 2.4 KB for none of the fixtures.
func TestCBinStack(t *testing.T) {
	t.Parallel()
	b, dir := dataProject(t), dataTree(t, nil)
	names, owners := append(slices.Clone(dataNames), shapeName), []string{"own", "far"}
	graph := b.calls(slices.Concat(names, owners)...)
	for _, c := range []struct{ row, opt string }{{"hosted gcc x86-64", "-O2"}, {"hosted clang x86-64", "-O2"}, {"freestanding clang cortex-m4", "-Os"}} {
		t.Run(c.row, func(t *testing.T) {
			t.Parallel()
			r := stackRow{b: b, dir: dir, row: rowNamed(t, c.row), opt: c.opt, graph: graph}.shared(t, names[0], owners...)
			for _, name := range names {
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					r.check(t, b.pkg(t, name), mostStack)
				})
			}
		})
	}
}

// CODEGEN.md §8a.12 CBR-07, §2.11 (DECISIONS 435): the figure holds on every reference row at -O2 and at -Os for records one in another whose checks are cut into parts, a part calling the ones below, for one whose parts keep words for its notes, and for a chain of short ones: a part's own frame is counted, and a level that holds on each row.
func TestCBinStackNested(t *testing.T) {
	t.Parallel()
	b, dir := bigProject(t), t.TempDir()
	src := string(b.c[nestName+"/"+nestName+".gen.c"])
	if !strings.Contains(src, "judge_nest_N1_2(") || !strings.Contains(src, "judge_nest_N0_2(") || strings.Contains(src, "judge_nest_C1_1(") {
		t.Fatal("the checks of N0 or N1 are not cut in two, or those of C1 are cut")
	}
	writeInto(t, dir, b.c)
	graph := b.calls(nestName, "own")
	for _, row := range readerRows(t) {
		for _, opt := range []string{"-O2", "-Os"} {
			t.Run(row.Name+opt, func(t *testing.T) {
				t.Parallel()
				stackRow{b: b, dir: dir, row: row, opt: opt, graph: graph}.shared(t, nestName, "own").check(t, b.pkg(t, nestName), math.MaxInt)
			})
		}
	}
}
