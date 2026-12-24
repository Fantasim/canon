package cppgen_test

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	cppgen "github.com/fantasim/canonlang/internal/gen/cpp"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// bdProject is a fixture the driver tests read: its sources (a directory, or the texts by path when sources is set), the package, the values its driver opens from one file and the values it does not, each with its reason.
type bdProject struct {
	name    string
	src     string
	sources map[string]string
	edit    func(name string, s []byte) []byte
	pkg     string
	values  []string
	skip    map[string]string
	warn    bool // binwire's vectors hold no doc comments
	san     bool // also built with -fsanitize=address,undefined
	libcxx  bool // also built with clang++ and libc++
	one     bool // built with g++ alone: its shapes are those of a project built with both
}

// bdReload is why a @reload value is not driven by its file alone.
const bdReload = "@reload: no public Open, it is driven with its snapshot (TestBinDriverSnapshot)"

// bdVectors makes binwire's vectors a data emit of C++: each package of the project gets an emit cpp, `rewards` (a list, E8015) is dropped unless keepRewards, and flow, whose stored package function is E8013, gets its emit only with flow.
func bdVectors(keepRewards, flow bool) func(string, []byte) []byte {
	return func(name string, s []byte) []byte {
		text := string(s)
		switch {
		case name == "project.canon":
			return []byte(stProject)
		case !strings.HasSuffix(name, ".canon"):
			return s
		case strings.HasPrefix(name, "coded/"):
			if !keepRewards {
				text = strings.Replace(text, "let rewards: [Reward] = [{ badge: champion, extra: [founder, veteran], stream: side }, { badge: veteran }]\n", "", 1)
			}
			return []byte(text + "emit cpp { out: \"@out/cpp/coded\", namespace: \"bv::coded\", mode: data }\n")
		case strings.HasPrefix(name, "vec/"):
			return []byte(text + "emit cpp { out: \"@out/cpp/vec\", namespace: \"bv::vec\", mode: data }\n")
		case strings.HasPrefix(name, "flow/") && flow:
			return []byte(text + "emit cpp { out: \"@out/cpp/flow\", namespace: \"bv::flow\", mode: data }\n")
		}
		return s
	}
}

// bdDrop is declarations of binwire's refusal fixtures that a C++ data reader cannot take, and why: the diagnostic canon gives (TestBinDriverUndrivable checks it).
type bdDrop struct {
	names []string
	code  diag.Code
}

// bdFixDrops are the groups the fix fixture leaves out.
var bdFixDrops = []bdDrop{
	{[]string{"bonus"}, diag.E8013.Def().Code},
	{[]string{"carrier", "tag", "capped", "refkeys", "deep"}, diag.E8015.Def().Code},
	{[]string{"Multi", "multi"}, diag.E8019.Def().Code},
	{[]string{"R", "Nest", "nest"}, diag.E8017.Def().Code},
	{[]string{"NoneDisc", "nonedisc"}, diag.E8019.Def().Code},
}

// bdDecl matches the first line of a declaration, its kind and name.
var bdDecl = regexp.MustCompile(`^(record|type|variant|enum|let|export fn)\s+(\w+)`)

// bdFixEdit makes binwire's refusal fixtures a data emit of C++, each group of bdFixDrops left out but the one named keep: a block ends at its closing brace in the first column, with the doc comment above it.
func bdFixEdit(keep string) func(string, []byte) []byte {
	var drops []string
	for _, d := range bdFixDrops {
		if keep == "" || d.names[0] != keep {
			drops = append(drops, d.names...)
		}
	}
	return func(name string, s []byte) []byte {
		if name == "project.canon" {
			return []byte(stProject)
		}
		if !strings.HasPrefix(name, "fix/") {
			return nil
		}
		lines := strings.Split(string(s), "\n")
		var out, docs []string
		for i := 0; i < len(lines); i++ {
			line := lines[i]
			if strings.HasPrefix(line, "///") {
				docs = append(docs, line)
				continue
			}
			if m := bdDecl.FindStringSubmatch(line); m != nil && slices.Contains(drops, m[2]) {
				docs = nil
				for strings.HasSuffix(line, "{") && lines[i] != "}" {
					i++
				}
				continue
			}
			out, docs = append(append(out, docs...), line), nil
		}
		return []byte(strings.Join(out, "\n") + "emit cpp { out: \"@out/cpp/fix\", namespace: \"bf::fix\", mode: data }\n")
	}
}

// bdOnly keeps the sources under prefix, and the project file.
func bdOnly(prefix string) func(string, []byte) []byte {
	return func(name string, s []byte) []byte {
		if strings.HasPrefix(name, prefix) || name == "project.canon" {
			return s
		}
		return nil
	}
}

