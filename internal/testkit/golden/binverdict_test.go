package golden

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/types"
)

// The lines of expected/verdicts.txt (CONFORMANCE.md §9.3, ADR-0028 §9.8).
const (
	verdictMark  = "== "
	heldMark     = "held="
	tsMark       = "TS: "
	okLine       = "OK"
	errMark      = "ERR "
	heldSep      = ","
	fieldSep     = " "
	lineBreak    = "\n"
	hostileFmt   = "%s/%s.%s.%s" + types.BinaryDataExt
	goodFmt      = "expected/%s"
	valueFmt     = "%s.%s"
	tieMark      = ".tie."
	depthVariant = "depth"
	variantSep   = "/"
	// heldFieldCount is the fields of a `==` line after its mark: path, value and held.
	heldFieldCount = 3
	heldAt         = 2
)

// TestMain removes the directory the readers are built in when the tests end.
func TestMain(m *testing.M) {
	code := m.Run()
	if binWork != "" {
		os.RemoveAll(binWork)
	}
	os.Exit(code)
}

// verdictRec is one file's line of verdicts.txt: its path under the project, its value (`<package>.<value>`), the tables its readers hold, its strict verdict and its TypeScript-mode verdict (CONFORMANCE.md §9.3).
type verdictRec struct {
	path, value string
	held        []string
	strict, ts  bindiff.Result
	variant     string // the E8154 variant the strict verdict refuses with, "" for an accepted file
	tsVariant   string // the same in TypeScript mode
}

// dataEmit is the first data emit of p of target t, nil for none.
func dataEmit(p *ir.Package, t ir.Target) *ir.Emit {
	i := slices.IndexFunc(p.Emits, func(e *ir.Emit) bool { return e.Target == t && e.Mode == ir.ModeData })
	if i < 0 {
		return nil
	}
	return p.Emits[i]
}

// readerTargets are the targets whose generated binary readers the drivers read.
var readerTargets = []ir.Target{ir.TargetGo, ir.TargetCpp, ir.TargetTS, ir.TargetC}

// readerNames are the readerTargets' names, as a test message gives them.
var readerNames = map[ir.Target]string{ir.TargetGo: "Go", ir.TargetCpp: "C++", ir.TargetTS: "TypeScript", ir.TargetC: "C"}

// heldOf is the held-id set of the readers of p, the same in every target that has a data emit of p (ADR-0028 §9.8, adjudication R35); nil when p has none.
func (b *binBuilt) heldOf(t *testing.T, p *ir.Package) binwire.Held {
	t.Helper()
	var first binwire.Held
	seen := false
	for _, target := range readerTargets {
		e := dataEmit(p, target)
		if e == nil {
			continue
		}
		held := bindiff.HeldOf(b.pkgs, p, e)
		if seen && !reflect.DeepEqual(held, first) {
			t.Fatalf("%s: the readers of %v hold %v, another target's %v", p.Name, target, held, first)
		}
		first, seen = held, true
	}
	return first
}

