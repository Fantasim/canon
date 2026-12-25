package cgen_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// treeWords are the words of scratch a snaps.Tree of a row takes for itself and each one below (CBR-08), mostTrees how many may be one below another, each in a list, which is a level too (BINARY.md §7).
const treeWords, mostTrees = 3, binwire.MaxDepth / 2

// scratched is what one snapshot needs: the bytes, and the file refused with one word less, -1 for none.
type scratched struct{ need, file int }

// scratch is what the program says each of asks needs, having checked it (testdata/drivers/data_snapshot_scratch.c.txt).
func scratch(t *testing.T, asks []opening) []scratched {
	t.Helper()
	var in bytes.Buffer
	for _, r := range requests(t, asks) {
		in.WriteString(r.Value + " " + r.Path + "\n")
	}
	cmd := exec.Command(snapshotProgram(t), "short")
	cmd.Stdin = &in
	text, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	var out []scratched
	for l := range strings.Lines(string(text)) {
		got := scratched{file: -1}
		if n, err := fmt.Sscan(l, &got.need, &got.file); n == 0 {
			t.Fatalf("%q: %v", l, err)
		}
		out = append(out, got)
	}
	if len(out) != len(asks) {
		t.Fatalf("%d lines of %d snapshots", len(out), len(asks))
	}
	return out
}

// marked is the change giving the empty map at path n entries, their keys the numbers from 0, then as many zeros.
func marked(path string, n int) change {
	put := []byte{byte(n)}
	for i := range n {
		put = binary.AppendVarint(put, int64(i))
	}
	return change{path, 0, append(put, make([]byte, n)...)}
}

// kidsBelow is the change giving the tree at path levels levels of trees below it, each the only one of the one above.
func kidsBelow(path string, levels int) change {
	return change{path + ".kids", 0, []byte(strings.Repeat("\x01\x00", levels) + "\x00" + strings.Repeat("\x00\x00", levels))}
}

// CODEGEN.md §8a.12 CBR-08, CBR-14 (ADR-0031 §3.14): a snapshot's scratch size is the largest need of its values, each made the largest in turn: a tree's levels, a map's keys in two others; the open takes exactly it and is refused `scratch` with a word less, naming the first value that needs it; what a refused file needed up to its fault counts; a snapshot that needs none opens with a NULL scratch, and one whose values take none has no scratch.
func TestCBinSnapshotScratch(t *testing.T) {
	t.Parallel()
	b := snapsProject(t)
	good := b.opening(t, snapsName)
	sized := func(levels, places, start int) opening {
		return good.changed(t, "levels", treesFile, kidsBelow("trees[1]", levels-1)).changed(t, "places", placesFile, marked("places[0].marks", places)).changed(t, "start", startFile, marked("start.marks", start))
	}
	bare := snapsEdited(t, "solo/solo.canon", [2]string{"{ \"b\": 1, \"a\": 2 }", "{}"}, [2]string{"{ \"c\": 3 }", "{}"}).opening(t, soloName)
	const level = treeWords * wordBytes
	cases := []struct {
		opening
		want scratched
	}{
		{sized(41, 10, 10), scratched{41 * level, treesFile}},
		{sized(10, 70, 50), scratched{70 * wordBytes, placesFile}},
		{sized(10, 50, 70), scratched{70 * wordBytes, startFile}},
		{sized(10, 30, 30), scratched{10 * level, treesFile}},
		{sized(9, 30, 30), scratched{30 * wordBytes, placesFile}},
		{sized(mostTrees, 100, 100), scratched{mostTrees * level, treesFile}},
		{sized(41, 10, 10).changed(t, "a fault in the places", placesFile, change{"places[0].spot.x", 0, binary.AppendVarint(nil, 100)}), scratched{41 * level, treesFile}},
		{sized(41, 10, 10).with("a bad head", startFile, nil), scratched{0, -1}},
		{b.opening(t, soloName), scratched{2 * wordBytes, 0}},
		{bare, scratched{0, -1}},
	}
	asks := make([]opening, len(cases))
	for i, c := range cases {
		asks[i] = c.opening
	}
	for i, got := range scratch(t, asks) {
		if got != cases[i].want {
			t.Errorf("snapshot %d, %s: needs %+v, want %+v", i, cases[i].name, got, cases[i].want)
		}
	}
	for i, r := range b.opened(t, asks) {
		if faulty := i == 6 || i == 7; r.OK == faulty {
			t.Errorf("snapshot %d, %s: %s", i, cases[i].name, r.Err)
		}
	}
	if header := string(b.c["paths/paths.gen.h"]); strings.Contains(header, "scratch") || strings.Contains(header, "ScratchSize") {
		t.Error("paths, whose values take no scratch, has one")
	}
}

