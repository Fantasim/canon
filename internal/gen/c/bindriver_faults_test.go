package cgen_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
	"github.com/fantasim/canonlang/internal/testkit/each"
)

// A reader with faults: the variable naming the one it commits, by its place from 1, what the runtime's header holds to read it, and what a function begins with.
const (
	faultEnv  = "CANON_C_FAULT"
	faultText = "#include <stdlib.h>\nstatic inline int canon_fault(void) {\n    const char *const n = getenv(\"" + faultEnv + "\");\n    return n == NULL ? 0 : atoi(n);\n}\n"
	faultCase = "\n    if (canon_fault() == %d) {\n%s\n    }"
	// traps is one that ends the program, and what the driver then says on stderr.
	traps, trappedText = "CANON_C_TRAP();", "the reader trapped"
	// trapsLast is one that ends it at the last row alone.
	trapsLast = "if (row.i_ + 1u == v->rows_ && row.i_ != 0u) " + traps
	// swapsPair gives the first element of a list of two for its second, and unseen is what a driver says of a fault past the levels it reads by index: what it says without it.
	swapsPair, unseen = "if (l.n_ == 2u && i == 1u) i = 0u;", "OK"
)

// misread is what a reader does wrong: the statement its function fn begins with, the value whose file shows it, good but for cut, and what the driver says of it, the start of its refusal; "" for traps, or unseen.
type misread struct {
	value, fn, does, want string
	cut                   []change
}

// faulty is package name's program whose reader commits the fault of faults it is told, none untold.
func (d *driven) faulty(t *testing.T, b *dataBuild, name string, faults []misread) string {
	t.Helper()
	files, sources := b.driverFiles(t, []string{name})
	commit(t, files, name, faults)
	dir := t.TempDir()
	writeInto(t, dir, files)
	own := slices.DeleteFunc(slices.Clone(sources[name]), func(src string) bool { return !strings.HasPrefix(src, name+"/") })
	each.Row(t, own, func(src string) string { return src }, func(t *testing.T, _ int, src string) { cc.Object(t, dir, d.row, src, "-O0") })
	if t.Failed() {
		t.FailNow()
	}
	return d.linked(t, dir, name+".prog", sources[name])
}

// faulty is the unit tests' program of package name alone, whose reader commits the fault of faults it is told.
func (b *dataBuild) faulty(t *testing.T, name string, faults []misread) string {
	t.Helper()
	files, _ := b.driver(t, []string{name})
	commit(t, files, name, faults)
	sources := b.readers(t, name, []string{"data_main.c", name + "/" + name + "_data.c", name + "/" + binRuntime + "c"})
	return cProgram{t.TempDir(), []string{"-O0"}, files, sources}.linked(t)
}

// commit gives package name's reader, among files, each of faults, which it commits when told its place from 1.
func commit(t *testing.T, files map[string][]byte, name string, faults []misread) {
	t.Helper()
	common, include := name+"/"+binRuntime+"h", []byte("#include \"canon_c.h\"\n")
	files[common] = bytes.Replace(files[common], include, append(slices.Clone(include), faultText...), 1)
	for i, f := range faults {
		starts, met := regexp.MustCompile(`(?m)^[a-z].*\b`+f.fn+`(?:_L[0-9a-f]{16})?\([^;{}]*\) \{`), 0
		for _, file := range []string{name + "/" + name + ".gen.h", name + "/" + name + ".gen.c", name + "/" + binRuntime + "c"} {
			for _, at := range starts.FindAllIndex(files[file], -1) {
				files[file] = slices.Concat(files[file][:at[1]], fmt.Appendf(nil, faultCase, i+1, f.does), files[file][at[1]:])
				met++
			}
		}
		if met != 1 {
			t.Fatalf("%s has %d functions %s", name, met, f.fn)
		}
	}
}

