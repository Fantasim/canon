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

// leastLevels is the least the levels of a recursive value take on the stack, a word each (CBR-07).
const leastLevels = 512 * 4

// mergedFrame is the most a function gcc makes a call of an equal one takes of its own.
const mergedFrame = 16

// levelled are the accessors CBR-07 lets hold them, by the last word of their names.
var levelled = regexp.MustCompile("^(ScratchSize|Read|ReadRec|ReadAt|ReadValueAt|Next|Find|FindBy\\w+|At|At[A-Z]\\w*|ValueAt|(Read)?\\w*Cell)$")

// The functions of a C text, the names a body holds, the object's own spelling of a function's parts, the figure an open's comment states, what of it holds a recursive value's levels, an accessor's own figure, and an accessor defined out of line with its comment.
var (
	levelsHeld  = regexp.MustCompile(`Of the stack it takes, (\d+) bytes hold the levels of a recursive value, whatever the file\.`)
	atMost      = regexp.MustCompile(`it takes at most (\d+) bytes of stack; an unoptimized build takes more\.`)
	outOfLine   = regexp.MustCompile("(?m)^[\\w ]+?\\*?(\\w+_L[0-9a-f]{16})\\([^;\n]*\\);\n((?:///.*\n)*)static inline [^\n(]*?(\\w+)\\(")
	cFunction   = regexp.MustCompile("(?ms)^[a-zA-Z][^\n;{}]*?\\b(\\w+)\\([^;{}]*\\) (?:\\{ (.*?) \\}$|\\{\n(.*?)^\\})")
	cName       = regexp.MustCompile("[A-Za-z_]\\w*")
	stackStated = regexp.MustCompile("it takes at most (\\d+) bytes of stack; an unoptimized build takes more\\.\n((?:///.*\n)*)static inline bool (\\w+_(?:Open|ScratchSize))\\(")
	fileReader  = regexp.MustCompile(`(?m)^static inline bool \w+_(?:Open|ScratchSize)\(`)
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

// calls are the functions of the C of the packages names, the runtime among them, and what each one's body names, a call through a pointer naming every function the pointer may be: a test of codes, a comparison of keys.
func (b *dataBuild) calls(names ...string) map[string][]string {
	files := []string{names[0] + "/canon_c.h", names[0] + "/" + binRuntime + "h", names[0] + "/" + binRuntime + "c"}
	for _, name := range names {
		files = append(files, name+"/"+name+".gen.h", name+"/"+name+".gen.c")
	}
	bodies := map[string]string{}
	var held, compare []string
	for _, f := range files {
		for _, m := range cFunction.FindAllStringSubmatch(string(b.c[f]), -1) {
			bodies[m[1]] += m[2] + m[3]
			if strings.Contains(m[1], "_d_held_") {
				held = append(held, m[1])
			}
			if strings.Contains(m[1], "_compare_strs") || strings.Contains(m[1], "_compare_varints") {
				compare = append(compare, m[1])
			}
		}
	}
	out := map[string][]string{}
	for name, body := range bodies { //canon:unordered a map of its own keys
		out[name] = nil
		for _, callee := range cName.FindAllString(body, -1) {
			if _, ok := bodies[callee]; ok && callee != name && !slices.Contains(out[name], callee) {
				out[name] = append(out[name], callee)
			}
		}
		if strings.Contains(body, "held(") {
			out[name] = append(out[name], held...)
		}
		if strings.Contains(body, " compare(") {
			out[name] = append(out[name], compare...)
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
	// apart is set where the fixture's values keep each class's functions out of their callers: one with no frame then fails.
	apart bool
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
	if n := len(fileReader.FindAllString(header, -1)); len(stated) != n || n < opens(t, p) {
		t.Fatalf("%s states %d figures for %d opens and sizes", src, len(stated), n)
	}
	opens := map[string]int{}
	for _, m := range stated {
		said := figure(t, m)
		opens[strings.TrimSuffix(m[3], "Open")] = said
		takes, levels := deepest(m[3], frame, r.graph, map[string]int{}), levelsIn(t, m[2])
		t.Logf("%s %s: %s takes %d bytes, %d stated, %d of levels", r.row.Name, r.opt, m[3], takes, said, levels)
		if takes == 0 || takes > said {
			t.Errorf("%s %s: %s takes %d bytes, %d stated", r.row.Name, r.opt, m[3], takes, said)
		}
		if said-levels > most {
			t.Errorf("%s is stated to take %d bytes beside its levels, more than %d", m[3], said-levels, most)
		}
	}
	r.checkAccessors(t, header, opens, frame)
}

// figure is the number a comment's match m gives.
func figure(t *testing.T, m []string) int {
	t.Helper()
	n, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// levelsIn is the bytes a comment says hold a recursive value's levels, 0 when it says none do.
func levelsIn(t *testing.T, doc string) int {
	t.Helper()
	m := levelsHeld.FindStringSubmatch(doc)
	if m == nil {
		return 0
	}
	n := figure(t, m)
	if n%leastLevels != 0 {
		t.Fatal(m[0])
	}
	return n
}

// checkAccessors fails each accessor of header that takes more than its own comment states, or, where that states nothing, than its value's open, in opens by its container (DECISIONS 787 (6)); one that does not take the levels its comment states, or states no figure beside them; and one that holds levels and CBR-07 does not list.
func (r stackRow) checkAccessors(t *testing.T, header string, opens, frame map[string]int) {
	t.Helper()
	for _, m := range outOfLine.FindAllStringSubmatch(header, -1) {
		levels, takes, own := levelsIn(t, m[2]), deepest(m[1], frame, r.graph, map[string]int{}), atMost.FindStringSubmatch(m[2])
		most := openOf(opens, m[3])
		if own != nil {
			most = figure(t, own)
		}
		merged := frame[m[1]] <= mergedFrame && !strings.Contains(r.row.Name, "clang") // gcc makes one of two equal functions a jump to the other
		if takes > most || takes < levels && !merged {
			t.Errorf("%s %s: %s takes %d bytes, %d stated, %d of them to hold levels", r.row.Name, r.opt, m[3], takes, most, levels)
		}
		if word := m[3][strings.LastIndex(m[3], "_")+1:]; levels > 0 && (own == nil || !levelled.MatchString(word)) {
			t.Errorf("%s holds levels", m[3])
		}
	}
}

// openOf is the figure in opens of the value accessor is of, whose container's name is the longest that starts it: the snapshot's for an @reload value, which it opens, and the least for a function of no value, such as an enum's.
func openOf(opens map[string]int, accessor string) int {
	base, snapshot, least := "", 0, math.MaxInt
	for _, name := range slices.Sorted(maps.Keys(opens)) {
		if strings.HasPrefix(accessor, name) {
			base = name // a longer one sorts after its own start
		}
		if strings.HasSuffix(name, "_Snapshot_") {
			snapshot = opens[name]
		}
		least = min(least, opens[name])
	}
	switch {
	case base != "":
		return opens[base]
	case snapshot != 0:
		return snapshot
	}
	return least
}

// checkClasses fails each class of p whose checks, the fill of whose view or the step over whose values, its own function and the largest of its parts, takes more than the generator allots its checks: so an accessor, which calls one of them for each class inside another as the open does, takes no more than it. A class a snapshot and a value opened alone hold has a check for each, and each is held to it.
func (r stackRow) checkClasses(t *testing.T, p *ir.Package, frame map[string]int) {
	t.Helper()
	allotted, err := cgen.DataFrames(p, cEmit(p))
	if err != nil {
		t.Fatal(err)
	}
	var inside []string
	for _, class := range slices.Sorted(maps.Keys(allotted)) {
		var of []classFrame
		for _, stem := range []string{"judge", "fill", "skip"} {
			of = append(of, classFrames(p.Name+"_d_"+stem+"_"+strings.ReplaceAll(class, ".", "_"), r.graph, frame)...)
		}
		inside = append(inside, unframed(of, r.graph, frame)...)
		for _, f := range of {
			if f.own+f.part > allotted[class] {
				t.Errorf("%s %s: %s takes %d bytes and %d in a part, %d allotted to %s", r.row.Name, r.opt, f.name, f.own, f.part, allotted[class], class)
			}
		}
	}
	if len(inside) == 0 {
		return
	}
	said := t.Logf
	if r.apart {
		said = t.Errorf
	}
	said("%s %s: not measured alone, having no frame of their own (the compiler wrote them inside their callers): %s", r.row.Name, r.opt, strings.Join(inside, " "))
}

// classFrame is the stack a function of a class takes, and the most a part of it does, 0 for one that is not cut.
type classFrame struct {
	name      string
	own, part int
}

// afterName matches what the generator puts after a name for a part of its function, or for another function when the name is taken.
var afterName = regexp.MustCompile(`^(_\d+)+$`)

// classFrames are the frames of the function called name and of each other one of its class, in name order: those of its name with a number after that none of them calls, the ones they call being their parts.
func classFrames(name string, graph map[string][]string, frame map[string]int) []classFrame {
	all := map[string]bool{name: true}
	for _, fn := range slices.Concat(slices.Collect(maps.Keys(graph)), slices.Collect(maps.Keys(frame))) {
		if number, ok := strings.CutPrefix(fn, name); ok && afterName.MatchString(number) {
			all[fn] = true
		}
	}
	parts, called := map[string]int{}, map[string]bool{}
	for fn := range all { //canon:unordered a most and a set
		for _, callee := range graph[fn] {
			if all[callee] && callee != fn {
				parts[fn], called[callee] = max(parts[fn], frame[callee]), true
			}
		}
	}
	var out []classFrame
	for _, fn := range slices.Sorted(maps.Keys(all)) {
		if !called[fn] {
			out = append(out, classFrame{fn, frame[fn], parts[fn]})
		}
	}
	return out
}

// unframed are the functions of of that graph, naming every function written, holds and frame has no figure for: measured as 0, they would pass any bound.
func unframed(of []classFrame, graph map[string][]string, frame map[string]int) []string {
	var out []string
	for _, f := range of {
		_, written := graph[f.name]
		if _, framed := frame[f.name]; written && !framed {
			out = append(out, f.name)
		}
	}
	return out
}

// CODEGEN.md §8a.12 CBR-07: a class's function written in the C with no frame is named, one that takes no byte and one never written are not.
func TestUnframed(t *testing.T) {
	of := []classFrame{{name: "inlined"}, {name: "leaf"}, {name: "unwritten"}, {name: "framed", own: 8}}
	graph := map[string][]string{"inlined": nil, "leaf": nil, "framed": nil}
	if got, want := unframed(of, graph, map[string]int{"leaf": 0, "framed": 8}), []string{"inlined"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// CODEGEN.md §8a.12 CBR-07: a class's second check is measured as its first is, each with its own parts, one the compiler wrote inside its caller included, and a part is no check of its own.
func TestClassFrames(t *testing.T) {
	graph := map[string][]string{
		"p_d_judge_p_A":   {"p_d_judge_p_A_1", "p_d_judge_p_A_2", "p_d_judge_p_B"},
		"p_d_judge_p_A_3": {"p_d_judge_p_A_1_1", "p_d_judge_p_B_1"},
		"p_d_judge_p_AB":  {"p_d_judge_p_A"},
	}
	frame := map[string]int{"p_d_judge_p_A_1": 96, "p_d_judge_p_A_2": 128, "p_d_judge_p_A_3": 240, "p_d_judge_p_A_1_1": 400,
		"p_d_judge_p_B": 56, "p_d_judge_p_B_1": 352, "p_d_judge_p_AB": 512, "p_d_judge_p_A_x": 512}
	for name, want := range map[string][]classFrame{ //canon:unordered each class alone
		"p_d_judge_p_A": {{"p_d_judge_p_A", 0, 128}, {"p_d_judge_p_A_3", 240, 400}},
		"p_d_judge_p_B": {{"p_d_judge_p_B", 56, 0}, {"p_d_judge_p_B_1", 352, 0}},
	} {
		if got := classFrames(name, graph, frame); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}

// CODEGEN.md §8a.12 CBR-07 (ADR-0031 §9.2 TestCBinStack): the figure the header states beside each value's Open is no less than what gcc -O2 on x86-64, clang -O2 there and clang -Os on a Cortex-M4 give its frames, every function it can reach counted along the deepest call, and past 2.4 KB for none of the fixtures.
func TestCBinStack(t *testing.T) {
	t.Parallel()
	b, dir := dataProject(t), dataTree(t, nil)
	names, owners := readNames, []string{"own", "far", "single"}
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

// CODEGEN.md §8a.12 CBR-07 (DECISIONS 787 (6)): the view of a record of many lists, and of one of many maps whose fill is cut into parts, is filled in no more than its checks are allotted by gcc -Os, which under a trap keeps a place for each count declared in a block of its own.
func TestCBinStackFlat(t *testing.T) {
	t.Parallel()
	b, dir := bigProject(t), t.TempDir()
	writeInto(t, dir, b.c)
	for _, name := range []string{flatName, mapsName} {
		r := stackRow{b: b, dir: dir, row: rowNamed(t, "hosted gcc x86-64"), opt: "-Os", graph: b.calls(name), apart: true}.shared(t, name)
		r.check(t, b.pkg(t, name), mostStack)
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
	for _, row := range cc.ReaderRows(t) {
		for _, opt := range []string{"-O2", "-Os"} {
			t.Run(row.Name+opt, func(t *testing.T) {
				t.Parallel()
				stackRow{b: b, dir: dir, row: row, opt: opt, graph: graph}.shared(t, nestName, "own").check(t, b.pkg(t, nestName), math.MaxInt)
			})
		}
	}
}
