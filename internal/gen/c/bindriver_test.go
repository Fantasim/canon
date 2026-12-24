package cgen_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/memo"
	"github.com/fantasim/canonlang/internal/value"
)

// driverMutants is how many seeded mutants of each good file a data driver reads (ADR-0031 §5.2).
const driverMutants = 64

// damaged are goods, the directed hostile set of each and its mutants; of shapeName, whose file is in several chunks of a hundred fields, the mutants alone.
func damaged(t *testing.T, name string, goods []asked) []asked {
	t.Helper()
	if name != shapeName {
		return slices.Concat(goods, hostile(t, goods, driverMutants))
	}
	out := slices.Clone(goods)
	for _, g := range goods {
		for i, m := range bindiff.Mutants(g.bytes, driverMutants) {
			out = append(out, asked{fmt.Sprintf("%s mutant %d", g.name, i), g.p, g.v, m.File})
		}
	}
	return out
}

// agree fails each file of sets on which the driver of its package, built any way of ds, does not print what binwire says, and logs how many it read.
func agree(t *testing.T, ds []driven, sets []corpus) {
	t.Helper()
	for _, d := range ds {
		each.Row(t, sets, func(c corpus) string { return d.name + " " + c.name }, func(t *testing.T, _ int, c corpus) {
			bad := c.disagreements(t, d.progs[c.name])
			for _, name := range slices.Sorted(maps.Keys(bad)) {
				t.Errorf("%s:\n%s", name, bad[name])
			}
		})
	}
	files, accepted := 0, 0
	for _, c := range sets {
		files += len(c.want)
		for _, r := range c.want {
			if r.OK {
				accepted++
			}
		}
	}
	t.Logf("%d files, %d of them accepted, by %d programs of each package", files, accepted, len(ds))
}

// CODEGEN.md §8a.12 CBS-01-CBS-10, BINARY.md §6, CONFORMANCE.md §9.2, DECISIONS 634, 638 (ADR-0031 §5.1, §5.2): the driver DriverSource writes for each data fixture, built by gcc and clang at -O2 and under -fsanitize=address,undefined, prints for the file canon build wrote of each value, its directed hostile set and driverMutants mutants of it what binwire.Verdict says in strict mode, holding what the C reader holds; DriverSource is deterministic.
func TestCBinDriver(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	sets := make([]corpus, len(readNames))
	for i, name := range readNames {
		sets[i] = b.corpus(t, name, damaged(t, name, b.good(t, name)))
	}
	agree(t, dataDrivers(t), sets)
}

// The packages of BINARY.md §11's vectors a data emit c reads, with the values it selects, and the vectors it reads no file of: rewards is a plain list (E8015), and flow holds a package function (E8013).
var (
	vectorValues = map[string]string{"coded": ", values: [badges, streams, awards]", "vec": ""}
	unreadable   = []string{"coded.rewards", "flow.statuses"}
)

var vectorsBuilt memo.Memo[*dataBuild]

// vectorsProject is the project of the vectors, whose fields hold no doc comment, with a data emit c in each package of vectorValues.
func vectorsProject(t *testing.T) *dataBuild {
	t.Helper()
	return vectorsBuilt.Get(t, "the vectors' build", func() *dataBuild {
		dir := fixture.Project(t, vectorsDir)
		files := map[string][]byte{"project.canon": fmt.Appendf(nil, oneProject, "vectors")}
		for _, name := range slices.Sorted(maps.Keys(vectorValues)) {
			src := name + "/" + name + ".canon"
			text, err := os.ReadFile(filepath.Join(dir, src))
			if err != nil {
				t.Fatal(err)
			}
			head, _, _ := strings.Cut(string(text), "\nemit ")
			files[src] = fmt.Appendf(nil, "%[1]s\nemit c { out: \"@out/c/%[2]s\", mode: data%[3]s }\nemit bin { out: \"@out/bin/%[2]s\" }\n", head, name, vectorValues[name])
		}
		writeInto(t, dir, files)
		return built(t, dir, diag.W1002.Def().Code)
	})
}