// bdProjects are the fixtures: binwire's vectors and refusal fixtures, the optional-storage fixture, the coded-ids and binread fixtures, the optstore ones, the forms no other reaches, and a list keyed by a held closed id whose rows ref it.
var bdProjects = []bdProject{
	{name: "vec", src: "../../binwire/testdata/vectors", edit: bdVectors(false, false), pkg: "vec", warn: true, san: true, libcxx: true,
		values: []string{"scalars", "opts", "drop", "statuses", "cells", "squares", "marks", "misc", "probe"}},
	{name: "vcoded", src: "../../binwire/testdata/vectors", edit: bdVectors(false, false), pkg: "coded", warn: true,
		values: []string{"badges", "streams", "awards"}},
	{name: "o", src: osSrc, pkg: "o", san: true,
		values: []string{"items", "wnone", "wdefault", "hold", "holder"}},
	{name: "fix", src: "../../binwire/testdata/fixtures", edit: bdFixEdit(""), pkg: "fix", warn: true, san: true, libcxx: true,
		values: []string{"tree", "task", "specs", "use", "slots", "badges", "awards", "shades", "grid", "holder8", "holder7", "ints", "probe", "swatches", "kouts", "kins", "nonearg", "noneother", "noneflags", "peers", "nev"}},
	{name: "forms", src: "testdata/bindriver/src", pkg: "forms", san: true,
		values: []string{"keys", "codes", "evs", "rows"}},
	{name: "dt", src: cdDir + "/src", edit: bdOnly("dt/"), pkg: "dt",
		values: []string{"styles", "holders"}},
	{name: "r", src: brSrc, pkg: "r", values: []string{"places", "gates", "tags"},
		skip: map[string]string{"zones": bdReload, "links": bdReload}},
	{name: "coded", src: osSrc + "/../coded", pkg: "n", one: true, values: []string{"items"}},
	{name: "held", src: osSrc + "/../held", pkg: "n", one: true, values: []string{"root"}},
	{name: "nested", src: osSrc + "/../nested", pkg: "n", one: true, values: []string{"items"}},
	{name: "self", src: osSrc + "/../self", pkg: "n", one: true, values: []string{"root", "ns"}},
	{name: "table", src: osSrc + "/../table", pkg: "n", one: true, values: []string{"items"}},
	{name: "uz", sources: bdUnsetSources, pkg: "uz", san: true, libcxx: true, values: []string{"zones"}},
}

// bdProjectNamed is the project called name.
func bdProjectNamed(t *testing.T, name string) bdProject {
	t.Helper()
	for _, pr := range bdProjects {
		if pr.name == name {
			return pr
		}
	}
	t.Fatalf("no project %s", name)
	return bdProject{}
}

// ADR-0028 §9.6 Decision 1, CONFORMANCE §9.2; BINARY.md §6: the generated driver, built with each compiler at C++17 with -Werror, prints for every file of every value of the fixtures (the good file, the directed hostile set, 64 mutants) the text binwire.Verdict gives in strict mode with the reader's held set, byte for byte, dump and offsets included, with no C++-only noEntry in these fixtures.
func TestBinDriverVerdicts(t *testing.T) {
	t.Parallel()
	for _, pr := range bdProjects {
		t.Run(pr.name, func(t *testing.T) {
			t.Parallel()
			b := bdProjectOf(t, pr)
			bins, dir := bdBinaries(t, pr, nil)
			files := bdFiles(t, b, pr.pkg, pr.values, bdMutants)
			accepted, refused := bdCompare(t, bdRun(t, bins, dir, files), files)
			if accepted < len(pr.values) || refused == 0 {
				t.Errorf("%d files accepted, %d refused: the set reaches no check or no dump", accepted, refused)
			}
		})
	}
}

// ADR-0028 §9.6 Decision 1: the same driver built with -fsanitize=address,undefined, no recovery, reads the good file and the directed hostile set of each value of the projects that hold a shape of their own, and agrees with binwire.Verdict.
func TestBinDriverSanitized(t *testing.T) {
	t.Parallel()
	for _, pr := range bdProjects {
		if !pr.san {
			continue
		}
		t.Run(pr.name, func(t *testing.T) {
			t.Parallel()
			b := bdProjectOf(t, pr)
			bins, dir := bdBinaries(t, pr, bdSanitize)
			files := bdFiles(t, b, pr.pkg, pr.values, 0)
			bdCompare(t, bdRun(t, bins, dir, files), files)
		})
	}
}

// bdEmitted are the values of p the emit of its C++ copy writes.
func bdEmitted(p *ir.Package) []*ir.Value {
	e := cppEmit(p)
	var out []*ir.Value
	for _, v := range p.Values {
		if len(e.Values) == 0 || slices.Contains(e.Values, v.Name) {
			out = append(out, v)
		}
	}
	return out
}