// snapsReader links the driver source text with the reader of snaps, by the first hosted row with flags, and gives the program and its directory.
func snapsReader(t *testing.T, main string, flags []string, more map[string][]byte) (prog, dir string) {
	t.Helper()
	files := maps.Clone(snapsProject(t).c)
	maps.Copy(files, more)
	files["main.c"] = []byte(main)
	dir = t.TempDir()
	sources := []string{"main.c", snapsName + "/" + snapsName + ".gen.c", snapsName + "/" + binRuntime + "c", realmName + "/" + realmName + ".gen.c"}
	return cProgram{dir, flags, files, sources}.linked(t), dir
}

// given are the statements giving a snaps_SnapshotBytes in its files, file and size the C of file i's bytes and length.
func given(t *testing.T, p *ir.Package, file, size string) string {
	t.Helper()
	pl := ir.PlanCNames(p, cEmit(p))
	var b strings.Builder
	for i, v := range reloaded(t, p) {
		fmt.Fprintf(&b, "    in.%s = "+file+";\n    in.%s = "+size+";\n", pl.SnapshotMember(v), i, pl.SnapshotLen(v), i)
	}
	return b.String()
}

// CODEGEN.md §8a.12 CBR-03, CBR-06, CBR-14 (ADR-0031 §3.14): a snapshot opened over new bytes in a place of its own, and one refused there, leave one that threads read meanwhile as it was, since nothing is shared between them; its place opened again reads the new bytes once the old ones are freed; under -fsanitize=thread.
func TestCBinSnapshotAgain(t *testing.T) {
	t.Parallel()
	good := snapsProject(t).opening(t, snapsName)
	fresh := snapsEdited(t, "snaps/snaps.canon", [2]string{"by: {}, n: 3 }", "by: {}, n: 33 }"}, [2]string{"miles: [5, -3, 5]", "miles: [-3, 5]"}).opening(t, snapsName)
	main := driver(t, "data_snapshot_again.c", len(good.files), given(t, good.p, "s->b[%d]", "s->n[%d]"))
	prog, dir := snapsReader(t, main, []string{"-g", "-O1", "-fsanitize=thread", "-pthread"}, nil)
	var args []string
	for k, o := range []opening{good, fresh} {
		for i, file := range o.files {
			name := fmt.Sprintf("%d_%d%s", k, i, binExt)
			writeInto(t, dir, map[string][]byte{name: file})
			args = append(args, filepath.Join(dir, name))
		}
	}
	if out, err := exec.Command(prog, args...).CombinedOutput(); err != nil || string(out) != "4 threads\n" {
		t.Errorf("%v\n%s", err, out)
	}
}

// snapshotShim is the open of one value of a snapshot, as data_handles.c opens one: the others' files are the good ones.
const snapshotShim = `static bool %[1]s_Open(%[1]s *v, const uint8_t *bytes, size_t len, canon_bin_error *err) {
    snaps_Snapshot s;
    snaps_SnapshotBytes in;
%[2]s    in.%[3]s = bytes;
    in.%[4]s = len;
    if (!snaps_Snapshot_Open(&s, &in, scratch, sizeof scratch, err)) return false;
    *v = *%[5]s(&s);
    return true;
}
`

