package gogen_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// The differential's project, its dump runtime, and its size.
const (
	diffSrc      = "testdata/bindata/diff/src"
	diffDumpRT   = "testdata/bindata/diff/dumprt/dumprt.go"
	diffRankTest = "testdata/bindata/diff/rank_test.go"
	diffMutants  = 400
	diffShown    = 12
	diffContext  = 80
	diffWidth    = 300
	diffSchema   = "schema.json"
)

// diffFarLists are lib's keyed lists its own classes ref none of: a ref of this package's class into one is a key, resolved by no getter and looked up nowhere.
var diffFarLists = []string{"sites", "farSpots", "farPins"}

// diffPackages are the project's packages with a data emit.
var diffPackages = []string{"all", "use", "def", "toll", "path", "counts", "arms"}

// diffFile is a file the differential reads as the value name: how it was made, and its bytes.
type diffFile struct {
	value, name string
	file        []byte
}

// differential is one data emit's generated reader, built with its dump, beside binwire: held is what it holds (bindiff.HeldOf), which heldOf widens per value read (chainHeld) and listOf with the keys of the owners' keyed lists (ownerLists), owned how many files a ref into one was refused in.
type differential struct {
	p     *ir.Package
	pkgs  []*ir.Package
	pl    *ir.GoNamePlan
	held  binwire.Held
	owned int
	cmd   func() *exec.Cmd
	vals  map[string]*ir.Value
	sets  map[string][2]binwire.Held // heldOf and listOf per value, found once
}

// heldOf is what the reader of value holds as it reads that value's file (chainHeld).
func (d *differential) heldOf(value string) binwire.Held { return d.heldSets(value)[0] }

// listOf is heldOf with the keys of the owners' keyed lists (ownerLists).
func (d *differential) listOf(value string) binwire.Held { return d.heldSets(value)[1] }

// heldSets are heldOf and listOf of value, found once per value.
func (d *differential) heldSets(value string) [2]binwire.Held {
	if s, ok := d.sets[value]; ok {
		return s
	}
	held := chainHeld(d.p, d.pkgs, d.pl, d.held, d.vals[value])
	s := [2]binwire.Held{held, ownerLists(d.p, d.pkgs, d.pl, held)}
	d.sets[value] = s
	return s
}

// newDifferential builds the driver of package pkg's data emit in the module of d.
func newDifferential(t *testing.T, d *dataBuild, pkg string) *differential {
	t.Helper()
	p := d.pkgs[pkg]
	var e *ir.Emit
	for _, x := range p.Emits {
		if x.Target == ir.TargetGo {
			e = x
		}
	}
	dump := newDumper(t, p, e)
	schema, err := json.Marshal(dump.schema)
	if err != nil {
		t.Fatal(err)
	}
	dir := writeModule(t, mergeData(d.files, map[string][]byte{"drv/main.go": []byte(dump.source()), "dumprt/dumprt.go": readText(t, diffDumpRT), diffSchema: schema}), "", "", nil)
	exe := filepath.Join(dir, binReadExe)
	run(t, dir, exec.Command("go", "vet", "./..."))
	run(t, dir, exec.Command("go", "build", "-o", exe, "./drv"))
	var pkgs []*ir.Package
	for _, name := range slices.Sorted(maps.Keys(d.pkgs)) {
		pkgs = append(pkgs, d.pkgs[name])
	}
	out := &differential{p: p, pkgs: pkgs, pl: dump.pl, held: bindiff.HeldOf(pkgs, p, e), vals: map[string]*ir.Value{}, sets: map[string][2]binwire.Held{}}
	out.cmd = func() *exec.Cmd { return exec.Command(exe, filepath.Join(dir, diffSchema)) }
	for _, v := range p.Values {
		out.vals[v.Name] = v
	}
	return out
}