// ADR-0028 §9.6: the values the driver opens are derived from the IR: each value a project's data emit writes is driven by its file alone, or listed with the reason it is not (a @reload value, whose reason must be that it is one), and every driven or listed name is a value; o.wnone and o.wdefault, two values of one own record, are both in the driven set (that each refusal of theirs is labelled with its own value's file is TestBinDriverValueLabel's to prove, log-2026-12-15 "CPP-VALUELABEL").
func TestBinDriverValues(t *testing.T) {
	t.Parallel()
	for _, pr := range bdProjects {
		t.Run(pr.name, func(t *testing.T) {
			t.Parallel()
			p := bdPackage(t, bdProjectOf(t, pr), pr.pkg)
			seen := map[string]bool{}
			for _, v := range bdEmitted(p) {
				seen[v.Name] = true
				reason, skipped := pr.skip[v.Name]
				switch {
				case skipped && slices.Contains(pr.values, v.Name):
					t.Errorf("%s is both driven and listed as not driven", v.Name)
				case skipped && reason == bdReload && !v.Reload:
					t.Errorf("%s is listed as @reload and is not", v.Name)
				case !skipped && !slices.Contains(pr.values, v.Name):
					t.Errorf("%s.%s is neither driven nor listed with its reason", pr.pkg, v.Name)
				}
			}
			for _, name := range append(slices.Clone(pr.values), slices.Sorted(maps.Keys(pr.skip))...) {
				if !seen[name] {
					t.Errorf("%s is no value of %s", name, pr.pkg)
				}
			}
		})
	}
}

// bdUndrivable is a declaration a C++ data reader cannot take, restored in its fixture: the project's sources made so, and the diagnostic canon gives (a finding's code).
type bdUndrivable struct {
	name string
	src  string
	edit func(string, []byte) []byte
	code diag.Code
}

// ADR-0028 §9.6: each declaration the fixtures leave out is one canon refuses in a data emit, with the code the test names.
func TestBinDriverUndrivable(t *testing.T) {
	t.Parallel()
	cases := []bdUndrivable{
		{"flow.statuses", "../../binwire/testdata/vectors", bdVectors(false, true), diag.E8013.Def().Code},
		{"coded.rewards", "../../binwire/testdata/vectors", bdVectors(true, false), diag.E8015.Def().Code},
	}
	for _, d := range bdFixDrops {
		cases = append(cases, bdUndrivable{"fix." + d.names[0], "../../binwire/testdata/fixtures", bdFixEdit(d.names[0]), d.code})
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, findings, err := brAnalyzeTry(brTree(t, c.src, brData, c.edit))
			if !slices.ContainsFunc(findings, func(f string) bool { return strings.HasPrefix(f, string(c.code)+" ") }) {
				t.Errorf("findings %q (%v), want one of %s", findings, err, c.code)
			}
		})
	}
}

// bdStop is a driver run that must stop: its stdin, its mode, the exit status and the whole text on stderr.
type bdStop struct {
	name, in string
	mode     []string
	status   int
	err      string
}

// ADR-0028 §9.6 Decision 1, §10.4 B2: in `walk` mode the driver reads every field of each accepted file and prints nothing; a refused file exits 1 with its text on stderr; in any mode an unreadable file or a line with no path exits 1, and an unknown mode exits 2, each with the text errors.go names.
func TestBinDriverWalk(t *testing.T) {
	t.Parallel()
	pr := bdProjectNamed(t, "vec")
	b := bdProjectOf(t, pr)
	bins, dir := bdBinaries(t, pr, nil)
	good := bdGood(t, b, pr.pkg, pr.values)
	walkGood := bdExec(t, bins, dir, good, "walk")
	for _, cc := range slices.Sorted(maps.Keys(walkGood)) {
		if o := walkGood[cc]; o.out != "" || o.err != "" || o.status != 0 {
			t.Errorf("%s: walk of the good files: %+v", cc, o)
		}
	}
	cut := bdFile{name: "refused", value: "scalars", data: good[0].data[:len(good[0].data)-1]}
	walkRefused := bdExec(t, bins, dir, []bdFile{cut}, "walk")
	for _, cc := range slices.Sorted(maps.Keys(walkRefused)) {
		if o := walkRefused[cc]; o.out != "" || o.status != 1 || !strings.Contains(o.err, "scalars.cbin") {
			t.Errorf("%s: walk of a refused file: %+v", cc, o)
		}
	}
	missing := dir + "/no/such/file.cbin"
	stops := []bdStop{
		{"walk of an unreadable file", "scalars " + missing + "\n", []string{"walk"}, 1, missing + ": " + cppgen.DriverUnreadText + "\n"},
		{"dump of an unreadable file", "scalars " + missing + "\n", nil, 1, missing + ": " + cppgen.DriverUnreadText + "\n"},
		{"a line with no path", "scalars\n", nil, 1, "scalars: " + cppgen.DriverNoPathText + "\n"},
		{"an unknown mode", "", []string{"dump"}, 2, cppgen.DriverModeText + "dump\n"},
	}
	for _, s := range stops {
		got := bdExecText(t, bins, s.in, s.mode...)
		for _, cc := range slices.Sorted(maps.Keys(got)) {
			if o := got[cc]; o.out != "" || o.status != s.status || o.err != s.err {
				t.Errorf("%s: %s: %+v, want status %d and %q", cc, s.name, o, s.status, s.err)
			}
		}
	}
}