// heldNames are the tables of held as `<package>.<let>`, in order.
func heldNames(held binwire.Held) []string {
	names := make([]string, 0, len(held))
	for name := range held { //canon:unordered sorted next
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// verdicts are the verdicts binwire.Verdict gives file, a file of value bv, in strict mode and in TypeScript mode, for a reader holding held.
func verdicts(t *testing.T, bv binValue, file []byte, held binwire.Held) (strict, ts bindiff.Result) {
	t.Helper()
	var err error
	if strict, err = bindiff.Reference(bv.p, bv.v, file, binwire.Strict, held); err != nil {
		t.Fatalf("%s.%s: %v", bv.p.Name, bv.v.Name, err)
	}
	if ts, err = bindiff.Reference(bv.p, bv.v, file, binwire.TypeScript, held); err != nil {
		t.Fatalf("%s.%s: %v", bv.p.Name, bv.v.Name, err)
	}
	return strict, ts
}

// hostileCand is a file of Hostile's set with its line.
type hostileCand struct {
	rec  verdictRec
	file []byte
}

// sortedValues are the values of b by `<package>.<value>`.
func (b *binBuilt) sortedValues() []binValue {
	values := slices.Clone(b.values)
	slices.SortFunc(values, func(x, y binValue) int {
		return strings.Compare(fmt.Sprintf(valueFmt, x.p.Name, x.v.Name), fmt.Sprintf(valueFmt, y.p.Name, y.v.Name))
	})
	return values
}

// directed are Hostile's cases for every value of b, each with its line, kept once per pair of the variant it is refused first with in strict mode and in TypeScript mode: the smallest file of each pair, then the first by path. It dedupes because ADR-0028 §9.6 asks for one hostile file per variant and §9.10 sizes the set at about 70 files; Hostile alone gives one per variant and operator for every value (600 files, 13 MB), which also passes binwire's fuzz index of 256 seed files.
func (b *binBuilt) directed(t *testing.T) map[string]hostileCand {
	t.Helper()
	chosen := map[string]hostileCand{}
	for _, bv := range b.sortedValues() {
		held := b.heldOf(t, bv.p)
		cases, err := bindiff.Hostile(bv.file, bv.p, bv.v, nil)
		if err != nil {
			t.Fatalf("%s.%s: %v", bv.p.Name, bv.v.Name, err)
		}
		for _, c := range cases {
			p := fmt.Sprintf(hostileFmt, hostileDir, bv.p.Name, bv.v.Name, c.Name)
			cand := hostileCand{b.record(t, bv, p, c.File, held), c.File}
			key := cand.rec.variant + variantSep + cand.rec.tsVariant
			if cur, ok := chosen[key]; !ok || smaller(cand, cur) {
				chosen[key] = cand
			}
		}
	}
	return chosen
}

// smaller reports a's file shorter than b's, or equally long and first by path.
func smaller(a, b hostileCand) bool {
	if len(a.file) != len(b.file) {
		return len(a.file) < len(b.file)
	}
	return a.rec.path < b.rec.path
}

// records are the lines of b's verdicts.txt, in the order of its values (package, then value), each value's good file first and its share of the directed hostile set after it, by path; and the hostile files by path (ADR-0028 §9.6 Decision 2).
func (b *binBuilt) records(t *testing.T) (recs []verdictRec, hostile map[string][]byte) {
	t.Helper()
	chosen := b.directed(t)
	hostile = map[string][]byte{}
	for _, bv := range b.sortedValues() {
		good := bv.path
		if b.dir != vectorsDir {
			good = fmt.Sprintf(goodFmt, bv.path)
		}
		recs = append(recs, b.record(t, bv, good, bv.file, b.heldOf(t, bv.p)))
		var mine []hostileCand
		for _, c := range chosen { //canon:unordered sorted next
			if c.rec.value == fmt.Sprintf(valueFmt, bv.p.Name, bv.v.Name) {
				mine = append(mine, c)
			}
		}
		slices.SortFunc(mine, func(x, y hostileCand) int { return strings.Compare(x.rec.path, y.rec.path) })
		for _, c := range mine {
			hostile[c.rec.path] = c.file
			recs = append(recs, c.rec)
		}
		recs = append(recs, b.tieRecords(t, bv)...)
	}
	return recs, hostile
}

// tieRecords are the lines of the tie files of bv that binwire's TestVectorTieFiles wrote beside the vectors' hostile files, `<package>.<value>.tie.<first>.<second>.cbin` (ADR-0028 §9.6: one file per tie the order closes); only the vectors have them.
func (b *binBuilt) tieRecords(t *testing.T, bv binValue) []verdictRec {
	t.Helper()
	if b.dir != vectorsDir {
		return nil
	}
	prefix := fmt.Sprintf(valueFmt, bv.p.Name, bv.v.Name) + tieMark
	entries, err := os.ReadDir(filepath.Join(b.dir, hostileDir))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []verdictRec
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		file, err := os.ReadFile(filepath.Join(b.dir, hostileDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, b.record(t, bv, hostileDir+"/"+e.Name(), file, b.heldOf(t, bv.p)))
	}
	return out
}

// record is the line of the file at p, a file of value bv.
func (b *binBuilt) record(t *testing.T, bv binValue, p string, file []byte, held binwire.Held) verdictRec {
	t.Helper()
	strict, ts := verdicts(t, bv, file, held)
	return verdictRec{path: p, value: fmt.Sprintf(valueFmt, bv.p.Name, bv.v.Name), held: heldNames(held), strict: strict, ts: ts,
		variant: variantOf(bv, file, held, binwire.Strict), tsVariant: variantOf(bv, file, held, binwire.TypeScript)}
}

// variantOf is the E8154 variant binwire.Verdict refuses file with in mode, "" when it accepts it.
func variantOf(bv binValue, file []byte, held binwire.Held, mode binwire.Mode) string {
	_, err := binwire.Verdict(bv.p, bv.v, file, binwire.Reader{Label: bv.v.Name + types.BinaryDataExt, Mode: mode, Held: held})
	var r *binwire.RefusalError
	if errors.As(err, &r) {
		return r.Variant
	}
	return ""
}

// verdictsText is recs as verdicts.txt writes them (CONFORMANCE.md §9.3): `== <path> <value> held=<tables>`, the strict verdict, and, where the TypeScript mode's differs, a `TS:` line.
func verdictsText(t *testing.T, recs []verdictRec) string {
	t.Helper()
	var s strings.Builder
	for _, r := range recs {
		s.WriteString(verdictMark + strings.Join([]string{r.path, r.value, heldMark + strings.Join(r.held, heldSep)}, fieldSep) + lineBreak)
		s.WriteString(r.strict.Text())
		switch {
		case r.ts.Text() == r.strict.Text():
		case r.ts.OK && r.strict.OK:
			t.Fatalf("%s: the dump differs in TypeScript mode", r.path)
		case r.ts.OK:
			s.WriteString(tsMark + okLine + lineBreak)
		default:
			s.WriteString(tsMark + errMark + r.ts.Err + lineBreak)
		}
	}
	return s.String()
}

// parseVerdicts reads verdicts.txt text: the lines of verdictsText.
func parseVerdicts(t *testing.T, text string) []verdictRec {
	t.Helper()
	var recs []verdictRec
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(line, lineBreak)
		if head, ok := strings.CutPrefix(line, verdictMark); ok {
			recs = append(recs, headOf(t, head))
			continue
		}
		if len(recs) == 0 {
			t.Fatalf("verdicts.txt: %q before the first `== ` line", line)
		}
		appendLine(t, &recs[len(recs)-1], line)
	}
	for i := range recs {
		if !recs[i].ts.OK && recs[i].ts.Err == "" {
			recs[i].ts = recs[i].strict
		}
	}
	return recs
}

// headOf is the record of a `== <path> <value> held=<tables>` line.
func headOf(t *testing.T, head string) verdictRec {
	t.Helper()
	f := strings.Split(head, fieldSep)
	if len(f) != heldFieldCount {
		t.Fatalf("verdicts.txt: %q: want path, value and held", head)
	}
	tables, ok := strings.CutPrefix(f[heldAt], heldMark)
	if !ok {
		t.Fatalf("verdicts.txt: %q: no %s", head, heldMark)
	}
	r := verdictRec{path: f[0], value: f[1]}
	if tables != "" {
		r.held = strings.Split(tables, heldSep)
	}
	return r
}

// appendLine adds a verdict line to r: its status, a dump line or the `TS:` line.
func appendLine(t *testing.T, r *verdictRec, line string) {
	t.Helper()
	switch text, isErr := strings.CutPrefix(line, errMark); {
	case strings.HasPrefix(line, tsMark):
		r.ts = tsOf(t, r, strings.TrimPrefix(line, tsMark))
	case line == okLine && !r.strict.OK && r.strict.Err == "":
		r.strict.OK = true
	case isErr && !r.strict.OK && r.strict.Err == "":
		r.strict.Err = text
	case r.strict.OK:
		r.strict.Dump += line + lineBreak
	default:
		t.Fatalf("verdicts.txt: %s: unexpected line %q", r.path, line)
	}
}

// tsOf is the TypeScript-mode verdict of r given its `TS:` line's text: `OK` with the strict dump, or `ERR <text>`.
func tsOf(t *testing.T, r *verdictRec, text string) bindiff.Result {
	t.Helper()
	if text == okLine {
		return bindiff.Result{OK: true, Dump: r.strict.Dump}
	}
	err, ok := strings.CutPrefix(text, errMark)
	if !ok {
		t.Fatalf("verdicts.txt: %s: %q is neither OK nor ERR", r.path, text)
	}
	return bindiff.Result{Err: err}
}

// writeFiles writes each of files, a path under dir and its bytes, creating the directories.
func writeFiles(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	for _, p := range slices.Sorted(maps.Keys(files)) {
		to := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(to), dirPerm); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, files[p], filePerm); err != nil {
			t.Fatal(err)
		}
	}
}

