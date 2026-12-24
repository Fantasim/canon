package bindiff_test

import (
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// snapshotDir holds gen/c's packages of @reload values, whose refs name each other's keys of every kind.
const snapshotDir = "../../gen/c/testdata/snaps"

// snap is a package's snapshot: its reload values and a good file of each, in declaration order, what a reader holds with none open, and its reference.
type snap struct {
	p      *ir.Package
	values []*ir.Value
	files  [][]byte
	held   binwire.Held
	ref    *bindiff.Snapshot
}

// snaps holds what snapsOf built.
var snaps memo.Memo[map[string]snap]

// snapsOf are the snapshots of snapshotDir's packages chained, crossed, paths and snaps, read by their C data copies.
func snapsOf(t *testing.T) map[string]snap {
	t.Helper()
	return snaps.Get(t, "the snapshots", func() map[string]snap {
		pkgs, errText := analyze(fixture.Project(t, snapshotDir))
		if errText != "" {
			t.Fatal(errText)
		}
		out := map[string]snap{}
		for _, p := range pkgs {
			if !slices.Contains([]string{"chained", "crossed", "paths", "snaps"}, p.Name) {
				continue
			}
			c := slices.IndexFunc(p.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetC })
			s := reloadsOf(t, p)
			s.held = bindiff.HeldOf(pkgs, p, p.Emits[c])
			var err error
			if s.ref, err = bindiff.NewSnapshot(p, s.values, s.files, s.held); err != nil {
				t.Fatal(err)
			}
			out[p.Name] = s
		}
		return out
	})
}

// reloadsOf is p's snapshot without its reference.
func reloadsOf(t *testing.T, p *ir.Package) snap {
	t.Helper()
	s := snap{p: p}
	for _, v := range p.Values {
		if !v.Reload {
			continue
		}
		file, err := binwire.Encode(inputOf(p, v))
		if err != nil {
			t.Fatal(err)
		}
		s.values, s.files = append(s.values, v), append(s.files, file)
	}
	return s
}

// at is the place of value name.
func (s snap) at(name string) int {
	return slices.IndexFunc(s.values, func(v *ir.Value) bool { return v.Name == name })
}

// damage writes to in place of what the item path of value's file holds, or of its key when path is "key <n>".
type damage struct{ value, path, to string }

// offset is where canon decode's listing of value's good file has the item path (CLI.md), the n-th line it calls so for "key <n>".
func (s snap) offset(t *testing.T, value, path string) int {
	t.Helper()
	i, nth := s.at(value), 0
	list, err := binwire.Listing(s.files[i], s.p, s.values[i])
	if err != nil {
		t.Fatal(err)
	}
	if n, ok := strings.CutPrefix(path, "key "); ok {
		path, nth = value+": key\n", int(n[0]-'0')
	} else {
		path += ": "
	}
	for line := range strings.Lines(string(list)) {
		_, item, ok := strings.Cut(line[min(len(line), 10):], "  ")
		if !ok || !strings.HasPrefix(item, path) {
			continue
		}
		if nth--; nth < 0 {
			at, err := strconv.ParseInt(line[:8], 16, 64)
			if err != nil {
				t.Fatal(err)
			}
			return int(at)
		}
	}
	t.Fatalf("%s holds no %q", value, path)
	return 0
}

// damaged are s's files with each damage made, their checksums right.
func (s snap) damaged(t *testing.T, made []damage) [][]byte {
	t.Helper()
	files := slices.Clone(s.files)
	for _, d := range made {
		i := s.at(d.value)
		file := slices.Clone(files[i])
		copy(file[s.offset(t, d.value, d.path):], d.to)
		files[i] = bindiff.Reseal(file)
	}
	return files
}

// across is a snapshot with some of its files damaged: the value asked for, and the refusal a snapshot's reader owes it: `noEntry` at the item path of file's rows, of site and key, or, for key "", binwire's own, whose text holds site.
type across struct {
	name, snap string
	made       []damage
	asked      string
	file, path string
	site, key  string
}

