package gogen_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
)

// The binread project: package br's values, read by its generated data reader (ADR-0028 §7 tests).
const (
	binReadSrc    = "testdata/binread/src"
	binReadDrv    = "testdata/binread/drv/main.go"
	binReadSmoke  = "testdata/binread/smoke/keep_test.go"
	binReadModule = "example.com/binread"
	binReadPkg    = "br"
	binReadBins   = "bin/"
	binReadExe    = "drv.exe"
	openMode      = "open"
	snapMode      = "snap"
	escapedLine   = `\n`
)

// binReadHeld is Go's held set for br (BINARY.md §6.3): lib's baked table, whose closed id br holds.
var binReadHeld = binwire.Held{"lib.ranks": {"low": true, "high": true}}

// binRead is the binread project built: its Go module, br's values with their files, and the driver's path.
type binRead struct {
	files  map[string][]byte
	values map[string]binValue
	exe    string
}

// newBinRead builds binread through the real pipeline, encodes nothing itself (emit bin's files are the build's), and builds the driver.
func newBinRead(t *testing.T) *binRead {
	t.Helper()
	files := projectFiles(t, binReadSrc)
	files["go.mod"] = []byte("module " + binReadModule + "\n\ngo " + goVersion(t) + "\n")
	b := &binRead{files: files, values: map[string]binValue{}}
	a, err := openProject(t, binReadSrc).Analyze(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range a.IR() {
		if p.Name != binReadPkg {
			continue
		}
		for _, v := range p.Values {
			b.values[v.Name] = binValue{p: p, v: v, file: files[binReadBins+v.Name+".cbin"]}
		}
	}
	return b
}

// module writes the module with the driver and the extra files, and is its directory.
func (b *binRead) module(t *testing.T, extra map[string][]byte) string {
	t.Helper()
	files := map[string][]byte{"drv/main.go": readText(t, binReadDrv)}
	for _, p := range sortedPaths(b.files) {
		files[p] = b.files[p]
	}
	for _, p := range sortedPaths(extra) {
		files[p] = extra[p]
	}
	return writeModule(t, files, "", "", nil)
}

// driver builds the driver into dir.
func (b *binRead) driver(t *testing.T) string {
	t.Helper()
	if b.exe == "" {
		dir := b.module(t, nil)
		b.exe = filepath.Join(dir, binReadExe)
		run(t, dir, exec.Command("go", "build", "-o", b.exe, "./drv"))
	}
	return b.exe
}

// drive runs the driver on lines, one verdict each.
func (b *binRead) drive(t *testing.T, lines ...string) []string {
	t.Helper()
	cmd := exec.Command(b.driver(t))
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("driver: %v", err)
	}
	got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	for i := range got {
		got[i] = strings.ReplaceAll(got[i], escapedLine, "\n")
	}
	return got
}

// oracle is binwire's verdict on file as br's value name, labelled as Open labels it, with Go's held set: "ok", or the refusal's text and variant.
func (b *binRead) oracle(t *testing.T, name string, file []byte) (string, string) {
	t.Helper()
	bv := b.values[name]
	label := name + ".cbin"
	_, err := binwire.Verdict(bv.p, bv.v, file, binwire.Reader{Label: label, Held: binReadHeld})
	if err == nil {
		return okVerdict, ""
	}
	var refusal *binwire.RefusalError
	if !errors.As(err, &refusal) {
		t.Fatalf("%s: %v", name, err)
	}
	return refusal.Text(label), refusal.Variant
}

// readCase is a file opened as a value, and the variant its refusal must be.
type readCase struct {
	name, value string
	file        []byte
	variant     string
}

// checkCases opens each case through the generated reader and requires binwire's verdict, of the case's variant.
func (b *binRead) checkCases(t *testing.T, cases []readCase) {
	t.Helper()
	lines := make([]string, len(cases))
	for i, c := range cases {
		lines[i] = strings.Join([]string{openMode, c.value, hex.EncodeToString(c.file)}, fieldSep)
	}
	got := b.drive(t, lines...)
	for i, c := range cases {
		want, variant := b.oracle(t, c.value, c.file)
		if variant != c.variant {
			t.Errorf("%s: binwire says %s (%s), the case wants %s", c.name, variant, want, c.variant)
		}
		if got[i] != want {
			t.Errorf("%s: the Go reader says\n%s\nbinwire\n%s", c.name, got[i], want)
		}
	}
}