// bdPlanted builds the driver of pr with one compiler, the fault planted, and reports whether the plant applied.
func bdPlanted(t *testing.T, pr bdProject, mode []string, from, to string) (bins map[string]string, dir string) {
	t.Helper()
	applied := false
	plant := func(_, text string) string {
		if strings.Contains(text, from) {
			applied = true
		}
		return strings.ReplaceAll(text, from, to)
	}
	bins, dir, err := bdCompile(t, bdProjectOf(t, pr), pr, bdBuildOpts{mode: mode, plant: plant, one: true})
	if err != nil {
		t.Fatal(err)
	}
	if !applied {
		t.Fatalf("the plant %q applies nowhere", from)
	}
	return bins, dir
}

// ADR-0028 §10.4 B2: walk reads, and only reads. Built so that a getter aborts, walk dies on the first file that holds the field (a walk that read nothing would not); built so that formatting a String aborts, walk of a file holding strings goes on where the dump mode dies.
func TestBinDriverWalkReads(t *testing.T) {
	t.Parallel()
	pr := bdProjectNamed(t, "vec")
	b := bdProjectOf(t, pr)
	files := bdGood(t, b, pr.pkg, []string{"scalars"})
	bins, dir := bdPlanted(t, pr, nil, "bool GetB() const { return b_; }", "bool GetB() const { std::abort(); }")
	getterAborts := bdExec(t, bins, dir, files, "walk")
	for _, cc := range slices.Sorted(maps.Keys(getterAborts)) {
		o := getterAborts[cc]
		if o.status == 0 {
			t.Errorf("%s: walk read no field b: %+v", cc, o)
		}
	}
	bins, dir = bdPlanted(t, pr, nil, "        s += 's';", "        std::abort();")
	walkStrings := bdExec(t, bins, dir, files, "walk")
	for _, cc := range slices.Sorted(maps.Keys(walkStrings)) {
		o := walkStrings[cc]
		if o.status != 0 || o.out != "" {
			t.Errorf("%s: walk formatted a String: %+v", cc, o)
		}
	}
	dumpStrings := bdExec(t, bins, dir, files)
	for _, cc := range slices.Sorted(maps.Keys(dumpStrings)) {
		res := dumpStrings[cc]
		if res.status == 0 {
			t.Errorf("%s: the dump did not format the String the plant stops: %+v", cc, res)
		}
	}
}

// bdLookupsAbort makes every lookup of the driver's address rule abort: a table's or keyed list's Find, a coded table's Get.
var bdLookupsAbort = strings.NewReplacer("c->Find(", "(std::abort(), c)->Find(", "&c->Get(", "&(std::abort(), c)->Get(")

// ADR-0028 §10.4 B2, B7: walk does no lookup of the address rule (a Find per row would make the walk n log n). Built so that each lookup aborts, walk reads a table, a coded table and a keyed list to the end where the dump mode dies at the first lookup of each file, a Find or a Get: with both planted, the dump of the coded table's file stops at the Find plant, which comes first, so the Get plant serves the walk check alone (planting Get alone stops that file's dump).
func TestBinDriverWalkNoAddress(t *testing.T) {
	t.Parallel()
	pr := bdProjectNamed(t, "forms")
	b := bdProjectOf(t, pr)
	planted := 0
	plant := func(name, text string) string {
		if !strings.HasSuffix(name, "_driver.cpp") {
			return text
		}
		planted = strings.Count(text, "c->Find(") + strings.Count(text, "&c->Get(")
		return bdLookupsAbort.Replace(text)
	}
	bins, dir, err := bdCompile(t, b, pr, bdBuildOpts{plant: plant, one: true})
	if err != nil || planted == 0 {
		t.Fatalf("%d lookups planted: %v", planted, err)
	}
	files := bdGood(t, b, pr.pkg, []string{"keys", "codes", "evs"})
	walked := bdExec(t, bins, dir, files, "walk")
	for _, cc := range slices.Sorted(maps.Keys(walked)) {
		if o := walked[cc]; o.status != 0 || o.out != "" || o.err != "" {
			t.Errorf("%s: walk looked a row up: %+v", cc, o)
		}
	}
	for _, f := range files {
		dumped := bdExec(t, bins, dir, []bdFile{f})
		for _, cc := range slices.Sorted(maps.Keys(dumped)) {
			if dumped[cc].status == 0 {
				t.Errorf("%s: %s: the dump mode made no lookup the plant stops: %+v", cc, f.value, dumped[cc])
			}
		}
	}
}

