package binwire_test

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// verdictDir holds the verdict's own fixtures: integers past 2^53 at number and bigint positions, a local coded table.
const verdictDir = "testdata/verdict"

// past53 is 2^60, an integer TypeScript holds exactly only as a bigint.
const past53 = 1 << 60

// errDisagree is a file Decode and Verdict judge differently.
var errDisagree = errors.New("Decode and Verdict disagree")

// throughVerdict is Decode of file, which also passes through Verdict in strict mode with the same held set (ADR-0028 §9 Units: the binwire tests BIN-DECODE runs also pass through Verdict): Decode's result when Verdict gives the same verdict (the same refusal, its text under the reader's label included, or the verdict dump of the Doc Decode reads), else errDisagree.
func throughVerdict(file []byte, p *ir.Package, v *ir.Value, held binwire.Held) (*binwire.Doc, error) {
	doc, err := binwire.Decode(file, p, v, held)
	label := "verdict/" + v.Name + types.BinaryDataExt
	dump, verr := binwire.Verdict(p, v, file, binwire.Reader{Label: label, Held: held})
	var want, got *binwire.RefusalError
	switch {
	case err == nil && verr == nil && dump == docDump(doc):
		return doc, nil
	case errors.As(err, &want) && errors.As(verr, &got) && sameRefusal(want, got) && got.Text(label) == want.Text(label):
		return doc, err
	}
	return nil, fmt.Errorf("%w: Decode %v, Verdict %q, %v", errDisagree, err, dump, verr)
}

// sameRefusal reports two refusals of one variant, offset and arguments.
func sameRefusal(a, b *binwire.RefusalError) bool {
	return a.Variant == b.Variant && a.Offset == b.Offset && reflect.DeepEqual(a.Args, b.Args)
}

