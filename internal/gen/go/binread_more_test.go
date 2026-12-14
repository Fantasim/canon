package gogen_test

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
)

// The q projects the tests write: one keyed list few of Items, its level refined and its count too.
const (
	binqModule   = "example.com/binq"
	binqDrv      = "testdata/binread/drvq/main.go"
	binqValue    = "few"
	binqFile     = "bin/few.cbin"
	binqProject  = "project binq {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n  }\n  go_module {\n    out: \"" + binqModule + "\"\n  }\n}\n"
	binqHead     = "package q\n\n/// An element.\nrecord Item {\n  /// The key.\n  id: String\n  /// A refined level.\n  level: Int(1..=%d)\n}\n\n/// The rows.\nlet few: [Item]%s keyed by id = [\n"
	binqRow      = "  { id: \"i%d\", level: %d },\n"
	binqTail     = "]\n\nemit json { out: \"@out/json/\" }\nemit bin { out: \"@out/bin/\" }\nemit go { out: \"@out/go/q\", package: \"q\", mode: data }\n"
	binqCountCap = "(..=%d)"
	allocMode    = "-alloc"
)

// binq is one q project built: its Go module's files, its value's IR and file.
type binq struct {
	files map[string][]byte
	bv    binValue
}

// newBinq writes and builds a q project of n rows, each of level, level refined to ..=max, the count refined by count ("" for none).
func newBinq(t *testing.T, n, level, max int, count string) *binq {
	t.Helper()
	var src strings.Builder
	fmt.Fprintf(&src, binqHead, max, count)
	for i := range n {
		fmt.Fprintf(&src, binqRow, i, level)
	}
	src.WriteString(binqTail)
	return newBinqSource(t, src.String())
}

// newBinqSource writes and builds a q project of package q's source src, whose value is few.
func newBinqSource(t *testing.T, src string) *binq {
	t.Helper()
	dir := t.TempDir()
	for path, text := range map[string]string{"project.canon": binqProject, "q/q.canon": src} { //canon:unordered each file alone
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, path), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := projectFiles(t, dir, diag.W1002.Def().Code)
	files["go.mod"] = []byte("module " + binqModule + "\n\ngo " + goVersion(t) + "\n")
	a, err := openProject(t, dir).Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	q := &binq{files: files}
	for _, p := range a.IR() {
		for _, v := range p.Values {
			q.bv = binValue{p: p, v: v, file: files[binqFile]}
		}
	}
	return q
}

// driver builds q's driver and is its path.
func (q *binq) driver(t *testing.T) string {
	t.Helper()
	files := map[string][]byte{"drv/main.go": readText(t, binqDrv)}
	for _, p := range sortedPaths(q.files) {
		files[p] = q.files[p]
	}
	dir := writeModule(t, files, "", "", nil)
	exe := filepath.Join(dir, binReadExe)
	run(t, dir, exec.Command("go", "build", "-o", exe, "./drv"))
	return exe
}

// open is the driver's verdict on file.
func openWith(t *testing.T, exe string, file []byte, args ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), binqValue+".cbin")
	if err := os.WriteFile(path, file, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(exe, append(args, path)...).Output()
	if err != nil {
		t.Fatalf("driver: %v", err)
	}
	return strings.TrimSuffix(string(out), "\n")
}

// oracle is binwire's verdict on file read as q's value, labelled as the driver's Load labels it (its path is the file's name in the test's directory: the label is compared after it).
func (q *binq) oracle(t *testing.T, file []byte) (string, string) {
	t.Helper()
	_, err := binwire.Verdict(q.bv.p, q.bv.v, file, binwire.Reader{Label: binqValue + ".cbin"})
	if err == nil {
		return okVerdict, ""
	}
	var refusal *binwire.RefusalError
	if !errors.As(err, &refusal) {
		t.Fatal(err)
	}
	return refusal.Text(binqValue + ".cbin"), refusal.Variant
}

// expect requires the driver's verdict on file to be binwire's, of variant.
func (q *binq) expect(t *testing.T, exe, name string, file []byte, variant string) {
	t.Helper()
	got := openWith(t, exe, file)
	want, v := q.oracle(t, file)
	if v != variant || got != want {
		t.Errorf("%s: the Go reader says %q, binwire %q (%s), want %s", name, got, want, v, variant)
	}
}

// CODEGEN.md §5.15 (ADR-0028 §7 test 7): a file whose value a reader-side narrowed refinement refuses, built from the wider source, the reader generated from the narrowed one under the same $schema, is refused at Open, never at a getter.
func TestBinRefinements(t *testing.T) {
	wide, narrow := newBinq(t, 2, 50, 99, ""), newBinq(t, 2, 5, 10, "")
	if wide.bv.v.Schema != narrow.bv.v.Schema {
		t.Fatalf("a refinement changed $schema: %s and %s (FINGERPRINT.md §5)", wide.bv.v.Schema, narrow.bv.v.Schema)
	}
	got := openWith(t, narrow.driver(t), wide.bv.file)
	want, variant := narrow.oracle(t, wide.bv.file)
	if variant != "value" || got != want || !strings.Contains(got, ": Item.level: ") || !strings.Contains(got, " 1..=10;") {
		t.Errorf("got %q, want binwire's %q (value)", got, want)
	}
}