// acrossCases are DECISIONS 688's refusal at a ref by each kind of key, in the damaged file and in a good one, then the refusals of binwire's a snapshot meets first.
var acrossCases = []across{
	{"a table's id", "snaps", []damage{{"places", "places[0].tree", "\x03oat"}}, "places", "places", "places[0].tree", "Place.tree", "oat"},
	{"an enum's wire", "snaps", []damage{{"places", "places[0].turn", "\x02"}}, "places", "places", "places[0].turn", "Place.turn", "east"},
	{"an enum's code", "snaps", []damage{{"places", "places[0].rank", "\x00"}}, "places", "places", "places[0].rank", "Place.rank", "9"},
	{"a number", "snaps", []damage{{"places", "places[0].miles[1]", "\x07"}}, "places", "places", "places[0].miles[1]", "Place.miles[]", "-4"},
	{"a coded id of a keyed list", "snaps", []damage{{"places", "places[0].den", "\x00"}}, "places", "places", "places[0].den", "Place.den", "dock"},
	{"an id of another package's table", "snaps", []damage{{"places", "places[0].home", "\x03ash"}}, "places", "places", "places[0].home", "Place.home", "ash"},
	{"a string", "paths", []damage{{"roads", "roads[1].from", "\x01z"}}, "roads", "roads", "roads[1].from", "Road.from", "z"},
	{"a good file before the damaged one", "snaps", []damage{{"places", "key 0", "hall"}}, "places", "trees", "trees[0].at", "Tree.at", "hill"},
	{"a good file after it", "snaps", []damage{{"trees", "key 0", "oat"}}, "trees", "places", "places[0].tree", "Place.tree", "oak"},
	{"a key and its row's field", "paths", []damage{{"zones", "key 1", "c"}, {"zones", "zones[1].name", "\x01c"}}, "zones", "roads", "roads[0].to", "Road.to", "b"},
	{"the rows of two, the first's", "snaps", []damage{{"trees", "trees[0].at", "\x04hilt"}, {"places", "places[0].tree", "\x03oat"}}, "places", "trees", "trees[0].at", "Tree.at", "hilt"},
	{"a head after a row", "snaps", []damage{{"trees", "trees[0].at", "\x04hilt"}, {"homes", "key 0", "\xff"}}, "trees", "homes", "key 0", "", ""},
	{"a table no file of it holds", "snaps", []damage{{"places", "places[0].town", "\x03oat"}}, "places", "places", "places[0].town", "", ""},
	{"a table no file of it holds, another value asked", "snaps", []damage{{"places", "places[0].town", "\x03oat"}}, "trees", "places", "places[0].town", "", ""},
}

// text is the refusal c is owed.
func (c across) text(t *testing.T, s snap, files [][]byte) string {
	t.Helper()
	if c.key != "" {
		return diag.E8154.TextNoEntry(c.file+".cbin", int64(s.offset(t, c.file, c.path)), c.site, c.key)
	}
	i := s.at(c.file)
	r, err := bindiff.Reference(s.p, s.values[i], files[i], binwire.Strict, s.held)
	if err != nil || r.OK {
		t.Fatalf("%s: binwire accepts the damaged file (%v)", c.name, err)
	}
	return r.Err
}

// BINARY.md §6, DECISIONS 688, 774, CODEGEN.md §8a.12 CBR-14 (ADR-0031 §5.2): what a snapshot's reader owes a request: the damaged file's dump when nothing is wrong; `noEntry` at a ref across the snapshot whose key the other file lacks, marked Across, binwire accepting that file; a head before any row, a file before the next; binwire's own refusal, not so marked, where the ref is into no value of the snapshot.
func TestSnapshotReference(t *testing.T) {
	all := snapsOf(t)
	for _, c := range acrossCases {
		s := all[c.snap]
		files := s.damaged(t, c.made)
		got, err := s.ref.Reference(s.at(c.asked), files)
		if want := c.text(t, s, files); err != nil || got.Err != want || got.OK || got.Across != (c.key != "") {
			t.Errorf("%s: %+v (%v), want %q", c.name, got, err, want)
		}
	}
	for name, s := range all {
		for i, v := range s.values {
			alone, err := bindiff.Reference(s.p, v, s.files[i], binwire.Strict, s.held)
			got, errAll := s.ref.Reference(i, s.files)
			if err != nil || errAll != nil || !got.OK || got != alone {
				t.Errorf("%s.%s: %+v (%v), want binwire's dump", name, v.Name, got, errAll)
			}
		}
	}
}