// shorter is a file for the place of o's file i with one item replaced by a shorter one, which the snapshot opens.
func (b *dataBuild) shorter(t *testing.T, o opening, i int) []byte {
	t.Helper()
	g := o.file(i)
	var asks []opening
	for _, c := range swapCuts(t, g) {
		if len(c.put) < c.n {
			asks = append(asks, o.with(c.name, i, spliced(g.bytes, c.splice)))
		}
	}
	at := slices.IndexFunc(b.opened(t, asks), func(r bindiff.Result) bool { return r.OK })
	if at < 0 {
		t.Fatalf("no shorter file of %s", g.name)
	}
	return asks[at].files[i]
}

// DECISIONS 784 (1), CODEGEN.md §8a.9, §8a.12 CBR-04, CBR-14: every accessor of a value of a snapshot that takes a handle or a cursor, given those of its own file's other fields, those another value of the snapshot gave, those kept from before the snapshot was opened over other bytes, and ones with members of any value, traps or stays inside its own container's file (TestCBinHandles' program and checks).
func TestCBinSnapshotHandles(t *testing.T) {
	t.Parallel()
	b := snapsProject(t)
	good := b.opening(t, snapsName)
	header, pl := string(b.c["snaps/snaps.gen.h"]), ir.PlanCNames(good.p, cEmit(good.p))
	var files, parts, values strings.Builder
	var handled []int
	for i, v := range good.values {
		fmt.Fprintf(&files, "static const uint8_t good_%d[] = {%s};\n", i, strings.Trim(strings.ReplaceAll(fmt.Sprint(good.files[i]), " ", ", "), "[]"))
		text, n := probed(header, pl.Container(v))
		if n == 0 {
			continue
		}
		handled = append(handled, i)
		fmt.Fprintf(&parts, snapshotShim, pl.Container(v), given(t, good.p, "good_%d", "sizeof good_%d"), pl.SnapshotMember(v), pl.SnapshotLen(v), pl.SnapshotGetter(v))
		parts.WriteString(text)
		fmt.Fprintf(&values, probedValueText, v.Name, pl.Container(v))
	}
	parts.WriteString("static const value values[] = {\n" + values.String() + "    {NULL, NULL, NULL, NULL}\n};\n")
	main := driver(t, "data_handles.c", "#include \"snaps/snaps.gen.h\"\n", handlePool, handleRandom, files.String()+parts.String(), "static void review(const char *path) { (void)path; }\n")
	prog, dir := snapsReader(t, main, slices.Concat(sanitized, []string{"-include", "trap.h", "-DCANON_C_TRAP()=data_trap()"}), map[string][]byte{"trap.h": []byte("void data_trap(void) __attribute__((noreturn));\n")})
	var args []string
	for _, i := range append(slices.Clone(handled), handled[0]) { // the first again, given the last one's handles
		first, second, g := fmt.Sprintf("%d%s", i, binExt), fmt.Sprintf("%d_other%s", i, binExt), good.file(i)
		writeInto(t, dir, map[string][]byte{first: g.bytes, second: b.shorter(t, good, i)})
		args = append(args, g.v.Name, filepath.Join(dir, first), filepath.Join(dir, second))
	}
	out, err := exec.Command(prog, args...).CombinedOutput()
	if err != nil {
		t.Errorf("%v\n%s", err, out)
	}
	if got := strings.Count(string(out), " trapped, "); got != len(handled)+1 || len(handled) != 4 {
		t.Errorf("%d values read, %d of them with handles\n%s", got, len(handled), out)
	}
	t.Logf("%s", out)
}

// snapshotFn is a function of a snapshot out of line, by its word and its stamp.
var snapshotFn = regexp.MustCompile(`(?m)^[a-z][\w ]*?\*?\w+_d_Snapshot_(\w+)_(L[0-9a-f]{16})\(.*\);$`)