// BINARY.md §6.1 step 14 (adjudication R5; ADR-0028 §7 test 22): a keyed list typed with ..=500 whose head says 501 rows, with a bad row in chunk 0, is `elementCount` with the value's name as its site, at open, before the chunk's fault.
func TestBinRowCountRefinement(t *testing.T) {
	wide, capped := newBinq(t, 501, 1, 99, ""), newBinq(t, 1, 1, 99, fmt.Sprintf(binqCountCap, 500))
	if wide.bv.v.Schema != capped.bv.v.Schema {
		t.Fatalf("a count refinement changed $schema")
	}
	file := sealed(wide.bv.file, setByte(wide.bv.itemAt(t, "few[0].level"), 0))
	exe := capped.driver(t)
	want, variant := capped.oracle(t, file)
	got := openWith(t, exe, file)
	if variant != "elementCount" || got != want || !strings.HasPrefix(got, binqValue+".cbin: byte 20: few: ") || !strings.Contains(got, " ..=500;") {
		t.Errorf("got %q, want binwire's %q (elementCount)", got, want)
	}
}

// sealHead rewrites only the head's checksum of b, its head H bytes long.
func sealHead(b []byte) []byte {
	h := int(binary.LittleEndian.Uint32(b[headSizeAt:]))
	binary.LittleEndian.PutUint32(b[h-headTail:], crc32.Checksum(b[:h-headTail], castagnoli))
	return b
}

// BINARY.md §6.1, §6.2 (BIN-24; ADR-0028 §7 test 15, the ties of a file of two chunks): a row fault in chunk 0 beside a bad checksum of chunk 1 is the row's; a key-text fault of key 1 beside a bad key end of key 3 is `keyText`; an order entry repeated is `order`, not `keyTwice`; a bad schema beside a bad kind is `schema`.
func TestBinOrderTiesHead(t *testing.T) {
	q := newBinq(t, 300, 7, 99, "")
	exe, file := q.driver(t), q.bv.file
	l := layoutOf(file)
	keys := l.dir + l.chunks*dirEntryWidth
	text := keys + 300*u32Width
	order := padTo8(text + int(binary.LittleEndian.Uint32(file[keys+299*u32Width:]))) // the order follows the keys' padding
	level := q.bv.itemAt(t, "few[0].level")
	badChunk1 := func(b []byte) []byte { b[l.dir+dirEntryWidth+u32Width] ^= 1; return sealHead(b) }
	q.expect(t, exe, "a row fault in chunk 0, a bad checksum of chunk 1", badChunk1(sealed(file, setByte(level, 0))), "value")
	q.expect(t, exe, "key 1's text, key 3's end", sealed(file, setByte(text+int(binary.LittleEndian.Uint32(file[keys:])), 0xff), setU32(keys+3*u32Width, 1)), "keyText")
	q.expect(t, exe, "an order entry repeated", sealed(file, setU32(order+u32Width, binary.LittleEndian.Uint32(file[order:]))), "order")
	last := schemaTextAt + int(binary.LittleEndian.Uint16(file[schemaLenAt:])) - 1
	q.expect(t, exe, "a bad schema and a bad kind", sealed(file, setByte(last, otherHex(file[last])), setByte(12, 3)), "schema")
}

// BINARY.md §6.3 (BIN-24; ADR-0028 §7 test 15, the ties of a row): a map's repeated key 2 beside a refinement failure of key 5 is `keyRepeat`; an absent Bool's value bit beside a bad UTF-8 field before it is `absentBit`; a string whose non-minimal length also runs past the row is `varintPadded`; a spare bit of a [Bool] list beside a fault of the next field is `bitSet`; a keyed list's repeated key at element 2 beside a fault of a later field of element 2 is that field's fault.
func TestBinOrderTiesRow(t *testing.T) {
	b := newBinRead(t)
	recs := b.values["recs"].file
	tags := b.at(t, "recs", "recs[0].tags")
	area2, id2 := b.at(t, "recs", "recs[1]"), b.at(t, "recs", "recs[1].id")
	note := b.at(t, "recs", "recs[0].note")
	bits := b.at(t, "recs", "recs[0].bits")
	i3 := b.rowString("recs", "i3")
	b.checkCases(t, []readCase{
		{"key 2 repeats, key 5 is past its refinement", "recs", sealed(recs, setByte(tags+1+2*2, 0), setByte(tags+1+5*2, 40)), "keyRepeat"},
		{"an absent Bool's value bit, a bad string before it", "recs", sealed(recs, setByte(area2, recs[area2]|1<<2), setByte(id2+1, 0xff)), "absentBit"},
		{"a padded length running past the row", "recs", sealed(recs, setByte(note, 0xff), setByte(note+1, 0)), "varintPadded"},
		{"a spare bit of [Bool], a fault of the next field", "recs", sealed(recs, setByte(bits+1, 0x0d), setByte(bits+2, 9)), "bitSet"},
		{"element 2 repeats, its n is a fault", "recs", sealed(recs, replaceAt(i3+1, "i1"), setByte(i3+3, 0x80), setByte(i3+4, 0)), "varintPadded"},
	})
}

// otherHex is a lowercase hexadecimal digit other than c.
func otherHex(c byte) byte {
	if c == '0' {
		return '1'
	}
	return '0'
}