// BINARY.md §6.2 step 1, CODEGEN.md §5.11 (ADR-0031 §5.2): a file refused for its first chunk's checksum is not refused in its head, whatever turning a byte of that chunk makes of it: here the checksum is that of the chunk with bit 0 of its first rowEnd turned, and that rowEnd is wrong too, so the turned file is refused `rowEnd`. The head of a later file is judged before the chunk.
func TestSnapshotStaleChunk(t *testing.T) {
	s := snapsOf(t)["paths"]
	files := slices.Clone(s.files)
	h := int(binary.LittleEndian.Uint32(files[0][16:]))
	stale := slices.Clone(files[0])
	stale[h+3] = 0x40
	stale = bindiff.Reseal(stale)
	turned := slices.Clone(stale)
	stale[h] ^= 1
	head := slices.Clone(files[1])
	head[20] ^= 1
	refused := func(i int, file []byte) string {
		r, err := bindiff.Reference(s.p, s.values[i], file, binwire.Strict, s.held)
		if err != nil || r.OK {
			t.Fatalf("binwire accepts the damaged file of %s (%v)", s.values[i].Name, err)
		}
		return r.Err
	}
	if at := refused(0, turned); !strings.Contains(at, fmt.Sprintf(": byte %d:", h)) || at == refused(0, stale) {
		t.Fatalf("the turned file is refused %q, want its first rowEnd", at)
	}
	for _, c := range []struct {
		name string
		file []byte
		want string
	}{{"a later file's head damaged", head, refused(1, head)}, {"alone", files[1], refused(0, stale)}} {
		if got, err := s.ref.Reference(0, [][]byte{stale, c.file}); err != nil || got.Err != c.want || got.Across {
			t.Errorf("%s: %+v (%v), want %q", c.name, got, err, c.want)
		}
	}
}

// reader is what some reader of s answers value i's request on files.
type reader func(t *testing.T, s snap, i int, files [][]byte) bindiff.Result