// compare reads each file through the generated reader and requires the expected verdict: the same dump through the public getters, every one of them called, or the same refusal text (D-GOBINAGREE); it is how many were accepted.
func (d *differential) compare(t *testing.T, files []diffFile) int {
	t.Helper()
	dir := t.TempDir()
	reqs, want := make([]bindiff.Request, len(files)), make([]bindiff.Result, len(files))
	names, accepted := map[string]string{}, 0
	for i, f := range files {
		path := filepath.Join(dir, fmt.Sprintf("%06d.cbin", i))
		if err := os.WriteFile(path, f.file, dataFilePerm); err != nil {
			t.Fatal(err)
		}
		r, owned := d.expected(t, f)
		if owned {
			d.owned++
		}
		if r.OK {
			accepted++
		}
		r.Err = strings.ReplaceAll(r.Err, "\n", escapedLine)
		r.Path = path
		reqs[i], want[i], names[path] = bindiff.Request{Value: f.value, Path: path}, r, f.value+" "+f.name
	}
	got, err := bindiff.Run(d.cmd(), reqs)
	if err != nil {
		t.Fatal(err)
	}
	diffs, err := bindiff.Compare(got, want)
	if err != nil {
		t.Fatal(err)
	}
	for i, x := range diffs {
		if i == diffShown {
			t.Errorf("and %d more of %d files", len(diffs)-i, len(files))
			break
		}
		got, want := differing(x.Got, x.Want)
		t.Errorf("%s: the Go reader says\n%s\nbinwire\n%s", names[x.Path], got, want)
	}
	return accepted
}

// chainHeld is held, for the reader of read's file, with each keyed list keyed by a ref ending in a table's closed id, under that table's keys, of the packages p imports and of p itself: a ref into it is held as the id, so a reader refuses a key naming no entry of the table (`unknownValue`): the held check applies to a chain's leaf (DECISIONS 689; owed 121). It leaves out a list of p whose key column the reader looks such a ref up in as read's rows are read (ir.RefCheck: read's own, or another @reload value through the snapshot): there Go judges the key only as that column holds it, comparing its wire text until the row naming it is refused, as binwire judges it (binwires.go). binwire judges only the ref's own target until BIN-HELDCHAIN, which removes this.
func chainHeld(p *ir.Package, pkgs []*ir.Package, pl *ir.GoNamePlan, held binwire.Held, read *ir.Value) binwire.Held {
	out := maps.Clone(held)
	for _, q := range pkgs {
		for _, v := range q.Values {
			rec, ok := ir.GoRootClass(v).(*ir.Record)
			if !ok || v.Type.KeyedBy == nil || !slices.Contains(importNames(p), q.Name) && (q != p || lookedUp(pl, q.Name, v, read)) {
				continue
			}
			i := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == v.Type.KeyedBy.Name })
			if rec.Fields[i].Type.Kind != types.Ref {
				continue
			}
			leaf := ir.RefLeaf(rec.Fields[i].Type)
			if keys, ok := held[leaf.Ref.Pkg+"."+leaf.Ref.Value]; ok {
				out[q.Name+"."+v.Name] = keys
			}
		}
	}
	return out
}

// lookedUp reports a keyed list v of package pkg, the reader's, whose key column the reader of read's file looks a ref into v up in, as the class of read's rows checks it (ir.RefCheck): read's own file, or v's through the snapshot; a ref into v read in any other file is parsed as v's chain's closed id.
func lookedUp(pl *ir.GoNamePlan, pkg string, v, read *ir.Value) bool {
	check, _ := pl.RefCheck(&ir.RefTarget{Coll: types.CollLet, Pkg: pkg, Value: v.Name, Keyed: true}, ir.GoRootClass(read))
	return check == ir.GoRefSnapshot || check != ir.GoRefUnchecked && v == read
}

// ownerLists is held with each keyed list of another package that a class p reads of that package refs, under the list's own keys: the owner's hook resolves such a ref (ir.OwnerChecks), so a Go reader refuses a key the list lacks (CODEGEN.md §2.8, §5.9).
func ownerLists(p *ir.Package, pkgs []*ir.Package, pl *ir.GoNamePlan, held binwire.Held) binwire.Held {
	out := maps.Clone(held)
	if out == nil {
		out = binwire.Held{}
	}
	for _, q := range pkgs {
		for _, v := range q.Values {
			l, ok := v.V.(*value.List)
			if !ok || v.Type.KeyedBy == nil || !slices.Contains(importNames(p), q.Name) || slices.Contains(diffFarLists, v.Name) {
				continue
			}
			if !pl.OwnerChecks(ir.TypeRef{Kind: types.Ref, Ref: &ir.RefTarget{Coll: types.CollLet, Pkg: q.Name, Value: v.Name, Keyed: true}}, q.Name) {
				continue
			}
			keys := map[string]bool{}
			for _, x := range l.Elems {
				keys[keyTextOf(x.(*value.Record), v.Type.KeyedBy.Name)] = true
			}
			out[q.Name+"."+v.Name] = keys
		}
	}
	return out
}