// bdAlloc is one `alloc` line: the path, the file's size, the bytes and the calls of operator new in Open, S, the refusal's length, the calls of operator new in the walk.
type bdAlloc struct {
	path                                  string
	size, bytes, s, refusal, opens, reads int
}

// bdAllocs parses the `alloc` lines of each compiler's run of value over files, the first the warm-up.
func bdAllocs(t *testing.T, bins map[string]string, dir string, files []bdFile) map[string][]bdAlloc {
	t.Helper()
	out := map[string][]bdAlloc{}
	runs := bdExec(t, bins, dir, files, "alloc")
	for _, cc := range slices.Sorted(maps.Keys(runs)) {
		o := runs[cc]
		if o.status != 0 {
			t.Fatalf("%s: alloc: %+v", cc, o)
		}
		for _, line := range strings.Split(strings.TrimSpace(o.out), "\n") {
			var a bdAlloc
			if _, err := fmt.Sscanf(line, "%s %d %d %d %d %d %d", &a.path, &a.size, &a.bytes, &a.s, &a.refusal, &a.opens, &a.reads); err != nil {
				t.Fatalf("%s: %q: %v", cc, line, err)
			}
			out[cc] = append(out[cc], a)
		}
	}
	return out
}

// bdAllocOK is why a measured line of a good file is no bound's evidence, or nil: the bytes must be some (a dead counter reads 0), and at most size × S.
func bdAllocOK(a bdAlloc, size int) error {
	switch {
	case a.size != size || a.refusal != 0 || a.s <= 0:
		return fmt.Errorf("%+v: size %d, no refusal, S positive", a, size)
	case a.bytes <= 0 || a.opens <= 0:
		return fmt.Errorf("%+v: Open allocated nothing: the counter is dead", a)
	case a.bytes > a.size*a.s:
		return fmt.Errorf("%+v: %d bytes for %d × %d", a, a.bytes, a.size, a.s)
	}
	return nil
}

// ADR-0028 §9.5, §9.6 Decision 1, §10.4 B4: in `alloc` mode the first file is the warm-up and prints nothing; each other prints `<path> <size> <bytes> <S> <refusal length> <news in Open> <news in the walk>`, the bytes of a good file some and at most size × S; a counter that counts nothing is failed; a warm-up refused or missing stops the run.
func TestBinDriverAlloc(t *testing.T) {
	t.Parallel()
	pr := bdProjectNamed(t, "vec")
	b := bdProjectOf(t, pr)
	bins, dir := bdBinaries(t, pr, nil)
	for _, g := range bdGood(t, b, pr.pkg, pr.values) {
		lines := bdAllocs(t, bins, dir, []bdFile{g, g})
		for _, cc := range slices.Sorted(maps.Keys(lines)) {
			as := lines[cc]
			if len(as) != 1 {
				t.Fatalf("%s: %d lines, want 1 (the warm-up prints none)", cc, len(as))
			}
			if err := bdAllocOK(as[0], len(g.data)); err != nil {
				t.Errorf("%s: %s: %v", cc, g.value, err)
			}
		}
	}
	dead, deadDir := bdPlanted(t, pr, nil, "    g_bytes += n;\n", "")
	deadLines := bdAllocs(t, dead, deadDir, []bdFile{bdGood(t, b, pr.pkg, pr.values)[0], bdGood(t, b, pr.pkg, pr.values)[0]})
	for _, cc := range slices.Sorted(maps.Keys(deadLines)) {
		as := deadLines[cc]
		if bdAllocOK(as[0], len(b.bins[pr.values[0]])) == nil {
			t.Errorf("%s: a dead counter passed the bound", cc)
		}
	}
	good := bdGood(t, b, pr.pkg, pr.values)[0]
	cut := bdFile{value: good.value, data: good.data[:len(good.data)-1]}
	refusedWarmUp := bdExec(t, bins, dir, []bdFile{cut, good}, "alloc")
	for _, cc := range slices.Sorted(maps.Keys(refusedWarmUp)) {
		o := refusedWarmUp[cc]
		if o.status != 1 || o.out != "" {
			t.Errorf("%s: a refused warm-up: %+v", cc, o)
		}
	}
	missingWarmUp := bdExecText(t, bins, "scalars "+dir+"/no/such/file.cbin\n", "alloc")
	for _, cc := range slices.Sorted(maps.Keys(missingWarmUp)) {
		o := missingWarmUp[cc]
		if o.status != 1 {
			t.Errorf("%s: a missing warm-up: %+v", cc, o)
		}
	}
}