// must is r, without the error no file of these tests gives.
func must(t *testing.T, r bindiff.Result, err error) bindiff.Result {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// honest is the reference's answer.
func honest(t *testing.T, s snap, i int, files [][]byte) bindiff.Result {
	r, err := s.ref.Reference(i, files)
	return must(t, r, err)
}

// snapshotFaults are readers of a snapshot wrong in one way each.
var snapshotFaults = map[string]reader{
	"judges the files from the last": func(t *testing.T, s snap, i int, files [][]byte) bindiff.Result {
		turned := func(list [][]byte) [][]byte {
			list = slices.Clone(list)
			slices.Reverse(list)
			return list
		}
		values := slices.Clone(s.values)
		slices.Reverse(values)
		back, err := bindiff.NewSnapshot(s.p, values, turned(s.files), s.held)
		if err != nil {
			t.Fatal(err)
		}
		r, err := back.Reference(len(files)-1-i, turned(files))
		return must(t, r, err)
	},
	"names the file asked for": func(t *testing.T, s snap, i int, files [][]byte) bindiff.Result {
		r := honest(t, s, i, files)
		if _, rest, ok := strings.Cut(r.Err, ".cbin"); ok {
			r.Err = s.values[i].Name + ".cbin" + rest
		}
		return r
	},
	"names the byte after": func(t *testing.T, s snap, i int, files [][]byte) bindiff.Result {
		r := honest(t, s, i, files)
		if r.Across {
			r.Err = nextByte(r.Err)
		}
		return r
	},
	"says a key that is there is not": func(t *testing.T, s snap, i int, files [][]byte) bindiff.Result {
		r := honest(t, s, i, files)
		if r.OK && s.p.Name == "paths" {
			r = bindiff.Result{Err: diag.E8154.TextNoEntry("roads.cbin", int64(s.offset(t, "roads", "roads[0].to")), "Road.to", "b")}
		}
		return r
	},
	"opens each file alone": func(t *testing.T, s snap, i int, files [][]byte) bindiff.Result {
		r, err := bindiff.Reference(s.p, s.values[i], files[i], binwire.Strict, s.held)
		return must(t, r, err)
	},
	"finds the keys of the good files in a damaged one": func(t *testing.T, s snap, i int, files [][]byte) bindiff.Result {
		r := honest(t, s, i, files)
		if r.Across && !strings.HasPrefix(r.Err, s.values[i].Name+".cbin") {
			alone, err := bindiff.Reference(s.p, s.values[i], files[i], binwire.Strict, s.held)
			return must(t, alone, err)
		}
		return r
	},
}

// offsetIn is a refusal text's offset.
var offsetIn = regexp.MustCompile(`: byte ([0-9]+):`)

// nextByte is the refusal text s with its offset one more.
func nextByte(s string) string {
	return offsetIn.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.Atoi(offsetIn.FindStringSubmatch(m)[1])
		return ": byte " + strconv.Itoa(n+1) + ":"
	})
}

// BINARY.md §6, DECISIONS 688 (ADR-0031 §5.2): Compare, given Snapshot's answers, finds no difference in a reader that gives them and one at least in each of snapshotFaults: another order of the files, another file named, another byte, a key that is there, no check across the snapshot at all.
func TestSnapshotFaults(t *testing.T) {
	all := snapsOf(t)
	differs := func(answers reader) int {
		var got, want []bindiff.Result
		ask := func(s snap, i int, files [][]byte) {
			g, w := answers(t, s, i, files), honest(t, s, i, files)
			w.Path = strconv.Itoa(len(want)) + ".cbin"
			g.Path = w.Path
			got, want = append(got, g), append(want, w)
		}
		for _, c := range acrossCases {
			ask(all[c.snap], all[c.snap].at(c.asked), all[c.snap].damaged(t, c.made))
		}
		ask(all["paths"], 0, all["paths"].files)
		d, err := bindiff.Compare(got, want)
		if err != nil {
			t.Fatal(err)
		}
		return len(d)
	}
	if n := differs(honest); n != 0 {
		t.Errorf("the reference differs from itself on %d requests", n)
	}
	for name, answers := range snapshotFaults {
		if differs(answers) == 0 {
			t.Errorf("no request tells a reader that %s", name)
		}
	}
}

// ADR-0031 §5.2: a snapshot's request names its value's file, then the others' in the values' order; one that is no path a line can carry, or a file too few, is ErrRequest.
func TestSnapshotRequest(t *testing.T) {
	s := snapsOf(t)["paths"].ref
	for i, want := range []bindiff.Request{{Value: "zones", Path: "0.cbin", With: "roads=1.cbin"}, {Value: "roads", Path: "1.cbin", With: "zones=0.cbin"}} {
		if got, err := s.Request(i, []string{"0.cbin", "1.cbin"}); err != nil || got != want {
			t.Errorf("value %d: %+v (%v), want %+v", i, got, err, want)
		}
	}
	for i, paths := range [][]string{{"0.cbin"}, {"0.cbin", ""}, {"0.cbin", "a b"}} {
		if _, err := s.Request(0, paths); !errors.Is(err, bindiff.ErrRequest) {
			t.Errorf("paths %d: %v, want ErrRequest", i, err)
		}
	}
	if _, err := s.Request(2, []string{"0.cbin", "1.cbin"}); !errors.Is(err, bindiff.ErrRequest) {
		t.Errorf("a value past the last: %v, want ErrRequest", err)
	}
}