// keyTextOf is the wire text of the key of a keyed list's element r, its field named name (WIRE.md §5.9).
func keyTextOf(r *value.Record, name string) string {
	at := slices.IndexFunc(r.T.(*types.RecordType).Fields, func(f *types.Field) bool { return f.Name == name })
	if k, ok := r.Fields[at].(*value.Ref); ok {
		return k.Key.Text()
	}
	text, _ := wire.KeyText(r.Fields[at])
	return text
}

// expected is the verdict the Go reader must give on f: binwire.Verdict's, but where a ref its owner's hook resolves names a key its owner's keyed list lacks, which the reader refuses as it reads the ref, `noEntry` (CODEGEN.md §2.8, §5.9; a ruling binwire has no list to apply). That refusal is computed, never read off the Go reader: it is what binwire says holding those lists, its `unknownValue` reworded. It reports whether the two differ.
func (d *differential) expected(t *testing.T, f diffFile) (bindiff.Result, bool) {
	t.Helper()
	plain, err := bindiff.Reference(d.p, d.vals[f.value], f.file, binwire.Strict, d.heldOf(f.value))
	if err != nil {
		t.Fatalf("%s: %v", f.name, err)
	}
	owner, err := bindiff.Reference(d.p, d.vals[f.value], f.file, binwire.Strict, d.listOf(f.value))
	if err != nil {
		t.Fatalf("%s: %v", f.name, err)
	}
	if owner.Text() == plain.Text() {
		return plain, false
	}
	if words, tail := keyWords("unknownValue"); !strings.HasSuffix(owner.Err, tail) || !strings.Contains(owner.Err, words) {
		t.Fatalf("%s: holding the owners' lists, binwire says %s, not unknownValue", f.name, owner.Text())
	}
	owner.Err = ownerRefusal(owner.Err)
	return owner, true
}

// ownerRefusal is the Go reader's `noEntry` at the ref where binwire, holding the owner's list, says `unknownValue`.
func ownerRefusal(unknown string) string {
	words, tail := keyWords("unknownValue")
	entryWords, entryTail := keyWords("noEntry")
	return strings.Replace(strings.TrimSuffix(unknown, tail), words, entryWords, 1) + entryTail
}

// keyWords are the words of E8154's variant named name between its site and its key, and after its key, as the registry writes them.
func keyWords(name string) (between, after string) {
	for _, v := range diag.E8154.Def().Variants {
		if v.Name == name {
			_, rest, _ := strings.Cut(v.Template, "{site}")
			between, after, _ = strings.Cut(rest, "{key}")
		}
	}
	return between, after
}

// differing are a and b from a little before their first difference, cut short.
func differing(a, b string) (string, string) {
	at := 0
	for at < len(a) && at < len(b) && a[at] == b[at] {
		at++
	}
	from := max(0, at-diffContext)
	cut := func(s string) string { return fmt.Sprintf("%.*s", diffWidth, s[from:]) }
	return cut(a), cut(b)
}

// hostileFiles are bv's file, its directed hostile set, n seeded mutants, and one file per byte of its chunks set to each of three other values: each key, ordinal and count faulted where it stands.
func hostileFiles(t *testing.T, bv binValue, n int) []diffFile {
	t.Helper()
	name := bv.v.Name
	out := []diffFile{{name, "as built", bv.file}}
	cases, err := bindiff.Hostile(bv.file, bv.p, bv.v, nil)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	for _, c := range cases {
		if c.Mode == binwire.Strict {
			out = append(out, diffFile{name, c.Name, c.File})
		}
	}
	for i, m := range bindiff.Mutants(bv.file, n) {
		out = append(out, diffFile{name, fmt.Sprintf("mutant %d %v", i, m.Ops), m.File})
	}
	for at := layoutOf(bv.file).h; at < len(bv.file); at++ {
		for _, x := range []byte{bv.file[at] ^ 1, bv.file[at] + 1, 'z'} {
			out = append(out, diffFile{name, fmt.Sprintf("byte %d set to %d", at, x), sealed(bv.file, setByte(at, x))})
		}
	}
	return out
}

