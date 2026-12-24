package cgen_test

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/types"
)

// lines are the requests that open a snapshot with one or two of its files damaged, the others good, one a line, what each is called, and what the driver is to say of it, whole.
type lines struct {
	text, names []string
	want        []bindiff.Result
	standing
}

// standing is how many verdicts of a snapshot's driver are binwire's on the damaged file alone, and how many are DECISIONS 688's: a ref of the damaged file to a key a good one does not hold, or a ref of a good one to a key the damaged one lacks.
type standing struct{ same, own, other int }

// snapshotLines are the requests of package name's snapshot: each value's good file, its directed hostile set and its mutants, then two files damaged at once.
func (b *dataBuild) snapshotLines(t *testing.T, name string) lines {
	t.Helper()
	dir, s := t.TempDir(), b.together(t, name)
	good := make([]string, len(s.files))
	for i, f := range s.files {
		good[i] = dataFile(t, dir, i, f)
	}
	var out lines
	for i := range s.files {
		g := s.file(i)
		asks := damaged(t, name, []asked{g})
		if path, ok := townOf[g.name]; ok {
			asks = append(asks, asked{g.name + " naming a key a driver escapes", g.p, g.v, changed(t, g, []change{{path, 0, text(escapedKey)}})})
		}
		c := b.corpus(t, name, asks)
		for k, r := range c.reqs {
			out.add(c.asks[k].name, s.line(i, good, map[int]string{i: r.Path}), s.told(t, i, c.asks[k], c.want[k], &out.standing))
		}
	}
	s.pairs(t, good, &out)
	return out
}

// escapedKey is a key no table holds, of every character a driver's line escapes.
const escapedKey = "\\\n\r"

// townOf is where a file names a key by its text: the roads' ref across the snapshot, which `noEntry` quotes, and the places' ref to a table no snapshot opens, which binwire's own refusal quotes.
var townOf = map[string]string{"paths.roads": "roads[0].from", "snaps.places": "places[0].town"}

func (l *lines) add(name, text string, want bindiff.Result) {
	l.names, l.text, l.want = append(l.names, name), append(l.text, text), append(l.want, want)
}

// line is the request of value i, the files those at good but for the damaged ones.
func (s snapshotKeys) line(i int, good []string, bad map[int]string) string {
	path := func(k int) string { return cmp.Or(bad[k], good[k]) }
	var b strings.Builder
	b.WriteString(s.values[i].Name + " " + path(i))
	for k, v := range s.values {
		if k != i {
			b.WriteString(" " + v.Name + "=" + path(k))
		}
	}
	return b.String() + "\n"
}

// pairs adds to l the snapshots of which two neighbours are damaged, both in their heads or both in their rows, where the first is refused, or the first in its rows and the second in its head, where the second is: each head comes before any row.
func (s snapshotKeys) pairs(t *testing.T, good []string, l *lines) {
	t.Helper()
	dir, heads, rows := t.TempDir(), make([]asked, len(s.files)), make([]asked, len(s.files))
	turned := func(i, at int, what string) asked {
		a := s.file(i)
		a.bytes, a.name = slices.Clone(a.bytes), a.name+what
		a.bytes[at] ^= 1
		return a
	}
	for i, f := range s.files {
		heads[i], rows[i] = turned(i, rowCountAt, " head"), turned(i, word32(f, headSizeAt), " rows")
	}
	for i := range len(s.files) - 1 {
		for k, p := range []struct{ first, second, told asked }{{heads[i], heads[i+1], heads[i]}, {rows[i], rows[i+1], rows[i]}, {rows[i], heads[i+1], heads[i+1]}} {
			at := 2 * (3*i + k)
			bad := map[int]string{i: dataFile(t, dir, at, p.first.bytes), i + 1: dataFile(t, dir, at+1, p.second.bytes)}
			l.add(p.first.name+", "+p.second.name, s.line(i, good, bad), bindiff.Result{Err: s.refused(p.told, s.alone)})
		}
	}
}

// snapshotKeys is an opening of good files, what its package's reader holds with none of them open, and what it holds with all: the keys of each value too.
type snapshotKeys struct {
	opening
	alone, held binwire.Held
}

// together is package name's snapshot of good files, and its keys.
func (b *dataBuild) together(t *testing.T, name string) snapshotKeys {
	t.Helper()
	o := b.opening(t, name)
	s := snapshotKeys{opening: o, alone: heldBy(b.pkgs, o.p), held: heldBy(b.pkgs, o.p)}
	for i, v := range o.values {
		if ir.IsContainer(v) {
			s.held[name+"."+v.Name] = headKeys(v, o.files[i])
		}
	}
	return s
}