// stampOfSnapshot is the stamp every function of name's snapshot carries.
func (b *dataBuild) stampOfSnapshot(t *testing.T, name string) string {
	t.Helper()
	stamp := ""
	for _, m := range snapshotFn.FindAllStringSubmatch(string(b.c[name+"/"+name+".gen.h"]), -1) {
		if stamp != "" && stamp != m[2] {
			t.Errorf("%s: %s of the snapshot carries %s, another %s", name, m[1], m[2], stamp)
		}
		stamp = m[2]
	}
	if stamp == "" {
		t.Fatalf("%s has no function of a snapshot", name)
	}
	return stamp
}

// foreignStamp declares the stamp object of another package's type.
var foreignStamp = regexp.MustCompile("extern const unsigned char (" + realmName + `_d_\w+);`)

// CODEGEN.md §8a.12 CBR-01, §8a.11 CT-17: the open of a snapshot, and nothing else in its header, reads the stamp object of each type of another package its values hold, once each, so that a unit opening it does not link with that package rebuilt after a change of one.
func TestCBinSnapshotForeignStamps(t *testing.T) {
	t.Parallel()
	header := string(snapsProject(t).c["snaps/snaps.gen.h"])
	_, open, _ := strings.Cut(header, "static inline bool snaps_Snapshot_Open(")
	open, _, _ = strings.Cut(open, "\n}")
	stamps := foreignStamp.FindAllStringSubmatch(header, -1)
	if len(stamps) != 3 { // an enum, a record and an id
		t.Errorf("snaps names %d types of realm, want 3", len(stamps))
	}
	for _, m := range stamps {
		if read := "(void)*(const volatile unsigned char *)&" + m[1] + ";"; strings.Count(open, read) != 1 || strings.Count(header, m[1]) != 2 {
			t.Errorf("%s is read %d times by the open, and named %d times", m[1], strings.Count(open, read), strings.Count(header, m[1]))
		}
	}
}

// CODEGEN.md §8a.12 CBR-01, CBR-14, §8a.3 CS-04 (ADR-0031 §9.1): every function out of line in the header of a snapshot's package carries a stamp, the snapshot's its own one: its open, its scratch size where it has one, and a getter of each value; every inline accessor of its containers names theirs, Len, At and a collection's Len apart; no name of a store is there.
func TestCBinSnapshotStamped(t *testing.T) {
	t.Parallel()
	b := snapsProject(t)
	for name, words := range map[string]string{ //canon:unordered each package checked alone
		pathsName: "Open Zones Roads", soloName: "Open ScratchSize Steps",
		snapsName: "Open ScratchSize Trees Places Turns Ranks Miles Gates Dens Homes Start Blank Trips",
	} {
		header := string(b.c[name+"/"+name+".gen.h"])
		var met []string
		for _, m := range snapshotFn.FindAllStringSubmatch(header, -1) {
			met = append(met, m[1])
			if inline := regexp.MustCompile(`(?s)static inline [^\n]*\b` + name + "_Snapshot_" + m[1] + `\([^\n]*\) \{\n[^}]*\b` + name + "_d_Snapshot_" + m[1] + "_" + m[2] + `\(`); !inline.MatchString(header) {
				t.Errorf("%s: no inline %s calls the stamped one", name, m[1])
			}
		}
		if got := strings.Join(met, " "); got != words {
			t.Errorf("%s declares %s of its snapshot, want %s", name, got, words)
		}
		own := b.stampOfSnapshot(t, name)
		for _, m := range declared.FindAllStringSubmatch(header, -1) {
			if !stampName.MatchString(m[1] + "(") {
				t.Errorf("%s declares %s, which carries no stamp", name, m[1])
			}
		}
		stamps, p := map[string]string{}, b.pkg(t, name)
		for _, v := range reloaded(t, p) {
			stamps[ir.PlanCNames(p, cEmit(p)).Container(v)] = ""
		}
		for _, m := range inlined.FindAllStringSubmatch(header, -1) {
			if was, ok := stamps[m[2]]; ok {
				stamps[m[2]] = stamped(t, was, m)
			}
		}
		for _, container := range slices.Sorted(maps.Keys(stamps)) {
			if none := container == "snaps_Blank"; (stamps[container] == "") != none || stamps[container] == own { // a value that holds nothing has no accessor
				t.Errorf("%s carries the stamp %q, the snapshot %s", container, stamps[container], own)
			}
		}
		for _, file := range []string{".gen.h", ".gen.c"} {
			if m := regexp.MustCompile(`(?i)\w*(store|publish|reload)\w*\(`).FindString(string(b.c[name+"/"+name+file])); m != "" {
				t.Errorf("%s%s holds %s", name, file, m)
			}
		}
	}
}