// bdNoNews are the values whose walk makes no call of operator new, and the calls of those whose getter returns by value (none is known: every getter of these fixtures returns a reference, a pointer or a scalar).
var bdNoNews = map[string][]string{
	"vec":    {"scalars", "opts", "drop", "statuses", "cells", "misc", "probe"},
	"vcoded": {"badges", "streams"},
	"forms":  {"keys", "codes", "evs", "rows"},
}

// ADR-0028 §10.4 B2, B4: walking a container of scalars, ids (a coded id by its position, so that no wire is copied, forms' longest passing every small-string buffer), bits and unions over Strings makes no call of operator new between the end of Open and the end of the walk.
func TestBinDriverNoNews(t *testing.T) {
	t.Parallel()
	for _, name := range slices.Sorted(maps.Keys(bdNoNews)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pr := bdProjectNamed(t, name)
			b := bdProjectOf(t, pr)
			bins, dir := bdBinaries(t, pr, nil)
			for _, g := range bdGood(t, b, pr.pkg, bdNoNews[name]) {
				walkNews := bdAllocs(t, bins, dir, []bdFile{g, g})
				for _, cc := range slices.Sorted(maps.Keys(walkNews)) {
					as := walkNews[cc]
					if as[0].reads != 0 || as[0].opens == 0 {
						t.Errorf("%s: %s: %d calls of operator new in the walk, %d in Open, want 0 and some", cc, g.value, as[0].reads, as[0].opens)
					}
				}
			}
		})
	}
}

// bdBitsReversed makes a reader's bits loop read the members from the last: the loops over a bit mask's codes, which push each member present (text/bin/bits_mask.txt).
var bdBitsReversed = regexp.MustCompile(`for \(std::size_t (i\d+) = 0; i\d+ < (\d+); \+\+i\d+\) \{\n(\s+)if \(\(q`)

// WIRE.md §5.3, ADR-0028 §9.6: the driver prints a bits field as its getter gives it, so a reader returning members out of code order shows: built with the mask loop reversed, opts.cbin's flags, written in code order, are dumped otherwise than binwire's.
func TestBinDriverBitsOrder(t *testing.T) {
	t.Parallel()
	pr := bdProjectNamed(t, "vec")
	b := bdProjectOf(t, pr)
	applied := false
	plant := func(name, text string) string {
		if !strings.HasSuffix(name, ".gen.cpp") {
			return text
		}
		return bdBitsReversed.ReplaceAllStringFunc(text, func(m string) string {
			applied = true
			sub := bdBitsReversed.FindStringSubmatch(m)
			return fmt.Sprintf("for (std::size_t %[1]s = %[2]s; %[1]s-- > 0;) {\n%[3]sif ((q", sub[1], sub[2], sub[3])
		})
	}
	bins, dir, err := bdCompile(t, b, pr, bdBuildOpts{plant: plant, one: true})
	if err != nil || !applied {
		t.Fatalf("plant applied %v: %v", applied, err)
	}
	files := bdGood(t, b, pr.pkg, []string{"opts"})
	reversed := bdRun(t, bins, dir, files)
	for _, cc := range slices.Sorted(maps.Keys(reversed)) {
		res := reversed[cc]
		if d, err := bindiff.Compare(res, bdWantsAt(res, files)); err != nil || len(d) == 0 {
			t.Errorf("%s: the reversed mask loop is not seen: %v", cc, err)
		}
	}
}

// bdAddr is a fault planted in an address check starting at row 1, and the project and value whose good file it is read on.
type bdAddr struct {
	name, project, value, from, to string
}

// bdAddrs plant a lookup that gives the wrong row from row 1: a table's Find, a keyed list's Find, a coded table's Get (its Find is right).
var bdAddrs = []bdAddr{
	{"table", "vec", "statuses", "c->Find(c->At(i).GetId()) != &c->At(i)", "(i >= 1 ? &c->At(0) : c->Find(c->At(i).GetId())) != &c->At(i)"},
	{"keyed", "r", "places", "c->Find(c->At(i).GetName()) != &c->At(i)", "(i >= 1 ? &c->At(0) : c->Find(c->At(i).GetName())) != &c->At(i)"},
	{"coded", "vcoded", "badges", "&c->Get(c->At(i).GetId()) != &c->At(i)", "(i >= 1 ? &c->At(0) : &c->Get(c->At(i).GetId())) != &c->At(i)"},
	{"table All", "vec", "statuses", "&all[i] != &c->At(i)", "(i >= 1 ? &all[0] : &all[i]) != &c->At(i)"},
	{"keyed All", "r", "places", "&all[i] != &c->At(i)", "(i >= 1 ? &all[0] : &all[i]) != &c->At(i)"},
}