// docDump is a Doc's verdict dump by ADR-0028 §9.2 (CONFORMANCE §9.2): each row's dump, one per line; for kinds 2 and 3, `K:` then each key's dump on its own line; for kind 3, `R:` and one 0 or 1 per row; with package functions, `$fns ` and each one's dump followed by a space.
func docDump(doc *binwire.Doc) string {
	var b strings.Builder
	for _, r := range doc.Rows {
		b.WriteString(binwire.DumpNode(r) + "\n")
	}
	if doc.Kind == binwire.KindKeyed || doc.Kind == binwire.KindTable {
		b.WriteString("K:\n")
		for _, k := range doc.Keys {
			b.WriteString(binwire.DumpNode(k) + "\n")
		}
	}
	if doc.Kind == binwire.KindTable {
		b.WriteString("R:")
		for _, r := range doc.Retired {
			b.WriteString(map[bool]string{false: "0", true: "1"}[r])
		}
		b.WriteString("\n")
	}
	if len(doc.Fns) > 0 {
		b.WriteString("$fns ")
		for _, f := range doc.Fns {
			b.WriteString(binwire.DumpNode(f) + " ")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// verdictSamples are samples(t) and the files of the verdict's fixtures.
func verdictSamples(t *testing.T) map[string]sample {
	t.Helper()
	all := samples(t)
	for _, p := range analyze(t, verdictDir, nil) {
		for _, v := range p.Values {
			b, err := binwire.Encode(inputOf(t, p, v))
			if err != nil {
				t.Fatalf("%s.%s: %v", p.Name, v.Name, err)
			}
			all[p.Name+"."+v.Name] = sample{p: p, v: v, file: b}
		}
	}
	return all
}

// verdictWant is a verdict a test expects: a refusal's variant, offset and text, or, with no variant, acceptance.
type verdictWant struct {
	variant string
	offset  int64
	text    string
}

// accepted is the verdict of a file read whole.
var accepted = verdictWant{}

// labelOf is the label of an Open from bytes of s's value (BINARY.md §6.5).
func labelOf(s sample) string { return s.v.Name + types.BinaryDataExt }

// judge checks verdicts for a test.
type judge struct{ t *testing.T }

// expect checks Verdict of file in mode against want, and returns its dump.
func (j judge) expect(name string, s sample, file []byte, mode binwire.Mode, want verdictWant) string {
	t := j.t
	t.Helper()
	dump, err := binwire.Verdict(s.p, s.v, file, binwire.Reader{Label: labelOf(s), Mode: mode})
	var r *binwire.RefusalError
	switch {
	case want.variant == "" && err != nil:
		t.Errorf("%s (mode %d): %v, want the file accepted", name, mode, err)
	case want.variant == "":
	case !errors.As(err, &r):
		t.Errorf("%s (mode %d): %v, want %s at %d", name, mode, err, want.variant, want.offset)
	case r.Variant != want.variant || r.Offset != want.offset || r.Text(labelOf(s)) != want.text:
		t.Errorf("%s (mode %d): %s at %d:\n got %s\nwant %s", name, mode, r.Variant, r.Offset, r.Text(labelOf(s)), want.text)
	}
	return dump
}

// svarint is n as a svarint (BINARY.md §3).
func svarint(n int64) []byte { return binary.AppendVarint(nil, n) }

// tsUnsafeAt is `tsUnsafe` at offset with its site (ERRORS.md E8154).
func tsUnsafeAt(s sample, offset int64, site string) verdictWant {
	return verdictWant{"tsUnsafe", offset, diag.E8154.TextTsUnsafe(labelOf(s), offset, site)}
}

// keyAt is the first byte of a keyed list's or table's key column: after the directory (BINARY.md §5.2).
func keyAt(b []byte) int { return dirAt(b) + 8*chunkCount(b) }

// rowAt is the first byte of a value file's row (BINARY.md §5.4).
func rowAt(b []byte) int64 { return int64(headSize(b) + 4) }

// lastByte sets a row's last byte to x.
func lastByte(x byte) func([]byte) []byte {
	return func(r []byte) []byte { r[len(r)-1] = x; return r }
}

// tsFirstOnScalars are the hostile files of vec.scalars whose strict failure lies after its UInt64 field, holding 2^63 − 1, in its row: TypeScript meets that integer first (BINARY.md §6.3).
var tsFirstOnScalars = []string{"a string's length past its row", "0x01 written 0x81 0x00", "a Float NaN",
	"a string byte 0xC0", "an ordinal at the member count", "a row one byte longer"}

// BINARY.md §6.3, §6.4; CODEGEN.md §5.15 (ADR-0028 §9.1, §9.2): Verdict's TypeScript mode refuses an integer past ±(2^53 − 1) at a position that is not a bigint one (tsUnsafe), right after its range and before any later fault; on whole hostile files an H past the length is headShort, a table's chunk end past it notAttached when read, a value file's wholeFile (strict mode: headSize, chunkEnd, chunkEnd); every other hostile file and sample is judged as in strict mode.
func TestVerdictTSMode(t *testing.T) {
	all := verdictSamples(t)
	tsIntegers(t, all)
	tsBoundary(t, all)
	tsRefs(t, all)
	tsKeyedByRef(t, all)
	tsPackageFns(t, all)
	tsWholeFiles(t, all)
	tsLikeStrict(t, all)
}

// tsIntegers: a field, a key column key and code, a stored result past 2^53 at a number position are tsUnsafe in TypeScript mode only, after its range, before a later fault and before keyCode; at bigint positions they are read.
func tsIntegers(t *testing.T, all map[string]sample) {
	t.Helper()
	w := mustSample(t, all, "wide.wide")
	judge{t}.expect("bigint fields past 2^53", w, w.file, binwire.TypeScript, accepted)
	bad := editRow(then(spliced(0, 1, svarint(past53)...), lastByte(0xc0)))(slices.Clone(w.file))
	utf8At := rowAt(bad) + int64(len(rowOf(bad))) - 2
	judge{t}.expect("Wide.n 2^60, then a bad string", w, bad, binwire.Strict,
		verdictWant{"utf8", utf8At, diag.E8154.TextUtf8(labelOf(w), utf8At)})
	judge{t}.expect("Wide.n 2^60, then a bad string", w, bad, binwire.TypeScript, tsUnsafeAt(w, rowAt(bad), "Wide.n"))
	s := mustSample(t, all, "vec.scalars")
	u64 := editRow(spliced(6, 9, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x01))(slices.Clone(s.file))
	for _, mode := range []binwire.Mode{binwire.Strict, binwire.TypeScript} {
		judge{t}.expect("UInt64 2^63: intRange before tsUnsafe", s, u64, mode,
			verdictWant{"intRange", 0x4a, diag.E8154.TextIntRange(labelOf(s), 0x4a, typ("UInt64"))})
	}
	for _, name := range []string{"wide.rows", "wide.codes"} {
		k := mustSample(t, all, name)
		judge{t}.expect(name+" key 2^60", k, k.file, binwire.Strict, accepted)
		judge{t}.expect(name+" key 2^60", k, k.file, binwire.TypeScript, tsUnsafeAt(k, int64(keyAt(k.file)), k.v.Name))
	}
	for _, name := range []string{"wide.bigRows", "wide.bigCodes"} {
		k := mustSample(t, all, name)
		judge{t}.expect(name+" bigint key 2^60", k, k.file, binwire.TypeScript, accepted)
	}
	c := mustSample(t, all, "wide.codes")
	off := keyAt(c.file)
	noCode := codeAt(off, past53+1)(slices.Clone(c.file))
	judge{t}.expect("a code 2^60 + 1 no member holds", c, noCode, binwire.Strict,
		verdictWant{"keyCode", int64(off), diag.E8154.TextKeyCode(labelOf(c), int64(off), 0, "1152921504606846977")})
	judge{t}.expect("a code 2^60 + 1 no member holds", c, noCode, binwire.TypeScript, tsUnsafeAt(c, int64(off), "codes"))
	calc := mustSample(t, all, "wide.calc")
	plainAt := rowAt(calc.file) + int64(len(svarint(past53>>10))+len(svarint(past53)))
	judge{t}.expect("stored results 2^60", calc, calc.file, binwire.Strict, accepted)
	judge{t}.expect("stored results 2^60", calc, calc.file, binwire.TypeScript, tsUnsafeAt(calc, plainAt, "Calc.$plain"))
}

// tsRefs: a ref's key and a coded ref's code past 2^53 take their target key's form (CODEGEN.md §4.1, §5.3): a number key or code is tsUnsafe, before noEntry or unknownValue; a bigint one, and a bigint field's map values beside a ref key, are read.
func tsRefs(t *testing.T, all map[string]sample) {
	t.Helper()
	r := mustSample(t, all, "wide.refs")
	for _, mode := range []binwire.Mode{binwire.Strict, binwire.TypeScript} {
		judge{t}.expect("refs at bigint positions", r, r.file, mode, accepted)
	}
	at := rowAt(r.file)
	codeAt := at + 1 + int64(len(svarint(past53)))
	row := editRow(spliced(0, 1, svarint(past53)...))(slices.Clone(r.file))
	judge{t}.expect("a ref key 2^60 into a number key", r, row, binwire.Strict, accepted)
	judge{t}.expect("a ref key 2^60 into a number key", r, row, binwire.TypeScript, tsUnsafeAt(r, at, "Refs.row"))
	code := editRow(spliced(int(codeAt-at), 1, svarint(past53)...))(slices.Clone(r.file))
	judge{t}.expect("a coded ref 2^60 into a number code", r, code, binwire.Strict, accepted)
	judge{t}.expect("a coded ref 2^60 into a number code", r, code, binwire.TypeScript, tsUnsafeAt(r, codeAt, "Refs.code"))
	none := editRow(spliced(int(codeAt-at), 1, svarint(past53+1)...))(slices.Clone(r.file))
	judge{t}.expect("a coded ref 2^60 + 1 no member holds", r, none, binwire.Strict,
		verdictWant{"unknownValue", codeAt, diag.E8154.TextUnknownValue(labelOf(r), codeAt, "Refs.code", "1152921504606846977")})
	judge{t}.expect("a coded ref 2^60 + 1 no member holds", r, none, binwire.TypeScript, tsUnsafeAt(r, codeAt, "Refs.code"))
	keyAt := codeAt + 1 + int64(len(svarint(past53))) + 1
	key := editRow(spliced(int(keyAt-at), 1, svarint(past53)...))(slices.Clone(r.file))
	judge{t}.expect("a number ref key 2^60 in a bigint field's map", r, key, binwire.Strict, accepted)
	judge{t}.expect("a number ref key 2^60 in a bigint field's map", r, key, binwire.TypeScript, tsUnsafeAt(r, keyAt, "Refs.byRow{key}"))
}

// tsBoundary: ±(2^53 − 1) is read in TypeScript mode, ±2^53 is tsUnsafe (BINARY.md §6.3).
func tsBoundary(t *testing.T, all map[string]sample) {
	t.Helper()
	w := mustSample(t, all, "wide.wide")
	for _, c := range []struct {
		n    int64
		safe bool
	}{{1<<53 - 1, true}, {-(1<<53 - 1), true}, {1 << 53, false}, {-(1 << 53), false}} {
		file := editRow(spliced(0, 1, svarint(c.n)...))(slices.Clone(w.file))
		want := tsUnsafeAt(w, rowAt(file), "Wide.n")
		if c.safe {
			want = accepted
		}
		judge{t}.expect(fmt.Sprintf("Wide.n %d", c.n), w, file, binwire.TypeScript, want)
	}
}

// tsKeyedByRef: a keyed list keyed by a ref holds its target's key form in its key column (CODEGEN.md §4.1): a bigint key is read, a number key past 2^53 is tsUnsafe; its K: lines are the bare leaf keys, a coded ref key's its entry's String (ADR-0028 §9.2).
func tsKeyedByRef(t *testing.T, all map[string]sample) {
	t.Helper()
	big, num := mustSample(t, all, "wide.byBig"), mustSample(t, all, "wide.byNum")
	for _, mode := range []binwire.Mode{binwire.Strict, binwire.TypeScript} {
		dump := judge{t}.expect("keyed by a bigint ref", big, big.file, mode, accepted)
		if dump != "{@1152921504606846976 1 }\nK:\n1152921504606846976\n" {
			t.Errorf("wide.byBig (mode %d): dump %q, want its key column's bare key", mode, dump)
		}
	}
	judge{t}.expect("keyed by a number ref", num, num.file, binwire.Strict, accepted)
	judge{t}.expect("keyed by a number ref", num, num.file, binwire.TypeScript, tsUnsafeAt(num, int64(keyAt(num.file)), "byNum"))
	aw := mustSample(t, all, "fix.awards")
	want := "K:\ns" + hex.EncodeToString([]byte("veteran")) + "\ns" + hex.EncodeToString([]byte("founder")) + "\n"
	if dump := (judge{t}).expect("keyed by a coded ref", aw, aw.file, binwire.Strict, accepted); !strings.HasSuffix(dump, want) {
		t.Errorf("fix.awards: dump %q, want it to end with %q", dump, want)
	}
}

// tsPackageFns: package functions' results and cells hold their fn's @ts(bigint), restored after a ref domain's keys, which take their target's form; an integer domain is no tsUnsafe position (BINARY.md §6.3; CODEGEN.md §4.1).
func tsPackageFns(t *testing.T, all map[string]sample) {
	t.Helper()
	f := mustSample(t, all, "pfns.carrier")
	row := int64(dirAt(f.file) + 8 + 4)
	pk := 3 + 2*len(svarint(past53))
	pd := len(svarint(past53)) + 1 + 2
	pnum := row + int64(len(svarint(past53))+pk+pd)
	judge{t}.expect("package fns past 2^53", f, f.file, binwire.Strict, accepted)
	judge{t}.expect("package fns past 2^53", f, f.file, binwire.TypeScript, tsUnsafeAt(f, pnum, "$pnum"))
	c := mustSample(t, all, "pcode.carrier")
	key := int64(dirAt(c.file)+8+4) + 2
	judge{t}.expect("a ref domain of number codes past 2^53", c, c.file, binwire.Strict, accepted)
	judge{t}.expect("a ref domain of number codes past 2^53", c, c.file, binwire.TypeScript, tsUnsafeAt(c, key, "$pc"))
}

// tsWholeFiles: BINARY.md §6.4's readings of a whole file in TypeScript mode, each beside its strict verdict.
func tsWholeFiles(t *testing.T, all map[string]sample) {
	t.Helper()
	s := mustSample(t, all, "vec.scalars")
	n, h, dir := len(s.file), headSize(s.file), dirAt(s.file)
	l := labelOf(s)
	chunkEnd := func(at, c int) verdictWant {
		return verdictWant{"chunkEnd", int64(at), diag.E8154.TextChunkEnd(l, int64(at), int64(c))}
	}
	short := slices.Clone(s.file)
	put32(short, 16, n+8)
	judge{t}.expect("H past the length", s, short, binwire.Strict, verdictWant{"headSize", 16, diag.E8154.TextHeadSize(l, int64(n+8))})
	judge{t}.expect("H past the length", s, short, binwire.TypeScript,
		verdictWant{"headShort", -1, diag.E8154.TextHeadShort(l, int64(n+8), int64(n))})
	odd := set32(16, n+4)(slices.Clone(s.file))
	for _, mode := range []binwire.Mode{binwire.Strict, binwire.TypeScript} {
		judge{t}.expect("H past the length, not a multiple of 8", s, odd, mode, verdictWant{"headSize", 16, diag.E8154.TextHeadSize(l, int64(n+4))})
		judge{t}.expect("an end past 2^30", s, set32(dir, 1<<30+8)(slices.Clone(s.file)), mode, chunkEnd(dir, 0))
	}
	past := set32(dir, n+8)(slices.Clone(s.file))
	judge{t}.expect("a value file's chunk past the length", s, past, binwire.Strict, chunkEnd(dir, 0))
	judge{t}.expect("a value file's chunk past the length", s, past, binwire.TypeScript,
		verdictWant{"wholeFile", -1, diag.E8154.TextWholeFile(l, int64(n+8), int64(n))})
	head := slices.Clone(s.file[:h])
	judge{t}.expect("a value file's head alone", s, head, binwire.Strict, chunkEnd(dir, 0))
	judge{t}.expect("a value file's head alone", s, head, binwire.TypeScript,
		verdictWant{"wholeFile", -1, diag.E8154.TextWholeFile(l, int64(n), int64(h))})
	tsLists(t, all)
	tsTables(t, all)
}

// tsTables: a table's chunk not within the bytes is notAttached when read, after the chunks before it; the row count's refinement comes first, at open.
func tsTables(t *testing.T, all map[string]sample) {
	t.Helper()
	st := mustSample(t, all, "vec.statuses")
	n, h, dir := len(st.file), headSize(st.file), dirAt(st.file)
	past := set32(dir, n+8)(slices.Clone(st.file))
	judge{t}.expect("a table's chunk past the length", st, past, binwire.Strict,
		verdictWant{"chunkEnd", int64(dir), diag.E8154.TextChunkEnd(labelOf(st), int64(dir), 0)})
	judge{t}.expect("a table's chunk past the length", st, past, binwire.TypeScript,
		verdictWant{"notAttached", -1, diag.E8154.TextNotAttached(labelOf(st), 0, int64(h), int64(n+8))})
	cells := mustSample(t, all, "vec.cells")
	cdir := dirAt(cells.file)
	end0, end1 := u32(cells.file, cdir), u32(cells.file, cdir+8)
	prefix := slices.Clone(cells.file[:end0])
	judge{t}.expect("a table's first chunk alone", cells, prefix, binwire.Strict,
		verdictWant{"chunkEnd", int64(cdir + 8), diag.E8154.TextChunkEnd(labelOf(cells), int64(cdir+8), 1)})
	judge{t}.expect("a table's first chunk alone", cells, prefix, binwire.TypeScript,
		verdictWant{"notAttached", -1, diag.E8154.TextNotAttached(labelOf(cells), 1, int64(end0), int64(end1))})
	flipped := stale(headSize(prefix)+9, 1)(slices.Clone(prefix))
	ch := int64(headSize(prefix))
	judge{t}.expect("the first chunk flipped, the second not given", cells, flipped, binwire.Strict,
		verdictWant{"chunkEnd", int64(cdir + 8), diag.E8154.TextChunkEnd(labelOf(cells), int64(cdir+8), 1)})
	judge{t}.expect("the first chunk flipped, the second not given", cells, flipped, binwire.TypeScript,
		verdictWant{"chunkChecksum", ch, diag.E8154.TextChunkChecksum(labelOf(cells), ch, 0)})
	capped := mustSample(t, all, "fix.capped")
	three := refusalNamed(t, "a top-level list past its count").build(t, all)
	cut := slices.Clone(three[:headSize(three)])
	judge{t}.expect("three rows past ..=2, the head alone", capped, cut, binwire.Strict,
		verdictWant{"chunkEnd", int64(dirAt(cut)), diag.E8154.TextChunkEnd(labelOf(capped), int64(dirAt(cut)), 0)})
	judge{t}.expect("three rows past ..=2, the head alone", capped, cut, binwire.TypeScript,
		verdictWant{"elementCount", 20, diag.E8154.TextElementCount(labelOf(capped), 20, "capped", "..=2")})
}

// tsLikeStrict: every hostile file of TestRefusals and every sample has its strict verdict in TypeScript mode, but where an integer past 2^53 at a number position comes first.
func tsLikeStrict(t *testing.T, all map[string]sample) {
	t.Helper()
	s := mustSample(t, all, "vec.scalars")
	u64 := tsUnsafeAt(s, 0x4a, "Scalars.u64")
	for _, c := range refusalCases {
		if c.claim > 0 {
			continue
		}
		file, cs := c.fileOf(t, all)
		r := c.refusalOf(t, all)
		want := verdictWant{r.Variant, r.Offset, r.Text(labelOf(cs))}
		if slices.Contains(tsFirstOnScalars, c.name) {
			want = u64
		}
		judge{t}.expect(c.name, cs, file, binwire.TypeScript, want)
	}
	differ := map[string]verdictWant{"vec.scalars": u64}
	for _, name := range []string{"wide.rows", "wide.codes", "wide.calc", "wide.byNum", "pfns.carrier", "pcode.carrier", "pcode.codes"} {
		differ[name] = verdictWant{variant: "tsUnsafe"}
	}
	for _, name := range sortedNames(all) {
		x := all[name]
		strict := judge{t}.expect(name, x, x.file, binwire.Strict, accepted)
		want, ok := differ[name]
		if ok && want.text == "" {
			continue // tsIntegers checks these
		}
		ts := judge{t}.expect(name, x, x.file, binwire.TypeScript, want)
		if !ok && ts != strict {
			t.Errorf("%s: TypeScript dump %q, strict %q", name, ts, strict)
		}
	}
}

// CONFORMANCE §9.2 (ADR-0028 §9.2): an accepted file's verdict is its dump: each row's dump on a line in row order, equal to DumpValue of the value's row; `K:` and the keys for kinds 2 and 3 (a coded table's key a String); `R:` and a 0 or 1 per row for kind 3; `$fns ` and the package functions' dumps; in TypeScript mode the same dump, or tsUnsafe.
func TestVerdictDump(t *testing.T) {
	for _, ev := range allValues(t) {
		file, ok := encoded(t, ev)
		if !ok {
			continue
		}
		name := ev.p.Name + "." + ev.v.Name
		dump, err := binwire.Verdict(ev.p, ev.v, file, binwire.Reader{Label: ev.v.Name + types.BinaryDataExt})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		methods, _ := ir.DataMethods(ev.p)
		rowType, rows := rowsOf(ev.v)
		lines := strings.Split(dump, "\n")
		for i, r := range rows {
			if want := binwire.DumpValue(ev.p, rowType, r, methods); i >= len(lines) || lines[i] != want {
				t.Errorf("%s row %d: dump %q, want %q", name, i, lines[min(i, len(lines)-1)], want)
			}
		}
		ts, err := binwire.Verdict(ev.p, ev.v, file, binwire.Reader{Label: ev.v.Name + types.BinaryDataExt, Mode: binwire.TypeScript})
		var r *binwire.RefusalError
		if err == nil && ts != dump || err != nil && (!errors.As(err, &r) || r.Variant != "tsUnsafe") {
			t.Errorf("%s: TypeScript verdict %q, %v; want the strict dump or tsUnsafe", name, ts, err)
		}
	}
	all := samples(t)
	hexOf := func(s string) string { return "s" + hex.EncodeToString([]byte(s)) }
	tails := map[string]string{
		"vec.statuses": "K:\n" + hexOf("open") + "\n" + hexOf("closed") + "\n" + hexOf("stale") + "\nR:001\n",
		"coded.badges": "K:\n" + hexOf("founder") + "\n" + hexOf("veteran") + "\n" + hexOf("legacy") + "\n" + hexOf("champion") + "\nR:0010\n",
		"fix.swatches": "K:\n#1\n#0\n",
		"vec.scalars":  "",
	}
	for _, name := range slices.Sorted(maps.Keys(tails)) {
		s := mustSample(t, all, name)
		_, rows := rowsOf(s.v)
		dump, err := binwire.Verdict(s.p, s.v, s.file, binwire.Reader{Label: labelOf(s)})
		if parts := strings.SplitAfterN(dump, "\n", len(rows)+1); err != nil || len(parts) != len(rows)+1 || parts[len(rows)] != tails[name] {
			t.Errorf("%s: dump %q (%v), want its %d rows then %q", name, dump, err, len(rows), tails[name])
		}
	}
	f := mustSample(t, all, "flow.statuses")
	doc, _ := binwire.Decode(f.file, f.p, f.v, nil)
	dump, err := binwire.Verdict(f.p, f.v, f.file, binwire.Reader{Label: labelOf(f)})
	if want := "$fns " + binwire.DumpNode(doc.Fns[0]) + " \n"; err != nil || !strings.HasSuffix(dump, want) {
		t.Errorf("flow.statuses: dump %q (%v), want it to end with %q", dump, err, want)
	}
}

// BINARY.md §6.3 "A ref", §6.5 (BIN-10, BIN-24; ADR-0028 adjudication R23): a ref key a held table lacks is unknownValue with that table in Reader.Held, in either mode, its text under the reader's label; with Held empty or nil the same file is accepted and the ref dumped as its key.
func TestVerdictHeld(t *testing.T) {
	all := samples(t)
	cases := []heldCase{
		{"fix.use", "fix.specs", "x", "Use.spec", func(b []byte) int64 { return rowAt(b) + 1 }, map[string]bool{"x": true}},
		{"fix.awards", "fix.badges", "veteran", "Award.badge", func([]byte) int64 { return 0x60 },
			map[string]bool{"founder": true, "veteran": true}},
	}
	for _, c := range cases {
		for _, mode := range []binwire.Mode{binwire.Strict, binwire.TypeScript} {
			c.check(t, mustSample(t, all, c.sample), mode)
		}
	}
}

// heldCase is a ref into a table a reader may hold: its sample, the table, the key the ref names, its site and offset, and every key of the table.
type heldCase struct {
	sample, table, key, site string
	at                       func(b []byte) int64
	all                      map[string]bool
}

// check reads s in mode with the table held without the key (unknownValue under the reader's label), then with Held nil, empty, or holding every key: the ref read as its key.
func (c heldCase) check(t *testing.T, s sample, mode binwire.Mode) {
	t.Helper()
	const label = "data/held.cbin"
	want := diag.E8154.TextUnknownValue(label, c.at(s.file), c.site, c.key)
	_, err := binwire.Verdict(s.p, s.v, s.file, binwire.Reader{Label: label, Mode: mode, Held: binwire.Held{c.table: {"other": true}}})
	var r *binwire.RefusalError
	if !errors.As(err, &r) || r.Variant != "unknownValue" || r.Offset != c.at(s.file) || r.Text(label) != want {
		t.Errorf("%s held without %s (mode %d): %v, want %s", c.sample, c.key, mode, err, want)
	}
	for _, held := range []binwire.Held{nil, {}, {c.table: c.all}} {
		dump, err := binwire.Verdict(s.p, s.v, s.file, binwire.Reader{Label: label, Mode: mode, Held: held})
		if ref := "@s" + hex.EncodeToString([]byte(c.key)) + " "; err != nil || !strings.Contains(dump, ref) {
			t.Errorf("%s with held %v (mode %d): %q, %v; want the ref dumped as %q", c.sample, held, mode, dump, err, ref)
		}
	}
}

// BINARY.md §4.9 (BIN-10; ADR-0028 adjudication A18): a ref into a local coded table is a String key, never a code: written as its key's bytes, its shape ref(String) with no id block, read and dumped as its key in either mode, a key no entry holds included, never unknownValue; a ref into a public coded table is its code, and an unknown code is unknownValue. (A local let has no file: nothing generates it, TYPES.md §3.7.)
func TestLocalCodedRefIsKey(t *testing.T) {
	all := verdictSamples(t)
	a := mustSample(t, all, "wide.award")
	if row := rowOf(a.file); string(row) != "\x06silver" {
		t.Errorf("wide.award: row % x, want the String key silver", row)
	}
	medal := &a.v.Type.Named.(*ir.Record).Fields[0].Type
	text, err := ir.Fingerprint(&a.v.Type, nil)
	if err != nil || medal.Coded != nil || medal.Ref == nil || !medal.Ref.Local || !strings.Contains(string(text), `["medal"] ref(String)`) {
		t.Errorf("wide.award: medal %+v, shape (%v)\n%s\nwant a local ref(String) with no id block", medal, err, text)
	}
	other := editRow(lastByte('z'))(slices.Clone(a.file))
	for _, mode := range []binwire.Mode{binwire.Strict, binwire.TypeScript} {
		for _, held := range []binwire.Held{nil, {}} {
			r := binwire.Reader{Label: labelOf(a), Mode: mode, Held: held}
			if dump, err := binwire.Verdict(a.p, a.v, a.file, r); err != nil || dump != "{@s"+hex.EncodeToString([]byte("silver"))+" }\n" {
				t.Errorf("a ref into a local coded table (mode %d, held %v): %q, %v; want its String key", mode, held, dump, err)
			}
			if dump, err := binwire.Verdict(a.p, a.v, other, r); err != nil || dump != "{@s"+hex.EncodeToString([]byte("silvez"))+" }\n" {
				t.Errorf("a key no entry holds (mode %d, held %v): %q, %v; want it read as a key", mode, held, dump, err)
			}
		}
	}
	c := refusalNamed(t, "a ref code 4")
	file, cs := c.fileOf(t, all)
	judge{t}.expect(c.name, cs, file, binwire.Strict, verdictWant{c.variant, c.offset, c.text(labelOf(cs))})
}

// tsLists: a list file (kind 1) whose chunk is not held is wholeFile right after the head, before its first chunk, as a value file is; a keyed list's is notAttached (BINARY.md §6.4).
func tsLists(t *testing.T, all map[string]sample) {
	t.Helper()
	c := mustSample(t, all, "fix.capped")
	n, dir := len(c.file), dirAt(c.file)
	past := set32(dir, n+8)(slices.Clone(c.file))
	judge{t}.expect("a list's chunk past the length", c, past, binwire.Strict,
		verdictWant{"chunkEnd", int64(dir), diag.E8154.TextChunkEnd(labelOf(c), int64(dir), 0)})
	judge{t}.expect("a list's chunk past the length", c, past, binwire.TypeScript,
		verdictWant{"wholeFile", -1, diag.E8154.TextWholeFile(labelOf(c), int64(n+8), int64(n))})
	long := longList(t, c)
	end0, end1 := u32(long.file, dir), u32(long.file, dir+8)
	cut := stale(headSize(long.file)+9, 1)(slices.Clone(long.file[:end0]))
	judge{t}.expect("a list's first chunk flipped, the second not given", long, cut, binwire.Strict,
		verdictWant{"chunkEnd", int64(dir + 8), diag.E8154.TextChunkEnd(labelOf(long), int64(dir+8), 1)})
	judge{t}.expect("a list's first chunk flipped, the second not given", long, cut, binwire.TypeScript,
		verdictWant{"wholeFile", -1, diag.E8154.TextWholeFile(labelOf(long), int64(end1), int64(end0))})
	k := mustSample(t, all, "fix.swatches")
	kn, kh, kdir := len(k.file), headSize(k.file), dirAt(k.file)
	judge{t}.expect("a keyed list's chunk past the length", k, set32(kdir, kn+8)(slices.Clone(k.file)), binwire.TypeScript,
		verdictWant{"notAttached", -1, diag.E8154.TextNotAttached(labelOf(k), 0, int64(kh), int64(kn+8))})
}

// longList is fix.capped's list without its count refinement, 300 elements in two chunks.
func longList(t *testing.T, c sample) sample {
	t.Helper()
	v := *c.v
	v.Type.Range = nil
	l := *v.V.(*value.List)
	l.Elems = slices.Repeat(l.Elems[:1], 300)
	v.V = &l
	b, err := binwire.Encode(&binwire.Input{Pkg: c.p, Value: &v})
	if err != nil || chunkCount(b) != 2 {
		t.Fatalf("a list of 300: %d chunks, %v", chunkCount(b), err)
	}
	return sample{p: c.p, v: &v, file: b}
}
