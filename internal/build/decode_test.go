package build_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/project"
	"github.com/fantasim/canonlang/internal/source"
)

const (
	headSizeAt     = 16
	checksumTail   = 8
	decodeProject  = "p/project.canon"
	decodePkg      = "p/a/a.canon"
	decodeOut      = "p/out/use.cbin"
	decodeLabel    = "out/use.cbin"
	decodeBigName  = "/p/out/big.cbin"
	decodeBigLabel = "out/big.cbin"
	decodeBadName  = "/p/out/bad.cbin"
	decodeBadLabel = "out/bad.cbin"
)

// decodeSource is a package whose value `use` refs an entry of the table `specs`; its files are `out/use.cbin` and `out/specs.cbin`.
func decodeSource(entries, ref string) string {
	return "/// A.\npackage a\n\n/// A spec.\nrecord Spec {\n  /// A weight.\n  w: Int\n}\n\n/// The specs.\nlet specs: table Spec = { " + entries + " }\n\n" +
		"/// A use.\nrecord Use {\n  /// The ref.\n  spec: ref specs\n}\n\n/// The use.\nlet use: Use = { spec: " + ref + " }\n\n" +
		"emit bin { out: \"@out/\", values: [use] }\n"
}

// builtDecode is the tree of source, built, and the project over it.
func builtDecode(t *testing.T, fsys mapFS) *build.Project {
	t.Helper()
	p, err := build.Open(fsys, "/p", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := p.Build(context.Background(), build.BuildOptions{}); err != nil || res.Summary.Errors != 0 {
		t.Fatalf("build: %v, %v", err, res)
	}
	return p
}

// decodeTree is the tree of source with its built `use.cbin`.
func decodeTree(t *testing.T, src string) mapFS {
	t.Helper()
	fsys := mapFS{decodeProject: file(outProject), decodePkg: file(src)}
	builtDecode(t, fsys)
	return fsys
}

// decodeOf is Decode of the display path file over p, every package selected.
func decodeOf(t *testing.T, p *build.Project, file string) *build.DecodeResult {
	t.Helper()
	res, err := p.Decode(context.Background(), file, nil)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// ADR-0028 §4 BUILD-DECODE, CLI.md §3.20, WIRE.md §8.2: the document of a decoded `.cbin` is the bytes `emit json` wrote for the same value, `$fns` and the method keys included.
func TestDecodePipelineEqualsJSON(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "examples", "pipeline", "potion.canon"))
	if err != nil {
		t.Fatal(err)
	}
	fsys := mapFS{decodeProject: file(outProject), "p/pipeline/potion.canon": file(pipelineSource(string(src)))}
	for _, name := range []string{"II_POT_HEAL_L.json", "II_POT_HEAL_S.json"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "examples", "pipeline", "data", name))
		if err != nil {
			t.Fatal(err)
		}
		fsys["p/pipeline/data/"+name] = file(string(data))
	}
	p := builtDecode(t, fsys)
	res := decodeOf(t, p, "out/potions.cbin")
	if res.Check.Summary.Errors != 0 || res.Value != "potions" || res.Package != "pipeline" || res.IRValue == nil || res.IRPkg == nil {
		t.Fatalf("decode: %+v %v", res, res.Check.List)
	}
	if want := fsys["p/out/potions.json"].Data; !bytes.Equal(res.Document, want) {
		t.Errorf("document differs from potions.json:\n%s\nwant\n%s", res.Document, want)
	}
}

// pipelineSource is the pipeline example's source with its emits replaced by one json and one bin emit of `potions`, and the studio import and view left out.
func pipelineSource(src string) string {
	out := bytes.Buffer{}
	skip := false
	for _, line := range bytes.SplitAfter([]byte(src), []byte("\n")) {
		text := string(line)
		switch {
		case text == "import studio\n", len(text) >= 4 && text[:4] == "emit":
		case len(text) >= 5 && text[:5] == "view ":
			skip = true
		case skip && text == "}\n":
			skip = false
		case !skip:
			out.Write(line)
		}
	}
	out.WriteString("emit json { out: \"@out/potions.json\", values: [potions] }\nemit bin { out: \"@out/\", values: [potions] }\n")
	return out.String()
}