// hostileOnDisk are the files under dir/hostile by path, nil when it does not exist.
func hostileOnDisk(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, hostileDir))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, e := range entries {
		body, err := os.ReadFile(filepath.Join(dir, hostileDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[path.Join(hostileDir, e.Name())] = body
	}
	return out
}

// removeDirected removes the hostile files of dir but the tie files, which binwire's TestVectorTieFiles writes.
func removeDirected(t *testing.T, dir string) {
	t.Helper()
	for p := range hostileOnDisk(t, dir) { //canon:unordered each file alone
		if strings.Contains(p, tieMark) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
			t.Fatal(err)
		}
	}
}

// compareHostile fails t for each hostile file whose bytes on disk are not want's, or that is missing or extra.
func compareHostile(t *testing.T, dir string, want map[string][]byte) {
	t.Helper()
	got := hostileOnDisk(t, dir)
	for _, p := range slices.Sorted(maps.Keys(want)) {
		body, ok := got[p]
		if !ok || !bytes.Equal(body, want[p]) {
			t.Errorf("%s/%s differs from the file bindiff.Hostile writes (run -update, read the diff)", dir, p)
		}
	}
	for _, p := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[p]; !ok && !strings.Contains(p, tieMark) {
			t.Errorf("%s/%s is no file bindiff.Hostile writes", dir, p)
		}
	}
}