// DECISIONS 401, ADR-0028 §9.6 Decision 1: the address rule is checked on every row and prints `ERR addr <row>`: a fault of a lookup that starts at row 1 is found at row 1, for a table's Find, a keyed list's Find and a coded table's Get, and the row All() yields at row 1 for a table and a keyed list (owed 143 (b); CODEGEN §5.9 "Addresses").
func TestBinDriverAddress(t *testing.T) {
	t.Parallel()
	for _, a := range bdAddrs {
		t.Run(a.name, func(t *testing.T) {
			t.Parallel()
			pr := bdProjectNamed(t, a.project)
			bins, dir := bdPlanted(t, pr, nil, a.from, a.to)
			files := bdGood(t, bdProjectOf(t, pr), pr.pkg, []string{a.value})
			addressed := bdRun(t, bins, dir, files)
			for _, cc := range slices.Sorted(maps.Keys(addressed)) {
				res := addressed[cc]
				if res[0].OK || res[0].Err != "addr 1" {
					t.Errorf("%s: %q, want ERR addr 1", cc, res[0].Text())
				}
			}
		})
	}
}

// bdForm is a fault planted in the driver's dump of one form, and the project whose good files must show it.
type bdForm struct {
	name, project, from, to string
}

// bdForms plant a fault per form of the dump (CONFORMANCE §9.2); a form with no text of its own in the driver is planted at the getter that holds it.
var bdForms = []bdForm{
	{"Bool", "vec", "s += v ? 'T' : 'F';", "s += v ? 'F' : 'T';"},
	{"Float", "vec", "for (std::size_t i = sizeof f; i > 0; --i) Hex(raw + i - 1, 1);", "for (std::size_t i = 0; i < sizeof f; ++i) Hex(raw + i, 1);"},
	{"Float prefix", "vec", "s += 'f';", "s += 'g';"},
	{"String", "vec", "        s += 's';", "        s += 'x';"},
	{"Duration", "vec", "+ \"ms\"", "+ \"s\""},
	{"Int", "vec", "void Int(long long v) { s += std::to_string(v); }", "void Int(long long v) { s += std::to_string(v + 1); }"},
	{"UInt", "vec", "void Num(unsigned long long v) { s += std::to_string(v); }", "void Num(unsigned long long v) { s += std::to_string(v + 1); }"},
	{"enum", "vec", "    o += '#';\n    o.Num(PosOf(v, 0));", "    o += '$';\n    o.Num(PosOf(v, 0));"},
	{"coded id", "vcoded", "o.Str(std::string(ToWire(v)));", "o.Str(std::string(\"x\"));"},
	{"optional field", "vec", "    if (!v) {\n        o += '~';\n    } else {\n        f(o, *v);", "    if (!v) {\n        o += '-';\n    } else {\n        f(o, *v);"},
	{"optional element", "vec", "            o += '?';", "            o += '!';"},
	{"list", "vec", "        o += '[';\n        for (const auto& e : v) {", "        o += '(';\n        for (const auto& e : v) {"},
	{"list of Bool", "forms", "r.GetFlags()", "std::vector<bool>{}"},
	{"map", "vec", "o += \"M[\";", "o += \"N[\";"},
	{"map entry", "vec", "            o += '=';", "            o += ':';"},
	{"map keyed by an integer", "forms", "r.GetByInt()", "canon::FlatMap<int64_t, std::string>()"},
	{"map keyed by a ref", "forms", "r.GetByRef()", "canon::FlatMap<std::string, int64_t>()"},
	{"nested table", "vec", "o += \"T[\";", "o += \"U[\";"},
	{"nested table retired", "forms", "            if (r.GetRetired()) o += '!';\n", "\n"},
	{"nested table entry", "vec", "            o += ':';", "            o += ';';"},
	{"ref", "vec", "        o += '@';", "        o += '&';"},
	{"union literal", "vec", "                o += 'L';", "                o += 'M';"},
	{"union base", "forms", "        o += 'U';", "        o += 'V';"},
	{"union over a String", "forms", "r.GetUs()", "std::string(\"zzz\")"},
	{"union over an enum", "forms", "r.GetUe()", "std::string(\"red\")"},
	{"union over a ref", "forms", "r.GetUr()", "std::string(\"ka\")"},
	{"union over a coded ref", "forms", "r.GetUc()", "std::string(\"first\")"},
	{"union over a ref keyed by an enum", "forms", "{ o += '@'; Dump(o, *", "{ o += '&'; Dump(o, *"},
	{"bits", "vec", "        o += 'B';", "        o += 'C';"},
	{"bits member", "vec", "            o += ',';", "            o += ';';"},
	{"variant", "vec", "    o += '<';", "    o += '(';"},
	{"variant end", "vec", "    o += '>';", "    o += ')';"},
	{"dependent", "r", "    o += 'D';", "    o += 'E';"},
	{"record", "vec", "    o += '{';", "    o += '[';"},
	{"stored", "vec", "    o += '|';", "    o += '/';"},
	{"lookup", "vec", "o += \"F[\";", "o += \"G[\";"},
	{"keys", "vec", "o += \"K:\\n\";", "o += \"L:\\n\";"},
	{"retired rows", "vec", "o += \"R:\";", "o += \"S:\";"},
	{"retired mark", "vec", "o += c->At(i).GetRetired() ? '1' : '0';", "o += c->At(i).GetRetired() ? '0' : '1';"},
}