// file is the data file of value that shows f.
func (f misread) file(t *testing.T, b *dataBuild) asked {
	t.Helper()
	a := b.file(t, f.value)
	if len(f.cut) > 0 {
		a.bytes = changed(t, a, f.cut)
	}
	return a
}

// asking is the request of f's file, beside those of the others of its snapshot.
func (f misread) asking(t *testing.T, b *dataBuild) string {
	t.Helper()
	pkg, value, _ := strings.Cut(f.value, ".")
	dir, a := t.TempDir(), f.file(t, b)
	line := value + " " + dataFile(t, dir, 0, a.bytes)
	if a.v.Reload {
		for i, v := range reloaded(t, a.p) {
			if v.Name != value {
				line += " " + v.Name + "=" + dataFile(t, dir, i+1, b.bins[pkg+"."+v.Name])
			}
		}
	}
	return line + "\n"
}

// failedCheck is a verdict that names a failed check of the driver's own.
var failedCheck = regexp.MustCompile("(?m)^ERR (!|addr )")

// shows fails a program that, told f, the n-th fault, does not say what it is to, or that names a failed check untold.
func (f misread) shows(t *testing.T, b *dataBuild, prog string, n int) {
	t.Helper()
	line, told := f.asking(t, b), []string{faultEnv + "=" + strconv.Itoa(n)}
	good := ranIn(t, nil, prog, line)
	if good.code != 0 || failedCheck.MatchString(good.out) {
		t.Errorf("%s without a fault: exit %d, %.300q, %s", f.value, good.code, good.out, good.err)
	}
	if f.want == unseen {
		if r := ranIn(t, told, prog, line); r != good || !strings.Contains(r.out, "\nOK\n") {
			t.Errorf("%s: %s: %.200q, %s, want what it says without it", f.fn, f.does, r.out, r.err)
		}
		return
	}
	if f.want != "" {
		if r := ranIn(t, told, prog, line); !strings.Contains(r.out, "\nERR "+f.want) {
			t.Errorf("%s: %s: %.200q, %s, want %q", f.fn, f.does, r.out, r.err, f.want)
		}
		return
	}
	for _, args := range [][]string{nil, {"walk"}, {"walk", "open"}, {"alloc"}, {"walkmap"}} {
		if runtime.GOOS != "linux" && slices.Contains(args, "walkmap") {
			continue
		}
		if r := ranIn(t, told, prog, line, args...); r.code == 0 || r.out != "" || !strings.Contains(r.err, trappedText) {
			t.Errorf("%v does not reach %s: exit %d, %.200q, %s", args, f.fn, r.code, r.out, r.err)
		}
	}
}

// longList is how many Ints a list has whose elements a driver reads by index at three places alone.
const longList = 1100

// longInts is the change giving the empty list at path longList elements, the numbers from 0.
func longInts(path string) []change {
	put := binary.AppendUvarint(nil, longList)
	for i := range longList {
		put = binary.AppendVarint(put, int64(i))
	}
	return []change{{path, 0, put}}
}

// pairAt is the change giving the last of knots' rafts, which has no crew, one whose raft has one, and so on down to two at the level given, where no other list of the file holds two.
func pairAt(level int) []change {
	return []change{{"rafts[2].crews", 0, []byte(strings.Repeat("\x01\x01\x00\x00\x00", level-1) + "\x02\x00\x00\x00\x00\x02\x01b")}}
}