// ADR-0028 §9.6, §9.8 (D-BINDIFF), CONFORMANCE.md §9.3: `-update` runs binwire's TestVectorTieFiles first, which writes the vectors' tie files, then this test, which lists them in verdicts.txt; the four readers of each package of the acceptance package hold the same tables; `-update` writes the hostile/ directory and expected/verdicts.txt of the acceptance package and of the vectors from bindiff.Hostile and binwire.Verdict, and without it they are compared with what those give.
func TestBinaryHostileGenerated(t *testing.T) {
	for _, b := range []*binBuilt{acceptance(t), vectors(t)} {
		recs, hostile := b.records(t)
		text := []byte(verdictsText(t, recs))
		name := filepath.Join(b.dir, filepath.FromSlash(verdictsPath))
		if *update {
			removeDirected(t, b.dir)
			writeFiles(t, b.dir, hostile)
			writeFiles(t, b.dir, map[string][]byte{verdictsPath: text})
			continue
		}
		compareHostile(t, b.dir, hostile)
		want, err := os.ReadFile(name)
		if err != nil || !bytes.Equal(want, text) {
			t.Errorf("%s differs from what binwire.Verdict gives (run -update, read the diff): %v", name, err)
		}
		if got := parseVerdicts(t, string(want)); len(got) != len(recs) {
			t.Errorf("%s: %d lines, want %d", name, len(got), len(recs))
		}
	}
}

// ADR-0028 §9.2 (`depth`), §9.6: the acceptance package's hostile set holds a file `binwire.Verdict` refuses with `depth` (its `tree` recurses only through `kids: [Node]`), and the vectors' holds exactly one tie file for each pair of the order that a file can tie (bindiff.Ties but the unbuildableTies: a size past 2^30 before the magic, a claimed length, and a lookup's cell count, which the domain's count judges before the cells), each of a value a driver reads; TestBinaryVerdicts drives each in every driver.
func TestBinaryHostileDepthAndTies(t *testing.T) {
	acc, _ := acceptance(t).records(t)
	if !slices.ContainsFunc(acc, func(r verdictRec) bool { return r.variant == depthVariant }) {
		t.Error("no hostile file of the acceptance package gives depth first")
	}
	vecs, _ := vectors(t).records(t)
	var ties []string
	for _, r := range vecs {
		if !strings.Contains(r.path, tieMark) {
			continue
		}
		ties = append(ties, r.path)
		if undrivenEverywhere(undriven[vectorsName], r.value) {
			t.Errorf("%s is a tie file of %s, which no driver reads", r.path, r.value)
		}
	}
	if want := len(bindiff.Ties()) - unbuildableTies - neverTies; len(ties) != want {
		t.Errorf("%d tie files in the vectors' hostile set, want %d: %v", len(ties), want, ties)
	}
}

// unbuildableTies are the pairs no file can tie, binwire's noTieFile: (length, notData) and (cells, truncated).
const unbuildableTies = 2

// neverTies are the pairs whose first fault needs a Never? field, which no vector holds: binwire's neverTies, (bitSet, neverPresent) and (absentBit, neverPresent); each reader's TestBinDriverNeverArea drives their order (DECISIONS 690).
const neverTies = 2