// BINARY.md §11, §6 (ADR-0031 §5.2): the drivers of the vectors' packages print for each vector and each hostile file kept beside them what binwire.Verdict says in strict mode; the files of no vector are left out but those of unreadable.
func TestCBinDriverVectors(t *testing.T) {
	t.Parallel()
	b := vectorsProject(t)
	names := slices.Sorted(maps.Keys(vectorValues))
	left := map[string]bool{}
	for _, dir := range []string{"", "hostile"} {
		files, err := filepath.Glob(filepath.Join(vectorsDir, dir, "*"+binExt))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			left[strings.Join(strings.Split(filepath.Base(f), ".")[:2], ".")] = true
		}
	}
	sets := make([]corpus, len(names))
	for i, name := range names {
		var asks []asked
		for _, g := range b.good(t, name) {
			if values := cEmit(g.p).Values; values != nil && !slices.Contains(values, g.v.Name) {
				continue
			}
			asks = append(append(asks, g), codedVectors(t, g)...)
			delete(left, g.name)
		}
		sets[i] = b.corpus(t, name, asks)
	}
	if got := slices.Sorted(maps.Keys(left)); !slices.Equal(got, unreadable) {
		t.Errorf("no file read of %v, want none of %v alone", got, unreadable)
	}
	agree(t, b.vectorDrivers(t, names), sets)
}

// vectorDrivers are the drivers of the vectors, built once per run; their sanitized objects hold no -g, whose directory would keep them out of the compile cache.
func (b *dataBuild) vectorDrivers(t *testing.T, names []string) []driven {
	t.Helper()
	return vectorsDriven.Get(t, "the vectors' drivers", func() []driven {
		flags := slices.DeleteFunc(slices.Clone(sanitized), func(f string) bool { return f == "-g" })
		return b.drivers(t, names, "vectors", compiled{flags, filepath.Join(kept, "vectors-sanitized")})
	})
}

// lines are the requests that open a snapshot with one of its files damaged, the others good, one a line, the file damaged in each and what the driver is to say of it: binwire's verdict on that file alone, or missed, the refusal of DECISIONS 688's case.
type lines struct {
	text   []string
	files  corpus
	at     []int
	missed []string
}

// snapshotLines are the requests of package name's snapshot: each value's good file, its directed hostile set and its mutants.
func (b *dataBuild) snapshotLines(t *testing.T, good opening) lines {
	t.Helper()
	dir, held := t.TempDir(), b.heldTogether(good)
	others := make([]string, len(good.files))
	for i, f := range good.files {
		others[i] = good.values[i].Name + "=" + dataFile(t, dir, i, f)
	}
	var out lines
	for i := range good.files {
		c := b.corpus(t, good.name, damaged(t, good.name, []asked{good.file(i)}))
		beside := slices.Delete(slices.Clone(others), i, i+1)
		for k, r := range c.reqs {
			out.text = append(out.text, strings.Join(slices.Concat([]string{r.Value, r.Path}, beside), " ")+"\n")
			out.at, out.missed = append(out.at, i), append(out.missed, missed(c.asks[k], c.want[k], held))
		}
		out.files.asks, out.files.want = append(out.files.asks, c.asks...), append(out.files.want, c.want...)
	}
	return out
}

// heldTogether is what the reader of o's package holds, and the keys of each value of the snapshot.
func (b *dataBuild) heldTogether(o opening) binwire.Held {
	held := heldBy(b.pkgs, o.p)
	for _, v := range o.values {
		var rows []value.Value
		switch x := v.V.(type) {
		case *value.Table:
			for _, r := range x.Entries {
				rows = append(rows, r)
			}
		case *value.List:
			rows = x.Elems
		default:
			continue
		}
		keys := map[string]bool{}
		for _, r := range rows {
			keys[wireKey(v, r.(*value.Record).Ident.Key.Text())] = true
		}
		held[o.p.Name+"."+v.Name] = keys
	}
	return held
}

// wireKey is the wire text a ref to v's row of key text carries: the text, or the wire or the code of the member it names.
func wireKey(v *ir.Value, text string) string {
	rec, ok := v.Type.Elem.Named.(*ir.Record)
	if !ok || v.Type.KeyedBy == nil {
		return text
	}
	key := slices.IndexFunc(rec.Fields, func(f *ir.Field) bool { return f.Name == v.Type.KeyedBy.Name })
	en, ok := rec.Fields[key].Type.Named.(*ir.Enum)
	if !ok {
		return text
	}
	i := slices.IndexFunc(en.Members, func(m *ir.EnumMember) bool { return m.Name == text })
	if en.JSONCodes {
		return strconv.FormatInt(en.Members[i].Code, 10)
	}
	return en.Members[i].Wire
}