// CODEGEN.md §8a.12 CBR-01, §8a.3 CS-04 (ADR-0031 §9.1): a snapshot's stamp changes with any of its values, what their rows hold, here and in another package, and their order; not with their data, nor with a value no snapshot holds.
func TestCBinSnapshotStampChanges(t *testing.T) {
	t.Parallel()
	const source = "snaps/snaps.canon"
	was := snapsProject(t).stampOfSnapshot(t, snapsName)
	miles := "/// The miles, five at most.\n@reload\nlet miles: [Mile](..=5) keyed by n = [{ n: 5, back: -3 }, { n: -3 }, { n: 900000000000, back: 5 }]\n\n"
	for _, c := range []struct {
		name, source string
		edits        [][2]string
		same         bool
	}{
		{"a field added to the last value's record", source, [][2]string{{"  /// A tree of its own.\n", "  /// How many.\n  many: Int?\n  /// A tree of its own.\n"}}, false},
		{"a field added below the first one's", source, [][2]string{{"  /// Those below by name.\n", "  /// How high.\n  high: Int?\n  /// Those below by name.\n"}}, false},
		{"another package's enum reordered", "realm/realm.canon", [][2]string{{"{ low = \"LOW\", high }", "{ high, low = \"LOW\" }"}}, false},
		{"a row added to a coded table", source, [][2]string{{"  retired dock { code: 0, to: pond }\n", "  retired dock { code: 0, to: pond }\n  port { code: 7, to: hill }\n"}}, false},
		{"a value that no longer reloads", source, [][2]string{{"/// The homes.\n@reload\n", "/// The homes.\n"}}, false},
		{"a record written before a value, in other words", source, [][2]string{{miles, ""}, {"/// The gates, their codes", miles + "/// The gates, their codes"}, {"/// A gate.\n", "/// Some gate.\n"}}, true},
		{"a value moved behind another", source, [][2]string{{miles, ""}, {"/// A den, keyed by its gate.\n", miles + "/// A den, keyed by its gate.\n"}}, false},
		{"other data", source, [][2]string{{"by: {}, n: 3 }", "by: {}, n: 33 }"}, {"miles: [5, -3, 5]", "miles: [-3, 5]"}, {"{ gate: yard, size: 1 }]", "{ gate: yard, size: 9 }]"}}, true},
		{"a value it does not hold", source, [][2]string{{"  /// A place that does: a key alone.\n", "  /// Its number.\n  n: Int?\n  /// A place that does: a key alone.\n"}}, true},
	} {
		if now := snapsEdited(t, c.source, c.edits...).stampOfSnapshot(t, snapsName); (now == was) != c.same {
			t.Errorf("%s: the stamp was %s and is %s", c.name, was, now)
		}
	}
	// Its rows and the refs to it are what they were; its container, held by value in the snapshot, is larger.
	table := snapsEdited(t, "paths/paths.canon", [2]string{"let zones: [Zone] keyed by name = [{ name: \"a\", via: 2 }, { name: \"b\" }]", "let zones: table Zone = { a { name: \"a\", via: 2 }, b { name: \"b\" } }"})
	if was, now := snapsProject(t).stampOfSnapshot(t, pathsName), table.stampOfSnapshot(t, pathsName); was == now {
		t.Errorf("a keyed list made a table: the stamp is %s still", was)
	}
}