// ADR-0031 §5.2: a snapshot's reference is made from files its reader accepts: one binwire refuses, one with a key another lacks, or one too few is ErrNotGood; so is asked of it a file a value.
func TestSnapshotNeedsGoodFiles(t *testing.T) {
	s := snapsOf(t)["paths"]
	short := [][]byte{s.files[0], s.files[1][:1]}
	cut := s.damaged(t, []damage{{"roads", "roads[1].from", "\x01z"}})
	for i, files := range [][][]byte{s.files[:1], short, cut} {
		if _, err := bindiff.NewSnapshot(s.p, s.values, files, s.held); !errors.Is(err, bindiff.ErrNotGood) {
			t.Errorf("files %d: %v, want ErrNotGood", i, err)
		}
	}
	if _, err := s.ref.Reference(0, s.files[:1]); !errors.Is(err, bindiff.ErrRequest) {
		t.Errorf("a file too few asked: %v, want ErrRequest", err)
	}
}

// chainedCases are snapshots of values keyed by refs into one of them, some of their files damaged: the refusal at the item path of file's rows, "" where a snapshot's reader accepts them all.
var chainedCases = []across{
	{name: "a list outside the snapshot, its chain's end inside", made: []damage{{"ports", "key 2", "coasl"}}, asked: "docks"},
	{"a list keyed by a ref whose key goes", "chained", []damage{{"ports", "key 0", "nerth"}}, "docks", "boats", "boats[1].port", "Boat.port", "north"},
	{"a target without the key its chain's end holds, before", "chained", []damage{{"boats", "key 1", "coast"}, {"boats", "boats[1].port", "\x05coast"}}, "boats", "quays", "quays[0].boat", "Quay.boat", "north"},
	{"a target without the key its chain's end holds, after", "chained", []damage{{"docks", "docks[0].tug", "\x05south"}}, "docks", "docks", "docks[0].tug", "Dock.tug", "south"},
	{"a key none holds", "chained", []damage{{"docks", "docks[0].boat", "\x05sauth"}}, "docks", "docks", "docks[0].boat", "Dock.boat", "sauth"},
	{"a key below a second list", "chained", []damage{{"routes", "routes[0].legs[1][0]", "\x05sauth"}}, "routes", "routes", "routes[0].legs[1][0]", "Route.legs[][]", "sauth"},
	{"a ref of a class a value that does not reload holds too", "chained", []damage{{"charts", "charts[0].at", "\x05sauth"}}, "charts", "charts", "charts[0].at", "Chart.at", "sauth"},
	{name: "a key none holds of a list outside the snapshot", made: []damage{{"quays", "quays[0].ship", "\x05coasl"}}, asked: "quays"},
}

// CODEGEN.md §5.8, §5.11, §8a.12 CBR-02, CBR-14, BINARY.md §6 (ADR-0031 §5.2): in a snapshot a ref is looked up in its own target where the snapshot reads that one, never in the value its chain ends at: one into a list no file of it holds is a key alone, whatever the chain's end holds; one into a list it reads is refused where that list lacks the key, though the chain's end has it.
func TestSnapshotChained(t *testing.T) {
	s := snapsOf(t)["chained"]
	for _, c := range chainedCases {
		files, i := s.damaged(t, c.made), s.at(c.asked)
		want, err := bindiff.Reference(s.p, s.values[i], files[i], binwire.Strict, s.held)
		if err != nil || !want.OK {
			t.Fatalf("%s: binwire refuses %s alone: %s (%v)", c.name, c.asked, want.Err, err)
		}
		if c.key != "" {
			want = bindiff.Result{Err: c.text(t, s, files), Across: true}
		}
		if got, err := s.ref.Reference(i, files); err != nil || got.Text() != want.Text() || got.Across != want.Across {
			t.Errorf("%s: %+v (%v), want %+v", c.name, got, err, want)
		}
	}
}