// ADR-0028 §9.6 Decision 4's planted faults for the driver, as the TypeScript driver's test does: a fault in the dump of any one form makes the comparison with binwire.Verdict fail on a good file of the project that holds the form.
func TestBinDriverPlanted(t *testing.T) {
	t.Parallel()
	for _, f := range bdForms {
		t.Run(f.name, func(t *testing.T) {
			t.Parallel()
			pr := bdProjectNamed(t, f.project)
			bins, dir := bdPlanted(t, pr, nil, f.from, f.to)
			files := bdGood(t, bdProjectOf(t, pr), pr.pkg, pr.values)
			differs := false
			runs := bdRun(t, bins, dir, files)
			for _, cc := range slices.Sorted(maps.Keys(runs)) {
				res := runs[cc]
				d, err := bindiff.Compare(res, bdWantsAt(res, files))
				differs = differs || err != nil || len(d) > 0
			}
			if !differs {
				t.Errorf("the planted fault %q is seen in no good file of %s", f.name, f.project)
			}
		})
	}
}

// bdWantsAt are the files' verdicts with the paths of res.
func bdWantsAt(res []bindiff.Result, files []bdFile) []bindiff.Result {
	out := make([]bindiff.Result, len(files))
	for i, f := range files {
		out[i] = f.want
		out[i].Path = res[i].Path
	}
	return out
}

// bdEmpty are packages a driver has nothing, or nothing in a record, to dump: one with no value to open, one whose only record has no field.
var bdEmpty = []bdProject{
	{name: "e1", src: "testdata/bindriver/empty", edit: bdOnly("e1/"), pkg: "e1"},
	{name: "e2", src: "testdata/bindriver/empty", edit: bdOnly("e2/"), pkg: "e2", values: []string{"empty"}},
}

// CODEGEN.md §5.9, ADR-0028 §9.6: a driver of a package with no value to open, and of a record with no field, compiles under -Wall -Wextra -Wpedantic -Werror with each compiler, and the second reads its file.
func TestBinDriverEmpty(t *testing.T) {
	t.Parallel()
	for _, pr := range bdEmpty {
		t.Run(pr.name, func(t *testing.T) {
			t.Parallel()
			bins, dir := bdBinaries(t, pr, nil)
			if len(pr.values) == 0 {
				noValue := bdExecText(t, bins, "")
				for _, cc := range slices.Sorted(maps.Keys(noValue)) {
					o := noValue[cc]
					if o.status != 0 || o.out != "" {
						t.Errorf("%s: %+v", cc, o)
					}
				}
				return
			}
			b := bdProjectOf(t, pr)
			files := bdGood(t, b, pr.pkg, pr.values)
			bdCompare(t, bdRun(t, bins, dir, files), files)
		})
	}
}

// ADR-0028 §9.6 Decision 1, DOCTRINE §5: DriverSource refuses an emit that is no cpp emit (ErrTarget) and a cpp emit that is not a data emit (ErrMalformed), and writes the same driver, byte for byte, each time.
func TestBinDriverSource(t *testing.T) {
	t.Parallel()
	b := bdProjectOf(t, bdProjectNamed(t, "vec"))
	p := bdPackage(t, b, "vec")
	if _, err := cppgen.DriverSource(nil, nil); !errors.Is(err, cppgen.ErrTarget) {
		t.Errorf("DriverSource(nil, nil): %v, want ErrTarget", err)
	}
	baked := *cppEmit(p)
	baked.Mode = ir.ModeBaked
	if _, err := cppgen.DriverSource(p, &baked); !errors.Is(err, cppgen.ErrMalformed) {
		t.Errorf("DriverSource of a baked emit: %v, want ErrMalformed", err)
	}
	first, err := cppgen.DriverSource(p, cppEmit(p))
	if err != nil {
		t.Fatal(err)
	}
	again, err := cppgen.DriverSource(p, cppEmit(p))
	if err != nil || len(first) != 1 || len(again) != 1 || first[0].Path != again[0].Path || !bytes.Equal(first[0].Content, again[0].Content) {
		t.Errorf("two DriverSource runs differ (%v)", err)
	}
}