// missed is the refusal of a by a reader that finds its refs in the good files beside it: `noEntry` where binwire, holding their keys, refuses the key it otherwise accepts (BINARY.md §6, DECISIONS 688); "" where it finds each.
func missed(a asked, want bindiff.Result, held binwire.Held) string {
	r, label := refusalOf(a, held), a.v.Name+binExt
	if r == nil || r.Text(label) == want.Err || r.Variant != "unknownValue" {
		return ""
	}
	site, key := r.Args[1].(string), r.Args[2].(string)
	return diag.E8154.TextNoEntry(label, r.Offset, site, key)
}

// standing is how many verdicts of a snapshot's driver are binwire's, and how many are DECISIONS 688's: a ref of the damaged file to a key a good one does not hold, or a ref of a good one to a key the damaged one lacks.
type standing struct{ same, own, other int }

// stand compares got, a driver's verdicts on l's requests, with what each is to be; any difference fails.
func (l lines) stand(t *testing.T, good opening, got []bindiff.Result) standing {
	t.Helper()
	marks := slices.Collect(maps.Values(missable(t, good)))
	var s standing
	for i, r := range got {
		want := l.files.want[i]
		label, _, _ := strings.Cut(r.Err, ": ")
		from := slices.IndexFunc(good.values, func(v *ir.Value) bool { return v.Name+binExt == label })
		switch {
		case from >= 0 && from != l.at[i]: // a good file, which binwire accepts
			if !slices.ContainsFunc(marks, func(m string) bool { return strings.Contains(r.Err, m) }) {
				t.Errorf("%s: another file is refused %q", l.files.asks[i].name, r.Err)
			}
			s.other++
			continue
		case l.missed[i] != "":
			want = bindiff.Result{Err: l.missed[i]}
			s.own++
		default:
			s.same++
		}
		if !bindiff.Agree(r, want) {
			t.Errorf("%s:\ndriver %.300s\nwant   %.300s", l.files.asks[i].name, r.Text(), want.Text())
		}
	}
	return s
}

// CODEGEN.md §8a.12 CBR-14, CBS-09, BINARY.md §6, DECISIONS 688, 774 (ADR-0031 §5.1, §5.2): the lines naming the files of a snapshot, one of them damaged, get from the driver binwire's verdict on that file, but where a ref across the snapshot misses its key, 688's case, counted apart: `noEntry` at the ref, whatever binwire, which accepts the key, says of the file.
func TestCBinDriverSnapshot(t *testing.T) {
	t.Parallel()
	b, ds := snapsProject(t), snapsDrivers(t)
	counts := make([][]standing, len(snapNames))
	each.Row(t, snapNames, func(name string) string { return name }, func(t *testing.T, i int, name string) {
		good := b.opening(t, name)
		l := b.snapshotLines(t, good)
		for _, d := range ds {
			r := ranOn(t, d.progs[name], strings.Join(l.text, ""))
			got, err := bindiff.Parse(strings.NewReader(r.out))
			if err != nil || r.code != 0 || len(got) != len(l.text) {
				t.Fatalf("%s: %d verdicts of %d files, exit %d: %v\n%s", d.name, len(got), len(l.text), r.code, err, r.err)
			}
			for k := range good.files {
				at := slices.Index(l.at, k)
				if l.missed[at] != "" || !got[at].OK {
					t.Errorf("%s: the good file of %s is refused: %q, %q", d.name, good.values[k].Name, l.missed[at], got[at].Err)
				}
			}
			counts[i] = append(counts[i], l.stand(t, good, got))
		}
	})
	var all standing
	for i, name := range snapNames {
		s := slices.Compact(counts[i])
		if len(s) != 1 {
			t.Fatalf("%s: the programs stand %+v", name, s)
		}
		t.Logf("%s, by %d programs: %+v", name, len(ds), s[0])
		all.own, all.other = all.own+s[0].own, all.other+s[0].other
	}
	if all.own == 0 || all.other == 0 {
		t.Errorf("688's case is met in %d damaged files and %d good ones, want both", all.own, all.other)
	}
}
