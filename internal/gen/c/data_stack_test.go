package cgen_test

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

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
	stackStated = regexp.MustCompile("it takes at most (\\d+) bytes of stack\\.\n(?:///.*\n)*static inline bool (\\w+)\\(")
)

// frames are the bytes of stack each function src defines takes, its parts the compiler split off added to it (-fstack-usage).
func frames(t *testing.T, dir string, row cc.Row, src, opt string) map[string]int {
	t.Helper()
	obj := cc.Object(t, dir, row, src, opt, "-fstack-usage")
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
		out[strings.TrimSuffix(name, "_"+cruntime.BinStamp)] += n
	}
	return out
}

// callees are the functions of texts and what each one's body names, a call through a pointer to a test of codes naming every one of those.
func callees(texts ...string) map[string][]string {
	bodies := map[string]string{}
	var held []string
	for _, text := range texts {
		for _, m := range cFunction.FindAllStringSubmatch(text, -1) {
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

// CODEGEN.md §8a.12 CBR-07 (ADR-0031 §9.2 TestCBinStack): the figure the header states beside each value's Open is no less than what gcc -O2 on x86-64 and clang -Os on a Cortex-M4 give its frames, every function it can reach counted along the deepest call, and past 2.4 KB for none.
func TestCBinStack(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	for _, c := range []struct{ row, opt string }{{"hosted gcc x86-64", "-O2"}, {"hosted clang x86-64", "-O2"}, {"freestanding clang cortex-m4", "-Os"}} {
		r := stackRow{dir: dataTree(t, nil), row: rowNamed(t, c.row), opt: c.opt}
		r.frame = frames(t, r.dir, r.row, dataNames[0]+"/"+binRuntime+"c", c.opt)
		for _, f := range []string{"canon_c.h", binRuntime + "h", binRuntime + "c"} {
			r.texts = append(r.texts, string(b.c[dataNames[0]+"/"+f]))
		}
		for _, owner := range []string{"own", "far"} {
			src := owner + "/" + owner + ".gen.c"
			maps.Copy(r.frame, frames(t, r.dir, r.row, src, c.opt))
			r.texts = append(r.texts, string(b.c[src]), string(b.c[owner+"/"+owner+".gen.h"]))
		}
		for _, s := range dataSubjects(t) {
			t.Run(c.row+" "+s.p.Name, func(t *testing.T) {
				t.Parallel()
				r.check(t, s.p)
			})
		}
	}
}

// stackRow is a row the readers' stack is measured on: the data fixtures' C there, the row and its level, and what every reader may call, its frames and its sources.
type stackRow struct {
	dir   string
	row   cc.Row
	opt   string
	frame map[string]int
	texts []string
}

// check checks the figures of p's header on the row.
func (r stackRow) check(t *testing.T, p *ir.Package) {
	t.Helper()
	src, header := p.Name+"/"+p.Name+".gen.c", string(dataProject(t).c[p.Name+"/"+p.Name+".gen.h"])
	frame := frames(t, r.dir, r.row, src, r.opt)
	maps.Copy(frame, r.frame)
	graph := callees(append(slices.Clone(r.texts), header, string(dataProject(t).c[src]))...)
	stated := stackStated.FindAllStringSubmatch(header, -1)
	if len(stated) != len(p.Values) {
		t.Fatalf("%s states %d figures for %d values", filepath.Base(src), len(stated), len(p.Values))
	}
	for _, m := range stated {
		said, err := strconv.Atoi(m[1])
		if err != nil {
			t.Fatal(err)
		}
		takes := deepest(m[2], frame, graph, map[string]int{})
		t.Logf("%s %s: %s takes %d bytes, %d stated", r.row.Name, r.opt, m[2], takes, said)
		if takes == 0 || takes > said || said > mostStack {
			t.Errorf("%s: %s takes %d bytes, %d stated", r.row.Name, m[2], takes, said)
		}
	}
}