// CODEGEN.md §8a.12 CBR-11, CBR-13, §8a.8 CS-34, §8a.11 CT-07, CT-09: the reader of a snapshot compiles warning-free on every reference row, with its texts at -O2 and without at -Os, and leaves undefined only what a value's does, no string function for its containers and heads; on a hosted row it has no .data, no .bss and no relocated data; at each C standard, and its header as C++.
func TestCBinSnapshotObjects(t *testing.T) {
	t.Parallel()
	b, dir := snapsProject(t), t.TempDir()
	writeInto(t, dir, b.c)
	writeInto(t, dir, map[string][]byte{"use.cpp": []byte(driver(t, "header_use.cpp", "snaps/snaps.gen.h"))})
	compiled := func(row cc.Row, unit, src string, flags ...string) {
		t.Run(row.Name+" "+src+strings.Join(flags, ""), func(t *testing.T) {
			t.Parallel()
			writeInto(t, dir, map[string][]byte{unit: []byte("#include \"" + src + "\"\n")})
			obj := cc.Object(t, dir, row, unit, flags...)
			bad := slices.DeleteFunc(row.Unexpected(cc.UndefinedSymbols(t, obj)), func(s string) bool {
				return s == offsetTable || runtimeSymbol.MatchString(s) || strings.HasPrefix(s, realmName+"_")
			})
			if len(bad) > 0 {
				t.Errorf("leaves %v undefined", bad)
			}
			if !slices.Contains(flags, "-fPIC") {
				return
			}
			if data, relocs := cc.DataSections(cc.Size(t, obj)), cc.Relocs(t, obj); len(data)+len(relocs) > 0 {
				t.Errorf("data sections %v, relocated data %v", data, relocs)
			}
		})
	}
	for i, row := range cc.ReaderRows(t) {
		for j, flags := range [][]string{{"-O2"}, {"-Os", noText}} {
			if row.Hosted && !row.Optional && j == 0 {
				flags = append(flags, "-fPIC")
			}
			compiled(row, fmt.Sprintf("row_%d_%d.c", i, j), "snaps/snaps.gen.c", flags...)
		}
	}
	for i, row := range cc.StandardRows(t) {
		compiled(row, fmt.Sprintf("std_%d.c", i), "snaps/snaps.gen.c", "-O2")
	}
	for i, row := range cc.CXXRows(t) {
		compiled(row, fmt.Sprintf("std_%d.cpp", i), "use.cpp", "-O2")
	}
}

// CODEGEN.md §8a.12 CBR-07, CBR-14: the figure the header states beside a snapshot's open, and its scratch size, is no less than what each row of TestCBinStack gives its frames, a head kept for each file counted, and past 2.4 KB for none of the fixtures, the levels of a scratch size aside.
func TestCBinSnapshotStack(t *testing.T) {
	t.Parallel()
	b, dir := snapsProject(t), t.TempDir()
	writeInto(t, dir, b.c)
	graph := b.calls(append(slices.Clone(snapNames), realmName)...)
	for _, c := range []struct{ row, opt string }{{"hosted gcc x86-64", "-O2"}, {"hosted gcc x86-64", "-Os"}, {"hosted clang x86-64", "-O2"}, {"freestanding clang cortex-m4", "-Os"}} {
		t.Run(c.row+c.opt, func(t *testing.T) {
			t.Parallel()
			r := stackRow{b: b, dir: dir, row: rowNamed(t, c.row), opt: c.opt, graph: graph}.shared(t, pathsName, realmName)
			for _, name := range snapNames {
				r.check(t, b.pkg(t, name), mostStack)
			}
		})
	}
}

// manyValues is how many small values a package has whose heads take more than the rest of its open's stack.
const (
	manyName   = "many"
	manyValues = 40
)