// told is what the snapshot is to say of a in place of value i's file, the others good, alone being what binwire says of a by itself: the head of a is judged before any row; then the rows of each file in the values' order, a's at its turn, each with the keys the others' heads hold, a's too; the first refusal is the whole answer (CBR-14, DECISIONS 688).
func (s snapshotKeys) told(t *testing.T, i int, a asked, alone bindiff.Result, n *standing) bindiff.Result {
	t.Helper()
	if s.headRefused(a) {
		n.same++
		return alone
	}
	held := maps.Clone(s.held)
	if name := s.p.Name + "." + a.v.Name; ir.IsContainer(a.v) {
		held[name] = headKeys(a.v, a.bytes)
	}
	for k := range s.files {
		f, count := s.file(k), &n.other
		if k == i {
			f, count = a, &n.own
		}
		switch text := s.refused(f, held); {
		case text == "":
		case k == i && text == alone.Err:
			n.same++
			return alone
		default:
			*count++
			return bindiff.Result{Err: text}
		}
	}
	n.same++
	return alone
}

// headRefused reports whether a's head is what refuses it: it is still refused, the same way, with its first chunk's first byte turned, which every reader meets after the head.
func (s snapshotKeys) headRefused(a asked) bool {
	r := refusalOf(a, s.alone)
	if r == nil || len(a.bytes) < binwire.MinHeadBytes {
		return r != nil
	}
	h := word32(a.bytes, headSizeAt)
	if h >= len(a.bytes) {
		return true
	}
	a.bytes = slices.Clone(a.bytes)
	a.bytes[h] ^= 1
	turned := refusalOf(a, s.alone)
	return turned != nil && turned.Variant != "chunkChecksum"
}

// refused is the text, as a driver prints it, with which a reader that finds its refs among held refuses f, "" for none: binwire's, but `noEntry` where it is held that lacks the key, which binwire alone accepts (BINARY.md §6, DECISIONS 688).
func (s snapshotKeys) refused(f asked, held binwire.Held) string {
	r, label := refusalOf(f, held), f.v.Name+binExt
	if r == nil {
		return ""
	}
	if alone := refusalOf(f, s.alone); r.Variant != "unknownValue" || alone != nil && alone.Text(label) == r.Text(label) {
		return bindiff.EscapeErr(r.Text(label))
	}
	return bindiff.EscapeErr(diag.E8154.TextNoEntry(label, r.Offset, r.Args[1].(string), r.Args[2].(string)))
}

// headKeys are the keys a file of v whose head is good holds, each as the wire text a ref to it carries: its key column's (BINARY.md §5.5), but a coded table's, every one of its id block, which its head is refused without.
func headKeys(v *ir.Value, file []byte) map[string]bool {
	out, rows := map[string]bool{}, word32(file, rowCountAt)
	at := align8(schemaText+int(binary.LittleEndian.Uint16(file[schemaAt:]))) + keyBytes*((rows+binwire.ChunkRows-1)/binwire.ChunkRows)
	leaf := columnKey(v)
	switch {
	case leaf.Coded != nil:
		for i := range rows {
			code := int64(binary.LittleEndian.Uint64(file[at+keyBytes*i:]))
			out[leaf.Coded.Keys[slices.Index(leaf.Coded.Codes, code)]] = true
		}
	case leaf.Kind == types.Int:
		for i := range rows {
			out[strconv.FormatInt(int64(binary.LittleEndian.Uint64(file[at+keyBytes*i:])), 10)] = true
		}
	case leaf.Kind == types.Enum:
		for i := range rows {
			en := leaf.Named.(*ir.Enum)
			m := en.Members[word32(file, at+wordBytes*i)]
			key := m.Wire
			if en.JSONCodes {
				key = strconv.FormatInt(m.Code, 10)
			}
			out[key] = true
		}
	default:
		for i, from := 0, 0; i < rows; i++ {
			end := word32(file, at+wordBytes*i)
			out[string(file[at+wordBytes*rows+from:at+wordBytes*rows+end])] = true
			from = end
		}
	}
	return out
}

// columnKey is the type of the keys v's key column holds: a table's own ids, a keyed list's key field, a ref's at the end of its chain; its Coded is the id block whose codes stand for them.
func columnKey(v *ir.Value) ir.TypeRef {
	if v.Type.KeyedBy == nil {
		return ir.TypeRef{Kind: types.String, Coded: v.Type.Coded}
	}
	fields := v.Type.Elem.Named.(*ir.Record).Fields
	t := fields[slices.IndexFunc(fields, func(f *ir.Field) bool { return f.Name == v.Type.KeyedBy.Name })].Type
	if t.Kind != types.Ref {
		return t
	}
	leaf := ir.RefLeaf(t)
	if leaf.Coded != nil {
		return leaf
	}
	return *leaf.Key
}