// at is the offset of the item labelled label in value's file.
func (b *binRead) at(t *testing.T, value, label string) int { return b.values[value].itemAt(t, label) }

// rowString is the offset of the first byte of the string s written in value's rows (its length byte), -1 for none.
func (b *binRead) rowString(value, s string) int {
	file := b.values[value].file
	h := layoutOf(file).h
	i := bytes.Index(file[h:], append([]byte{byte(len(s))}, s...))
	if i < 0 {
		return -1
	}
	return h + i
}

// replaceAt is an edit writing s over the bytes at offset at.
func replaceAt(at int, s string) edit {
	return func(b []byte) []byte { copy(b[at:], s); return b }
}

// BINARY.md §6.3, CODEGEN.md §5.8, §5.9 (ADR-0028 §7 test 8): a same-value ref whose key the key column lacks is `noEntry`; a ref held as another package's closed id naming no entry, and a coded ref whose code is within its code type but no member's, are `unknownValue`; a coded ref past its code type is `intRange`.
func TestBinRefs(t *testing.T) {
	b := newBinRead(t)
	recs := b.values["recs"].file
	peer := b.rowString("recs", "r2")
	rank := b.rowString("recs", "low")
	badge := b.at(t, "recs", "recs[0].badge")
	b.checkCases(t, []readCase{
		{"the file as built", "recs", recs, ""},
		{"a peer naming no row", "recs", sealed(recs, replaceAt(peer+2, "9")), "noEntry"},
		{"a rank lib does not hold", "recs", sealed(recs, replaceAt(rank+1, "lox")), "unknownValue"},
		{"a badge code no member holds", "recs", sealed(recs, setByte(badge, 3)), "unknownValue"},
		{"a badge code past UInt8", "recs", sealed(recs, setByte(badge, 0x80), setByte(badge+1, 0x02)), "intRange"},
	})
}