// The faults of the fixtures' readers, by package, those of the snapshot fixtures apart: an accessor by index that gives another element than the cursor, in the middle, a Find that misses a key or meets one that is not there, a getter whose presence, or whose absent value, is not the view's, and each accessor a walk reads a value by.
var readerFaults = map[string][]misread{
	pathsName: {
		{"paths.zones", "paths_d_Snapshot_Open", "err->code = CANON_BIN_NOT_DATA; err->value = 2u; return false;", "!value", nil},
	},
	snapsName: {
		{"snaps.trips", "snaps_d_Places_Find", "return false;", "!Find across", nil},
		{"snaps.trips", "snaps_d_Turns_Find", "return false;", "!Find across", nil},
		{"snaps.trips", "snaps_d_Snapshot_ScratchSize", "*need = 4096u; err->code = CANON_BIN_NOT_DATA; return false;", "!ScratchSize", nil},
		{"snaps.trips", "snaps_StepGoView_GetGoal", "if ((view->has_[0] & 2u) == 0u) { *out = view->goal_; out->branch = snaps_GoalBranch_gate; return false; }", "!zero branch", nil},
		{"snaps.gates", "snaps_d_Gates_FindByCode", "if (key == 300) { out->i_ = 1u; return true; }", "addr 0", nil},
		{"snaps.gates", "snaps_d_GateId_ToWire", "static int asked; if (asked++ % 2 == 0) v = snaps_GateId_dock;", "!GetId", nil},
		{"snaps.bases", "snaps_d_Bases_Deep_Elem_Elem_Elem_Elem_Elem_Find", "if (key == snaps_Way_east) { *out = 0u; return true; }", "!Find a miss", nil},
		{"snaps.trips", "snaps_d_Trips_Read", traps, "", nil},
		{"snaps.trips", "snaps_d_Trips_More_Next", traps, "", nil},
		{"snaps.trips", "snaps_d_Trips_More_Tour_By_Next", traps, "", nil},
		{"snaps.trips", "snaps_d_Trips_EndsCell", traps, "", nil},
	},
	"bags": {
		{"bags.bags", "bags_d_Bags_Kinds_At", "if (i == 1u) i = 0u;", "!At", nil},
		{"bags.bags", "bags_d_Bags_Flags_At", "if (i == 1u) i = 0u;", "!At", nil},
		{"bags.bags", "bags_d_Bags_Ints_At", "if (i == 550u) i = 549u;", "!At", longInts("bags[2].ints")},
		{"bags.bags", "bags_d_Bags_Ints_Next", "if (cur->i_ == 1u) return false;", "!Next", nil},
		{"bags.bags", "bags_d_Bags_Ints_Next", "if (cur->i_ == cur->n_) return true;", "!Next past", nil},
		{"bags.nests", "bags_d_Nests_ByKind_ReadAt", "if (i == 1u) i = 0u;", "!ReadAt", nil},
		{"bags.nests", "bags_d_Nests_ByKind_Find", "if (key == bags_Kind_num) key = bags_Kind_text;", "!Find\n", nil},
		{"bags.maps", "bags_d_Maps_Bools_KeyAt", "if (i == 1u) i = 0u;", "!KeyAt", nil},
		{"bags.maps", "bags_d_Maps_Bools_ValueAt", "if (i == 1u) i = 0u;", "!ValueAt", nil},
		{"bags.maps", "bags_d_Maps_Spots_ReadValueAt", "if (i == 1u) i = 0u;", "!ReadValueAt", nil},
		{"bags.maps", "bags_d_Maps_Few_Find", "if (key == bags_Kind_num) { *out = 0u; return true; }", "!Find a miss", nil},
		{"bags.nests", "bags_d_Nests_Ints_At", traps, "", nil},
		{"bags.nests", "bags_d_Nests_Read", trapsLast, "", nil},
		{"bags.bags", "bags_d_Bags_Ints_Next", "if (cur->i_ == 1u) " + traps, "", nil},
		{"bags.bags", "canon_bin_render", "if (buf != NULL) return 1u;", "!render", []change{{"bags[2].ints", 0, []byte{0xff, 0x7f}}}},
	},
	knotsName: {
		{"knots.nests", "knots_d_Nests_Deep_Elem_Elem_Elem_Elem_Elem_Elem_At", "if (i == 1u) i = 0u;", "!At", nil},
		{"knots.nests", "knots_d_Nests_Rafts_Elem_Elem_Elem_Elem_ReadAt", "if (i == 1u) i = 0u;", "!ReadAt", nil},
		{"knots.rafts", "knots_d_Rafts_Crews_ReadAt", swapsPair, "!ReadAt", pairAt(5)},
		{"knots.rafts", "knots_d_Rafts_Crews_ReadAt", swapsPair, unseen, pairAt(6)},
	},
	"hollow": {{"hollow.bits", "hollow_BitsView_GetOne", "return false;", "!Get", nil}},
	"trees":  {{"trees.chains", "trees_ChainView_GetNext", "if ((view->has_[0] & 1u) == 0u) { *out = view->next_; out->at_ = 1u; return false; }", "!zero ", nil}},
	"sorts": {
		{"sorts.maps", "sorts_d_Maps_ByName_Find", "if (key.len == 6u) { *out = 0u; return true; }", "!Find a miss", nil},
		{"sorts.maps", "sorts_d_Maps_ByInt_Find", "if (key == 1 && m.n_ > 1u) { *out = 0u; return true; }", "!Find a miss", nil},
		{"sorts.lists", "sorts_d_Lists_Steps_Find", "if (key == 1 && l.n_ != 0u) { *out = 0u; return true; }", "!Find a miss", nil},
		{"sorts.lists", "sorts_d_Lists_Steps_Find", "if (key == 1) { *out = l.n_ + 1u; return false; }", "!Find a miss", nil},
	},
	"refs": {
		{"refs.nodes", "refs_d_Nodes_Codes_AtValue", "if (i == 1u) i = 0u;", "!define value", nil},
		{"refs.nodes", "refs_d_Nodes_Find", "if (key.len == 6u) { out->i_ = 0u; return true; }", "!miss", nil},
		{"refs.nodes", "refs_NodeView_GetSome", "if ((view->has_[0] & 8u) == 0u) { *out = view->some_; out->n_ = 1u; return false; }", "!zero ", nil},
		{"refs.nodes", "refs_NodeView_GetPick", "if ((view->has_[0] & 16u) == 0u) { *out = view->pick_; out->kind = refs_PickKind_nothing; return false; }", "!zero kind", nil},
		{"refs.posts", "refs_d_Posts_GetId", "if (row.i_ == 1u) row.i_ = 0u;", "addr 1", nil},
	},
	"nested": {
		{"nested.deps", "nested_d_Deps_Picks_AtNum", "if (i == 1u) i = 0u;", "!AtBranch value", nil},
		{"nested.deps", "nested_d_Deps_Picks_AtNum", "if (i == 1u) { *out = 0; return false; }", "!AtBranch\n", nil},
		{"nested.tables", "nested_d_Tables_ScratchSize", "*need = 4096u; err->code = CANON_BIN_NOT_DATA; return false;", "!ScratchSize", nil},
		{"nested.tables", "nested_d_Tables_Read", traps, "", nil},
		{"nested.tables", "nested_d_Tables_Key", traps, "", nil},
		{"nested.tables", "nested_d_Tables_Retired", traps, "", nil},
		{"nested.tables", "nested_d_Tables_Read", trapsLast, "", nil},
		{"nested.tables", "nested_d_Tables_Key", trapsLast, "", nil},
		{"nested.tables", "nested_d_Tables_Retired", trapsLast, "", nil},
		{"nested.tables", "nested_d_Tables_Rows_Key", traps, "", nil},
		{"nested.tables", "nested_d_Tables_Rows_Retired", traps, "", nil},
		{"nested.tables", "nested_d_Tables_Rows_Kinds_Next", traps, "", nil},
		{"nested.deps", "nested_d_Deps_Picks_Next", traps, "", nil},
		{"nested.cells", "nested_d_Cells_LabelCell", traps, "", nil},
	},
	"plain": {
		{"plain.full", "plain_MaybeView_GetI", "*out = view->i_; return false;", "!Get", nil},
		{"plain.bare", "plain_MaybeView_GetI", "*out = view->i_; return true;", "!Get", nil},
		{"plain.bare", "plain_MaybeView_GetI", "*out = 1; return false;", "!zero ", nil},
		{"plain.bare", "plain_MaybeView_GetS", "out->ptr = NULL; out->len = 0u; return false;", "!zero ", nil},
		{"plain.sparse", "plain_SparseView_GetO", "if ((view->has_[0] & 1u) == 0u) { *out = view->o_; out->has_[1] = 1u; return false; }", "!zero has", nil},
		{"plain.bounds", "plain_d_Bounds_Find", "if (key == 2) { out->i_ = 1u; return true; }", "!miss", nil},
		{"plain.bounds", "plain_d_Bounds_Find", "if (key == 2) { out->i_ = 2u; return true; }", "!miss", nil},
		{"plain.bounds", "plain_d_Bounds_Find", "if (key == 2) { out->i_ = 1u; return false; }", "!miss", nil},
		{"plain.kinds", "plain_d_Kinds_Key", "{ canon_str none; none.ptr = NULL; none.len = 0u; return none; }", "!NULL string", nil},
		{"plain.full", "plain_d_Full_Read", traps, "", nil},
	},
}