// D-GOBINAGREE, BINARY.md §6 (BIN-24, BIN-26), §6.5, CODEGEN.md §5.9 (ADR-0028 §7 D16): every value of a project holding each form a data reader reads, at each position (own and another package's classes, held ids, codes, defines, lookups over another package's ids), read through its generated reader: its file, its directed hostile set and seeded mutants get binwire.Verdict's verdict, the dump through the public getters equal, or the refusal's text, byte for byte.
func TestBinDifferential(t *testing.T) {
	d := buildDataDir(t, diffSrc)
	for _, pkg := range diffPackages {
		t.Run(pkg, func(t *testing.T) {
			x := newDifferential(t, d, pkg)
			for _, v := range x.p.Values {
				if n := x.compare(t, hostileFiles(t, d.value(t, pkg, v.Name), diffMutants)); n == 0 {
					t.Errorf("%s: no file was accepted", v.Name)
				}
			}
			if (x.owned > 0) != slices.Contains([]string{"all", "use", "counts", "arms"}, pkg) {
				t.Errorf("%d files refused for an owner's list", x.owned)
			}
		})
	}
}

// BINARY.md §5.5: a key column of a @codes enum is ordered by ordinal, not by code, so a reader ranks a key by a table built once per enum, this package's enumRank_<E> and another's rank<Pkg><E>, and searches no members list per comparison; the differential's elems and grades are keyed by enums whose codes are not in declaration order.
func TestBinCodesRankedOnce(t *testing.T) {
	d := buildDataDir(t, diffSrc)
	dir := writeModule(t, d.files, "go/all", diffRankTest, nil)
	run(t, dir, exec.Command("go", "test", "-race", "-count=1", "./go/all"))
	src := string(d.files["go/all/all.gen.go"])
	for _, want := range []string{"var enumRank_Element = sync.OnceValue(", "var rankLibGrade = sync.OnceValue(", "rt.BinCompare(int64(enumRank_Element().Of(self.rows[row].e)), int64(enumRank_Element().Of(key)))"} {
		if !strings.Contains(src, want) {
			t.Errorf("all.gen.go holds no %s", want)
		}
	}
	if strings.Contains(src, "enumRank_Flag") {
		t.Error("all.gen.go ranks Flag, whose order nothing compares")
	}
	if strings.Contains(src, "slices.Index(") {
		t.Error("all.gen.go searches a members list for a key's ordinal")
	}
}

// BINARY.md §5.5, §6.3, CODEGEN.md §5.8: a ref through a let path names a collection inside a record value, whose file has no key column, so it is read as a key and looked up nowhere, coded (h) or a String (s): the good file is accepted, and so is one whose pick names no row; a code no badge holds is still `unknownValue`. A ref into the file's own keyed list keyed by a coded ref (peers) is looked up by its code and refused naming the entry's key. Each verdict is binwire.Verdict's, the dump or the text.
func TestBinLetPathSelfRefs(t *testing.T) {
	d := buildDataDir(t, diffSrc)
	x := newDifferential(t, d, "path")
	for _, c := range []struct {
		value, label string
		off          int
		to, variant  string
		text         string
	}{
		{"h", "h.pick", 0, "\x02", "", ""},
		{"h", "h.pick", 0, "\x09", "", ""},
		{"h", "h.pick", 0, "\x05", "unknownValue", "Holder.pick: unknown value 5"},
		{"s", "s.pick", 1, "zzz", "", ""},
		{"peers", "peers[0].peer", 0, "\x02", "noEntry", "Peer.peer: no entry veteran"},
	} {
		bv := d.value(t, "path", c.value)
		bad := sealed(bv.file, replaceAt(bv.itemAt(t, c.label)+c.off, c.to))
		want, variant := dataVerdict(t, bv, c.value, bad, x.heldOf(c.value))
		if variant != c.variant || !strings.Contains(want, c.text) {
			t.Errorf("%s of %q: binwire says %q (%s), want %s %s", c.label, c.to, want, variant, c.variant, c.text)
		}
		accepted := 1
		if c.variant == "" {
			accepted++
		}
		if n := x.compare(t, []diffFile{{c.value, "as built", bv.file}, {c.value, c.label, bad}}); n != accepted {
			t.Errorf("%s of %q: %d files accepted, want %d", c.label, c.to, n, accepted)
		}
	}
}