// CODEGEN.md §8a.12 CBR-07, CBR-14: the figure of a snapshot of many small values, whose heads alone take more than an open of one, holds; and the last of them is named by a refusal of its file.
func TestCBinSnapshotStackMany(t *testing.T) {
	t.Parallel()
	var text strings.Builder
	text.WriteString("record Row {\n  next: ref v0?\n}\n")
	for i := range manyValues {
		fmt.Fprintf(&text, "\n/// D.\n@reload let v%d: table Row = { a {} }\n", i)
	}
	src, dir := t.TempDir(), t.TempDir()
	writeInto(t, src, map[string][]byte{"project.canon": []byte(fmt.Sprintf(oneProject, manyName)), "many/many.canon": []byte(emitting(manyName, text.String()))})
	b := built(t, src)
	writeInto(t, dir, b.c)
	for _, c := range []struct{ row, opt string }{{"hosted gcc x86-64", "-O2"}, {"hosted clang x86-64", "-O2"}} {
		r := stackRow{b: b, dir: dir, row: rowNamed(t, c.row), opt: c.opt, graph: b.calls(manyName)}.shared(t, manyName)
		r.check(t, b.pkg(t, manyName), math.MaxInt)
	}
	if last := fmt.Sprintf("return many_d_refuse_file(err, %du);", manyValues-1); strings.Count(string(b.c["many/many.gen.c"]), last) != 2 {
		t.Errorf("the last file is not named by both its checks")
	}
}

// The two values of ADR-0031 §3.14's measure: items' rows, each with two refs into texts', whose rows hold five Strings, and the lengths of what they hold.
const (
	costName             = "cost"
	costItems, costTexts = 7696, 21287
	costTag, costText    = 80, 30
)

// costPackage is a package of those two values.
func costPackage() string {
	var b strings.Builder
	b.WriteString("record Item {\n  name: ref texts\n  description: ref texts\n  level: Int(0..=200)\n  price: Int\n  weight: Float\n  slot: UInt8\n  tag: String\n  stack: Int(1..=9999)?\n}\n\nrecord Text {\n  en: String\n  fr: String\n  de: String\n  es: String\n  pt: String\n}\n\n/// The items.\n@reload let items: table Item = {\n")
	for i := range costItems {
		fmt.Fprintf(&b, "  item_%05[1]d { name: text_%05[2]d, description: text_%05[3]d, level: %[4]d, price: %[5]d, weight: %[4]d.5, slot: %[6]d, tag: \"%0[7]*[1]d\", stack: %[8]d }\n", i, 2*i, 2*i+1, i%200, i*37, i%30, costTag, i+1)
	}
	b.WriteString("}\n\n/// Their texts.\n@reload let texts: table Text = {\n")
	for i := range costTexts {
		fmt.Fprintf(&b, "  text_%05[1]d { en: \"%0[2]*[1]d\", fr: \"%0[2]*[1]d\", de: \"%0[2]*[1]d\", es: \"%0[2]*[1]d\", pt: \"%0[2]*[1]d\" }\n", i, costText)
	}
	return b.String() + "}\n"
}

// CODEGEN.md §8a.12 CBR-14 (ADR-0031 §3.14): the cost of a snapshot of two values of the real project's sizes, every ref of the one looked up in the other, against the 6.6 ms measured before there was one.
func TestCBinSnapshotCost(t *testing.T) {
	t.Parallel()
	src, dir := t.TempDir(), t.TempDir()
	writeInto(t, src, map[string][]byte{"project.canon": []byte(fmt.Sprintf(oneProject, costName)), "cost/cost.canon": []byte(emitting(costName, costPackage()))})
	b := built(t, src)
	files := maps.Clone(b.c)
	files["main.c"] = []byte(driver(t, "data_snapshot_cost.c"))
	prog := cProgram{dir, []string{"-O2", "-D_POSIX_C_SOURCE=200809L"}, files, []string{"main.c", "cost/cost.gen.c", "cost/" + binRuntime + "c"}}.linked(t)
	writeInto(t, dir, map[string][]byte{"items" + binExt: b.bins["cost.items"], "texts" + binExt: b.bins["cost.texts"]})
	out, err := exec.Command(prog, filepath.Join(dir, "items"+binExt), filepath.Join(dir, "texts"+binExt)).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	f := strings.Fields(string(out))
	if took, err := strconv.Atoi(f[0]); err != nil || took == 0 {
		t.Errorf("%q: %v", out, err)
	}
	t.Logf("%s us for %s and %s bytes; 6600 measured for 1.09 and 3.79 MB", f[0], f[1], f[2])
}