// ADR-0028 §4 BUILD-DECODE, BINARY.md §6.1, CLI.md §3.20: a file whose identifier no value an `emit bin` of the selection writes has is `E8154` `noValue`, with no package.
func TestDecodeNoValue(t *testing.T) {
	fsys := decodeTree(t, decodeSource("x { w: 1 }", "x"))
	other := mapFS{decodeProject: file(outProject), decodePkg: file("/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\nemit bin { out: \"@out/\" }\n"), "p/out/use.cbin": fsys[decodeOut]}
	p, err := build.Open(other, "/p", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res := decodeOf(t, p, decodeLabel)
	if res.Value != "" || res.Package != "" || res.IRValue != nil || res.Schema == "" || res.Document != nil {
		t.Errorf("a file with no value: %+v", res)
	}
	got := onlyE8154(t, res)
	if got.Package != "" || got.Span != (source.Span{}) {
		t.Errorf("noValue finding has a package or span: %+v", got)
	}
	if want := e8154Message(t, "noValue", decodeLabel, res.Schema); got.Message != want {
		t.Errorf("message %q, want %q", got.Message, want)
	}
}

// e8154Message is the message of E8154's variant with args, the registry's.
func e8154Message(t *testing.T, variant string, args ...any) string {
	t.Helper()
	b, err := diag.E8154.AtVariant(variant, args...)
	if err != nil {
		t.Fatal(err)
	}
	bag := diag.NewBag(&source.FileSet{}, "")
	b.Report(bag)
	return bag.Findings()[0].Message
}

// onlyE8154 is the one finding of res, an E8154.
func onlyE8154(t *testing.T, res *build.DecodeResult) diag.Finding {
	t.Helper()
	if len(res.Check.List) != 1 || res.Check.List[0].Code != diag.E8154.Def().Code || res.Check.Summary.Errors != 1 {
		t.Fatalf("findings %v, summary %+v", res.Check.List, res.Check.Summary)
	}
	return res.Check.List[0]
}

// ADR-0028 §4 BUILD-DECODE, BINARY.md §6.1 step 6, §6.5: a flipped head byte is the `headChecksum` finding, in no package (the head is read before a value is matched), its text what binwire.Verdict gives under the display label.
func TestDecodeReaderVariant(t *testing.T) {
	fsys := decodeTree(t, decodeSource("x { w: 1 }", "x"))
	intact := decodeOf(t, openDecode(t, fsys), decodeLabel)
	data := bytes.Clone(fsys[decodeOut].Data)
	data[checksummedByte(data)] ^= 1
	fsys[decodeOut] = file(string(data))
	p, err := build.Open(fsys, "/p", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res := decodeOf(t, p, decodeLabel)
	got := onlyE8154(t, res)
	_, verr := binwire.Verdict(intact.IRPkg, intact.IRValue, data, binwire.Reader{Label: decodeLabel})
	var refusal *binwire.RefusalError
	if !errors.As(verr, &refusal) || refusal.Variant != "headChecksum" {
		t.Fatalf("verdict %v, want headChecksum", verr)
	}
	if got.Message != refusal.Text(decodeLabel) || got.Package != "" || got.Span != (source.Span{}) || res.Document != nil || res.Value != "" || res.IRValue != nil {
		t.Errorf("finding %+v, result %+v, want %q", got, res, refusal.Text(decodeLabel))
	}
}

// checksummedByte is the index of the last byte the head checksum covers: the head's size H is the u32 at offset 16, the CRC sits at H-8 (BINARY.md §6.1).
func checksummedByte(data []byte) int {
	head := int(binary.LittleEndian.Uint32(data[headSizeAt:]))
	return head - checksumTail - 1
}

// sizedFS is a file system where one name is stat'ed as past 2^30 bytes and read at all would fail the test.
type sizedFS struct {
	mapFS
	reads []string
}

type bigInfo struct{ fs.FileInfo }

func (bigInfo) Size() int64 { return binwire.MaxFileBytes + 8 }

func (s *sizedFS) Stat(name string) (fs.FileInfo, error) {
	info, err := s.mapFS.Stat(name)
	if err != nil || name != decodeBigName {
		return info, err
	}
	return bigInfo{info}, nil
}

func (s *sizedFS) ReadFile(name string) ([]byte, error) {
	if name == decodeBigName {
		s.reads = append(s.reads, name)
	}
	return s.mapFS.ReadFile(name)
}

// ADR-0028 §4 BUILD-DECODE, CLI.md §3.20, BINARY.md §6.1 step 1: a file whose Stat size is past 2^30 bytes is `E8154` `length`, and ReadFile is never called on it.
func TestDecodeTooLarge(t *testing.T) {
	fsys := &sizedFS{mapFS: decodeTree(t, decodeSource("x { w: 1 }", "x"))}
	fsys.mapFS["p/out/big.cbin"] = file("small")
	p, err := build.Open(fsys, "/p", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res := decodeOf(t, p, decodeBigLabel)
	got := onlyE8154(t, res)
	want := e8154Message(t, "length", decodeBigLabel, int64(binwire.MaxFileBytes+8))
	if len(fsys.reads) != 0 || got.Message != want || got.Package != "" || res.Schema != "" {
		t.Errorf("reads %v, finding %+v, want %q", fsys.reads, got, want)
	}
}

// ADR-0028 §4 BUILD-DECODE, CLI.md §3.20: a file that cannot be stat'ed or read is a usage error (ErrBadFile), before any check.
func TestDecodeUnreadable(t *testing.T) {
	p := builtDecode(t, mapFS{decodeProject: file(outProject), decodePkg: file(decodeSource("x { w: 1 }", "x"))})
	for _, name := range []string{"out/missing.cbin", "out", "../outside"} {
		if res, err := p.Decode(context.Background(), name, nil); !errors.Is(err, build.ErrBadFile) || res != nil {
			t.Errorf("%s: %v, %v", name, res, err)
		}
	}
}

// ADR-0028 §4 BUILD-DECODE, BINARY.md §6.3, §6.5, CLI.md §3.20: every non-coded table of the checked packages is held, so a ref key the project's table lacks is `unknownValue`.
func TestDecodeHeld(t *testing.T) {
	built := decodeTree(t, decodeSource("x { w: 1 }\n  y { w: 2 }", "x"))
	ok := decodeOf(t, openDecode(t, built), decodeLabel)
	if ok.Check.Summary.Errors != 0 || ok.Document == nil {
		t.Fatalf("the file against its own project: %v", ok.Check.List)
	}
	narrow := decodeTree(t, decodeSource("y { w: 2 }", "y"))
	narrow[decodeOut] = built[decodeOut]
	res := decodeOf(t, openDecode(t, narrow), decodeLabel)
	got := onlyE8154(t, res)
	_, verr := binwire.Verdict(res.IRPkg, res.IRValue, built[decodeOut].Data, binwire.Reader{Label: decodeLabel, Held: binwire.Held{"a.specs": {"y": true}}})
	var refusal *binwire.RefusalError
	if !errors.As(verr, &refusal) || refusal.Variant != "unknownValue" {
		t.Fatalf("verdict %v, want unknownValue", verr)
	}
	if got.Message != refusal.Text(decodeLabel) || got.Package != "a" {
		t.Errorf("finding %+v, want %q", got, refusal.Text(decodeLabel))
	}
}

// openDecode is the project over fsys.
func openDecode(t *testing.T, fsys mapFS) *build.Project {
	t.Helper()
	p, err := build.Open(fsys, "/p", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// ADR-0028 §4 BUILD-DECODE, CLI.md §3.20: the selection is checked as Check does, an error finding stops the decode there, with no document.
func TestDecodeCheckErrorStops(t *testing.T) {
	fsys := decodeTree(t, decodeSource("x { w: 1 }", "x"))
	fsys[decodePkg] = file(decodeSource("x { w: 1 }", "nope"))
	res := decodeOf(t, openDecode(t, fsys), decodeLabel)
	if res.Check.Summary.Errors == 0 || res.Document != nil || res.Schema != "" {
		t.Errorf("a check error: %+v", res)
	}
}

// crossSources is a package `a` whose `use` refs the table `b.specs`, which `b` holds and no emit writes; `entries` are b's and `ref` is use's.
func crossSources(entries, ref string) mapFS {
	return mapFS{
		decodeProject: file(outProject),
		"p/b/b.canon": file("/// B.\npackage b\n\n/// A spec.\nrecord Spec {\n  /// A weight.\n  w: Int\n}\n\n/// The specs.\nlet specs: table Spec = { " + entries + " }\n"),
		decodePkg:     file("/// A.\npackage a\n\nimport b\n\n/// A use.\nrecord Use {\n  /// The ref.\n  spec: ref b.specs\n}\n\n/// The use.\nlet use: Use = { spec: " + ref + " }\n\nemit bin { out: \"@out/\", values: [use] }\n"),
	}
}

// ADR-0028 §4 BUILD-DECODE, BINARY.md §6.3, ORCHESTRATOR G2: a table of an imported package that writes nothing is held too, whether the selection is every package or `a` alone.
func TestDecodeHeldImported(t *testing.T) {
	built := crossSources("x { w: 1 }\n  y { w: 2 }", "x")
	builtDecode(t, built)
	narrow := crossSources("y { w: 2 }", "y")
	narrow[decodeOut] = built[decodeOut]
	for _, sel := range [][]string{nil, {"a"}} {
		res, err := openDecode(t, narrow).Decode(context.Background(), decodeLabel, sel)
		if err != nil {
			t.Fatal(err)
		}
		got := onlyE8154(t, res)
		if res.Package != "a" || got.Package != "a" || !strings.Contains(got.Message, "unknown value x") || res.Document != nil {
			t.Errorf("selection %v: finding %+v, result %+v", sel, got, res)
		}
	}
}

// ADR-0028 §4 BUILD-DECODE, CLI.md §3.20: among the values an `emit bin` of the selection writes, the first in declaration order with the file's identifier wins; a value only `emit json` writes and a value of an unselected package match nothing.
func TestDecodeCandidates(t *testing.T) {
	base := decodeSource("x { w: 1 }", "x")
	both := strings.Replace(strings.Replace(base, "emit bin", "/// Again.\nlet again: Use = { spec: x }\n\nemit bin", 1), "[use]", "[use, again]", 1)
	twice := mapFS{decodeProject: file(outProject), decodePkg: file(both)}
	built := openDecode(t, twice)
	if res, err := built.Build(context.Background(), build.BuildOptions{}); err != nil || res.Summary.Errors != 0 {
		t.Fatalf("build: %v, %v", err, res)
	}
	res := decodeOf(t, built, decodeLabel)
	again := decodeOf(t, built, "out/again.cbin")
	if res.Schema == "" || res.Schema != again.Schema || res.Value != "use" || again.Value != "use" {
		t.Errorf("two values of one identifier: %q %q, matched %q and %q", res.Schema, again.Schema, res.Value, again.Value)
	}
	jsonOnly := mapFS{decodeProject: file(outProject), decodePkg: file(strings.Replace(base, "emit bin", "emit json", 1)), decodeOut: twice[decodeOut]}
	if got := decodeOf(t, openDecode(t, jsonOnly), decodeLabel); got.Value != "" || got.Document != nil || len(got.Check.List) != 1 {
		t.Errorf("a value only emit json writes: %+v", got)
	}
	cross := crossSources("x { w: 1 }", "x")
	builtDecode(t, cross)
	res, err := openDecode(t, cross).Decode(context.Background(), decodeLabel, []string{"b"})
	if err != nil || res.Value != "" || res.Schema == "" || len(res.Check.List) != 1 {
		t.Errorf("a value of an unselected package: %+v, %v", res, err)
	}
}

// brokenSource is a package that does not check.
const brokenSource = "/// A.\npackage a\n\n/// V.\nlet v: Int = \"no\"\n"

// ADR-0028 §4 BUILD-DECODE, CLI.md §3.20, ORCHESTRATOR G1: an unreadable file is ErrBadFile even when the project has errors; `length` is reported with the check's errors.
func TestDecodeOrder(t *testing.T) {
	fsys := decodeTree(t, decodeSource("x { w: 1 }", "x"))
	fsys[decodePkg] = file(brokenSource)
	fsys["p/out/big.cbin"] = file("small")
	p := openDecode(t, fsys)
	if res, err := p.Decode(context.Background(), "out/missing.cbin", nil); !errors.Is(err, build.ErrBadFile) || res != nil {
		t.Errorf("an unreadable file in a project with errors: %v, %v", res, err)
	}
	fsys["p/out/bad.cbin"] = file("x")
	if res, err := openDecode2(t, pathFS{fsys}).Decode(context.Background(), decodeBadLabel, nil); !errors.Is(err, build.ErrBadFile) || res != nil {
		t.Errorf("a file that stats and does not read, in a project with errors: %v, %v", res, err)
	}
	big := &sizedFS{mapFS: fsys}
	res := decodeOf(t, openDecode2(t, big), decodeBigLabel)
	if len(big.reads) != 0 || res.Check.Summary.Errors < 2 || res.Document != nil {
		t.Errorf("length and check errors: reads %v, %v", big.reads, res.Check.List)
	}
}

// openDecode2 is the project over fsys, any file system.
func openDecode2(t *testing.T, fsys project.FS) *build.Project {
	t.Helper()
	p, err := build.Open(fsys, "/p", build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// pathFS fails the stat of out/gone.cbin and the read of decodeBadName with an error naming the absolute path.
type pathFS struct{ mapFS }

func (f pathFS) Stat(name string) (fs.FileInfo, error) {
	if name == "/p/out/gone.cbin" {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	return f.mapFS.Stat(name)
}

func (f pathFS) ReadFile(name string) ([]byte, error) {
	if name == decodeBadName {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrPermission}
	}
	return f.mapFS.ReadFile(name)
}

// ADR-0028 §4 BUILD-DECODE, DECISIONS 201: the cause of an unreadable file names its display path, never the absolute one.
func TestDecodeErrorsDisplayPaths(t *testing.T) {
	fsys := pathFS{decodeTree(t, decodeSource("x { w: 1 }", "x"))}
	fsys.mapFS["p/out/bad.cbin"] = file("x")
	p := openDecode2(t, fsys)
	for _, name := range []string{"out/gone.cbin", decodeBadLabel} {
		_, err := p.Decode(context.Background(), name, nil)
		if !errors.Is(err, build.ErrBadFile) || strings.Contains(err.Error(), "/p/") || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