// differences says how prog, told the fault named, 0 for none, differs from what l wants of it, a line each.
func (l lines) differences(t *testing.T, prog string, fault int) []string {
	t.Helper()
	r := ranIn(t, []string{faultEnv + "=" + strconv.Itoa(fault)}, prog, strings.Join(l.text, ""))
	got, err := bindiff.Parse(strings.NewReader(r.out))
	if err != nil || r.code != 0 || len(got) != len(l.text) {
		t.Fatalf("%s: %d verdicts of %d files, exit %d: %v\n%s", prog, len(got), len(l.text), r.code, err, r.err)
	}
	var out []string
	for i, r := range got {
		if !bindiff.Agree(r, l.want[i]) {
			out = append(out, fmt.Sprintf("%s:\ndriver %.300s\nwant   %.300s", l.names[i], r.Text(), l.want[i].Text()))
		}
	}
	return out
}

// CODEGEN.md §8a.12 CBR-14, CBS-09, BINARY.md §6, DECISIONS 688, 774 (ADR-0031 §5.1, §5.2): the lines naming the files of a snapshot, one of them damaged, get from the driver the refusal of the first of them a reader in the order of their heads, then of their rows, refuses, its text whole: binwire's on the damaged file, or, where a ref across the snapshot misses its key, 688's case, `noEntry` at the ref, in the damaged file or in a good one before its turn or after; and the damaged file's dump where none is.
func TestCBinDriverSnapshot(t *testing.T) {
	t.Parallel()
	b, ds := snapsProject(t), snapsDrivers(t)
	met := make([]standing, len(snapNames))
	each.Row(t, snapNames, func(name string) string { return name }, func(t *testing.T, i int, name string) {
		l := b.snapshotLines(t, name)
		for k, file := range l.names {
			if !strings.Contains(file, " ") && !l.want[k].OK {
				t.Errorf("the good file of %s is refused: %s", file, l.want[k].Err)
			}
		}
		for _, d := range ds {
			for _, bad := range l.differences(t, d.progs[name], 0) {
				t.Errorf("%s: %s", d.name, bad)
			}
		}
		met[i] = l.standing
		t.Logf("by %d programs: %+v", len(ds), l.standing)
	})
	for _, s := range met[1:] {
		met[0].own, met[0].other = met[0].own+s.own, met[0].other+s.other
	}
	if met[0].own == 0 || met[0].other == 0 {
		t.Errorf("688's case is met in %d damaged files and %d good ones, want both", met[0].own, met[0].other)
	}
}

// CODEGEN.md §8a.12 CBR-14 (R7): a reader that checks the files of a snapshot in another order, its rows or its heads from the last value to the first, or its rows two by two, or that names another file than the one it refuses, does not say on every damaged file what it is to.
func TestCBinDriverSnapshotOrder(t *testing.T) {
	t.Parallel()
	b := snapsProject(t)
	source, fn := string(b.c[snapsName+"/"+snapsName+".gen.c"]), snapsName+"_d_check_files"
	rows := regexp.MustCompile(`if \(!`+snapsName+`_d_rows_\w+\(.*;`).FindAllString(source, -1)
	heads := regexp.MustCompile(`if \(!`+snapsName+`_d_head_\w+\(.*;`).FindAllString(source, -1)
	last, turned, headsLast := slices.Clone(rows), slices.Clone(rows), slices.Clone(heads)
	slices.Reverse(last)
	slices.Reverse(headsLast)
	for i := 0; i+1 < len(turned); i += 2 {
		turned[i], turned[i+1] = turned[i+1], turned[i]
	}
	named := regexp.MustCompile(`\d+u\);`).ReplaceAllString(strings.Join(rows, "\n"), "0u);")
	var faults []misread
	for _, order := range [][]string{slices.Concat(heads, last), slices.Concat(heads, turned), slices.Concat(headsLast, rows), append(slices.Clone(heads), named)} {
		faults = append(faults, misread{fn: fn, does: strings.Join(append(order, "return true;"), "\n")})
	}
	l, prog := b.snapshotLines(t, snapsName), snapsDrivers(t)[0].faulty(t, b, snapsName, faults)
	if bad := l.differences(t, prog, 0); len(bad) != 0 {
		t.Errorf("without a fault it differs: %q", bad)
	}
	for i, f := range faults {
		bad := l.differences(t, prog, i+1)
		if len(bad) == 0 {
			t.Errorf("the driver says what it is to of a reader that does %s", f.does)
		}
		t.Logf("fault %d differs on %d files of %d", i+1, len(bad), len(l.text))
	}
}