// ADR-0031 §5.2, CODEGEN.md §8a.6 CS-14, CS-20, §8a.12 CBR-04, CBS-05, CBS-06: every check a driver makes shows the fault it is for, by its own mark: the accessors by index in the middle of a collection as at its ends, a Find of a key it holds and of one it does not, a getter of a value there and of an absent one; and walk, walkmap and alloc read each value by every accessor a dump reads it by, so stop where one traps.
func TestCBinDriverFaults(t *testing.T) {
	t.Parallel()
	type project struct {
		name string
		b    *dataBuild
		d    *driven
	}
	var all []project
	for _, name := range slices.Sorted(maps.Keys(readerFaults)) {
		if slices.Contains(snapNames, name) {
			all = append(all, project{name, snapsProject(t), &snapsDrivers(t)[0]})
			continue
		}
		all = append(all, project{name, dataProject(t), &dataDrivers(t)[0]})
	}
	each.Row(t, all, func(p project) string { return p.name }, func(t *testing.T, _ int, p project) {
		faults := readerFaults[p.name]
		prog := p.d.faulty(t, p.b, p.name, faults)
		for i, f := range faults {
			f.shows(t, p.b, prog, i+1)
		}
	})
}

// ADR-0031 §5.2, CODEGEN.md §8a.6 CS-14, §8a.12 CBS-06: the unit tests' program reads by index at every level of a list of nine, and of one of five whose elements are recursive, as a driver does: an At that gives another element at the seventh of the first or the last of the second stops it, and one at the fifth level of a recursive value, but not at the sixth.
func TestCBinReadFaults(t *testing.T) {
	t.Parallel()
	b, faults := dataProject(t), readerFaults[knotsName]
	prog := b.faulty(t, knotsName, faults)
	for i, f := range faults {
		a := f.file(t, b)
		line := fmt.Sprintf("%s %s#0,%d\n", a.name, dataFile(t, t.TempDir(), 0, a.bytes), len(a.bytes))
		good := ranIn(t, nil, prog, line)
		if good.code != 0 || !strings.Contains(good.out, "\nOK\n") {
			t.Errorf("%s without a fault: exit %d, %.300q, %s", f.value, good.code, good.out, good.err)
		}
		r := ranIn(t, []string{faultEnv + "=" + strconv.Itoa(i+1)}, prog, line)
		if seen := r.code != 0 && strings.Contains(r.err, f.want); seen == (f.want == unseen) || !seen && r != good {
			t.Errorf("%s: %s: exit %d, %s, want %q", f.fn, f.does, r.code, r.err, f.want)
		}
	}
}