// CODEGEN.md §5.11 (ADR-0028 D9, adjudication C2; test 8): a snapshot ref into another value lacking its key is `noEntry` labelled with the referring file; a snapshot whose first file has a bad head and whose second file is missing reports the head, its files read and head-checked in turn.
func TestBinSnapshotRefs(t *testing.T) {
	b := newBinRead(t)
	lefts, rights := b.values["lefts"].file, b.values["rights"].file
	to := b.rowString("lefts", "y")
	dir := t.TempDir()
	write := func(sub, name string, file []byte) string {
		d := filepath.Join(dir, sub)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if file != nil {
			if err := os.WriteFile(filepath.Join(d, name), file, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return d
	}
	missing := write("missing", "lefts.cbin", sealed(lefts, setByte(headSizeAt, 3)))
	noKey := write("nokey", "lefts.cbin", sealed(lefts, replaceAt(to+1, "z")))
	write("nokey", "rights.cbin", rights)
	missing, noKey = snapArg(missing), snapArg(noKey)
	got := b.drive(t, snapMode+fieldSep+missing, snapMode+fieldSep+noKey)
	bad := b.values["lefts"]
	head := snapLabel(missing, "lefts.cbin")
	_, err := binwire.Verdict(bad.p, bad.v, sealed(lefts, setByte(headSizeAt, 3)), binwire.Reader{Label: head})
	var refusal *binwire.RefusalError
	if !errors.As(err, &refusal) || got[0] != refusal.Text(head) {
		t.Errorf("bad head, then a missing file: got %q, want the head's refusal %v", got[0], err)
	}
	label := snapLabel(noKey, "lefts.cbin")
	if !strings.HasPrefix(got[1], label+": ") || !strings.Contains(got[1], "Link.to: ") || !strings.Contains(got[1], " z;") {
		t.Errorf("a ref into rights lacking its key: got %q, want noEntry of z at Link.to, labelled %s", got[1], label)
	}
}

// snapArg is dir as the driver receives it: with slashes only, which every host accepts. The driver prints a newline of its output as `\n` and drive reads that text back as a newline, so a Windows directory such as `C:\t\004\nokey` would come back with a newline in the label.
func snapArg(dir string) string {
	return strings.ReplaceAll(dir, `\`, "/")
}

// CODEGEN.md §5.11 (the label `<dir>/<value>.cbin`): a directory the driver receives has no backslash, so that drive's reading of `\n` as a newline cannot touch a label.
func TestSnapArg(t *testing.T) {
	for _, c := range []struct{ name, dir, want string }{
		{"a slash directory", "/tmp/004/nokey", "/tmp/004/nokey"},
		{"a backslash directory with an n after a backslash", `C:\Users\r\004\nokey`, "C:/Users/r/004/nokey"},
	} {
		got := snapArg(c.dir)
		if got != c.want || strings.Contains(snapLabel(got, "lefts.cbin"), escapedLine) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// snapLabelSep joins a snapshot's directory to a file's name in the label of a refusal (CODEGEN.md §5.11: `<dir>/<value>.cbin`), whatever the host's separator.
const snapLabelSep = "/"

// snapLabel is the label the generated snapshot reader gives `name` in `dir`: dir, a slash, name, never the host's separator.
func snapLabel(dir, name string) string {
	return dir + snapLabelSep + name
}

// CODEGEN.md §5.11 (the label `<dir>/<value>.cbin`): a directory written with backslashes keeps them and gains one slash.
func TestSnapLabel(t *testing.T) {
	for _, c := range []struct{ name, dir, want string }{
		{"a slash directory", "/tmp/004/missing", "/tmp/004/missing/lefts.cbin"},
		{"a backslash directory", `C:\t\004\missing`, `C:\t\004\missing/lefts.cbin`},
		{"a mixed directory", `C:\t/004\nokey`, `C:\t/004\nokey/lefts.cbin`},
	} {
		if got := snapLabel(c.dir, "lefts.cbin"); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// BINARY.md §4.11, §6.3, D10 (D-BINDEPTAG; test 9): a tag disagreeing with an in-record discriminant is `armMismatch` at the tag, reported after a fault of a later field of the same record; a tag disagreeing with a discriminant read through a ref is accepted, read as the tag's arm, and the package holds no branch table; a Never arm is `arm`.
func TestBinDependentTag(t *testing.T) {
	b := newBinRead(t)
	recs := b.values["recs"].file
	kind := b.at(t, "recs", "recs[0].kind")
	tag := b.at(t, "recs", "recs[0].p")
	q := b.at(t, "recs", "recs[0].q")
	later := b.rowString("recs", "s1")
	b.checkCases(t, []readCase{
		{"a tag differing from kind", "recs", sealed(recs, setByte(kind, 1)), "armMismatch"},
		{"a tag differing from kind, then a later fault", "recs", sealed(recs, setByte(kind, 1), setByte(later+1, 0xff)), "utf8"},
		{"a Never arm", "recs", sealed(recs, setByte(tag, 2)), "arm"},
		{"a tag differing from the shape a ref reaches", "recs", sealed(recs, setByte(q, 1), setByte(q+1, 0)), ""},
	})
	src := string(b.files["go/br/br.gen.go"])
	if strings.Contains(src, "branches") {
		t.Errorf("data mode holds a key-to-branch table (DECISIONS 350, 636)")
	}
}

// ADR-0028 §7 tests 11 and 8 (D2, D9): the module's own test overwrites the bytes Open read and dumps every row again, unchanged; the snapshot resolves a ref across its values.
func TestBinKeepsNoBytes(t *testing.T) {
	b := newBinRead(t)
	dir := b.module(t, map[string][]byte{"go/br/keep_test.go": readText(t, binReadSmoke)})
	run(t, dir, exec.Command("go", "vet", "./..."))
	run(t, dir, exec.Command("go", "test", "-race", "-count=1", "./go/br"))
}