// CODEGEN.md §2.8, §5.9, BINARY.md §6.3 (the ruling on GO-BIN-READ's gap 1): a ref inside another package's class is resolved by that package's hook, so the reader refuses a key its keyed list lacks as it reads the ref, `noEntry` at the ref's first byte, at every position a ref stands; binwire accepts each of these files, and before the ruling so did the reader, whose key getter then read a missing element and panicked. The same key in a ref of this package's own class, which no getter resolves, is accepted and read back.
func TestBinOwnerRefs(t *testing.T) {
	d := buildDataDir(t, diffSrc)
	x := newDifferential(t, d, "use")
	_, tail := keyWords("noEntry")
	for _, c := range []struct {
		value, label string
		off          int
		to, refusal  string
	}{
		{"links", "links[0].n", 0, "\x08", "lib.Links.n: no entry 4"},
		{"links", "links[0].t", 0, "\x00", "lib.Links.t: no entry loud"},
		{"links", "links[0].g", 0, "\x00", "lib.Links.g: no entry low"},
		{"links", "links[0].o", 1, "z", "lib.Links.o: no entry zere"},
		{"links", "links[0].l[1]", 1, "z", "lib.Links.l[]: no entry zere"},
		{"links", "links[0].ol[0]", 1, "z", "lib.Links.ol[]: no entry zere"},
		{"links", "links[0].oe[1]", 1, "z", "lib.Links.oe[]: no entry zhere"},
		{"links", "links[0].nn[0][0]", 1, "z", "lib.Links.nn[][]: no entry zere"},
		{"links", "links[0].mk{key}", 1, "z", "lib.Links.mk{key}: no entry zhere"},
		{"links", "links[0].mv[0]", 1, "z", "lib.Links.mv{value}: no entry zere"},
		{"links", "links[0].mo[0]", 1, "z", "lib.Links.mo{value}: no entry zhere"},
		{"links", "links[0].u", 2, "z", "lib.Links.u: no entry zere"},
		{"links", "links[0].us[2]", 2, "z", "lib.Links.us[]: no entry zhere"},
		{"links", "links[0].d", 2, "z", "lib.Links.d: no entry zhere"},
		{"links", "links[0].v.p", 1, "z", "lib.Stop.at.p: no entry zere"},
		{"links", "links[0].$first", 1, "z", "lib.Links.$first: no entry zhere"},
		{"links", "links[0].$many[0]", 1, "z", "lib.Links.$many[]: no entry zhere"},
		{"links", "links[0].$per[0]", 1, "z", "lib.Links.$per(): no entry zhere"},
		{"links", "links[0].$each[1][0]", 1, "z", "lib.Links.$each()[]: no entry zhere"},
		{"tagged", "tagged[0].place", 1, "z", "lib.Tagged.place: no entry zere"},
		{"stands", "stands[0].s", 1, "low", ""},
		{"stands", "stands[0].p", 0, "\x02", "lib.Stand.p: no entry silver"},
		{"directs", "directs[0].d", 2, "z", "Direct.d: no entry zere"},
		{"owns", "owns[0].p", 0, "\x02", ""},
	} {
		bv := d.value(t, "use", c.value)
		f := diffFile{c.value, c.label, sealed(bv.file, replaceAt(bv.itemAt(t, c.label)+c.off, c.to))}
		if text, variant := dataVerdict(t, bv, c.value, f.file, x.heldOf(c.value)); variant != "" {
			t.Errorf("%s: binwire says %s: the case refuses elsewhere", c.label, text)
		}
		want, owned := x.expected(t, f)
		if owned != (c.refusal != "") || owned && !strings.HasSuffix(want.Err, ": "+c.refusal+tail) {
			t.Errorf("%s: the reader is to say %s, the case wants %q", c.label, want.Text(), c.refusal)
		}
		x.compare(t, []diffFile{f})
	}
}
