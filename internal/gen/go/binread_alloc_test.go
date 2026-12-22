package gogen_test

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The shapes of the allocation bound's tests (ADR-0028 §7 test 16; adjudication C1) and the Go sizes they use (CODEGEN.md §6.1).
const (
	allocRows      = 10000
	claimedRows    = 1000
	wideInts       = 30
	mapFields      = 16
	goMapSize      = 56
	goPointerSize  = 8
	goBoolSize     = 1
	bitsPerByte    = 8
	tinyChunk      = 8
	allocOK        = "true"
	binqTailEmit   = "\nemit json { out: \"@out/json/\" }\nemit bin { out: \"@out/bin/\" }\nemit go { out: \"@out/go/q\", package: \"q\", mode: data }\n"
	pipelineGo     = "../../../examples/pipeline/expected/go"
	pipelineData   = "../../../examples/pipeline/expected/potions.cbin"
	hammerTest     = "testdata/binread/smoke/hammer_test.go"
	allocPerByteRe = `const FewAllocPerByte = (\d+)`
)

// allocShape is one shape of the bound: package q's source, the S it must give, and how many rows of few it holds.
type allocShape struct {
	name string
	src  string
	s    int
}

// rowsOf is a keyed list's literal rows, `{ id: "i<n>" <extra> }`, n from 0.
func rowsOf(n int, extra string) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "  { id: \"i%d\"%s },\n", i, extra)
	}
	return b.String()
}

// allocShapes are the shapes test 16 names: a record of 16 optional {String: Int} fields (S is 8 times one absent field's rt.Map), [Bool] (8 times a bool), [R?] (8 times a pointer).
func allocShapes() []allocShape {
	var maps strings.Builder
	for i := range mapFields {
		fmt.Fprintf(&maps, "  m%d: {String: Int}?\n", i)
	}
	return []allocShape{
		{"16 optional maps", "package q\n\nrecord Item {\n  id: String\n" + maps.String() + "}\n\nlet few: [Item] keyed by id = [\n" + rowsOf(allocRows, "") + "]\n" + binqTailEmit, bitsPerByte * goMapSize},
		{"[Bool]", "package q\n\nrecord Item {\n  id: String\n  bs: [Bool]\n}\n\nlet few: [Item] keyed by id = [\n" + rowsOf(allocRows, ", bs: [true, false]") + "]\n" + binqTailEmit, bitsPerByte * goBoolSize},
		{"[R?]", "package q\n\nrecord P {\n  n: Int\n}\n\nrecord Item {\n  id: String\n  xs: [P?]\n}\n\nlet few: [Item] keyed by id = [\n" + rowsOf(allocRows, ", xs: [none, none, { n: 1 }]") + "]\n" + binqTailEmit, bitsPerByte * goPointerSize},
	}
}

// allocPerByteOf is the FewAllocPerByte q's reader declares.
func allocPerByteOf(t *testing.T, q *binq) int {
	t.Helper()
	m := regexp.MustCompile(allocPerByteRe).FindSubmatch(q.files["go/q/q.gen.go"])
	if m == nil {
		t.Fatal("q declares no FewAllocPerByte")
	}
	n, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// allocated is the bytes the driver's Open allocated reading file, after opening warm once, and whether it accepted it.
func allocated(t *testing.T, exe string, warm, file []byte) (uint64, bool) {
	t.Helper()
	dir := t.TempDir()
	paths := [2]string{filepath.Join(dir, "warm.cbin"), filepath.Join(dir, "file.cbin")}
	for i, b := range [][]byte{warm, file} {
		if err := os.WriteFile(paths[i], b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command(exe, allocMode, paths[0], paths[1]).Output()
	if err != nil {
		t.Fatalf("driver: %v", err)
	}
	f := strings.Fields(string(out))
	n, err := strconv.ParseUint(f[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n, f[1] == allocOK
}

// BINARY.md §7, D-BINRESOURCE (adjudication C1; ADR-0028 §7 test 16): S for a record of 16 optional {String: Int} fields, for [Bool] and for [R?] equals the generated FewAllocPerByte, and reading 10,000 such rows allocates at most n × S.
func TestAllocPerByte(t *testing.T) {
	t.Parallel()
	for _, c := range allocShapes() {
		t.Run(c.name, func(t *testing.T) {
			q := newBinqSource(t, c.src)
			s := allocPerByteOf(t, q)
			if s != c.s {
				t.Errorf("FewAllocPerByte is %d, want %d", s, c.s)
			}
			n, ok := allocated(t, q.driver(t), q.bv.file, q.bv.file)
			if bound := uint64(len(q.bv.file) * s); !ok || n > bound {
				t.Errorf("reading %d bytes allocated %d (accepted %v), past n × S = %d", len(q.bv.file), n, ok, bound)
			}
		})
	}
}

// BINARY.md §7, D5 (adjudication R6; ADR-0028 §7 test 16): a table of a record of 30 required Int fields, Go int64 (S = 8) whose head claims 1,000 rows over 8-byte chunks is refused at chunk 0, having allocated at most n × S: its rows are not preallocated.
func TestAllocNoPrealloc(t *testing.T) {
	t.Parallel()
	var fields strings.Builder
	values := make([]string, wideInts)
	for i := range wideInts {
		fmt.Fprintf(&fields, "  n%d: Int\n", i)
		values[i] = fmt.Sprintf("n%d: %d", i, 1<<40)
	}
	var rows strings.Builder
	for i := range claimedRows {
		fmt.Fprintf(&rows, "  e%d { %s }\n", i, strings.Join(values, ", "))
	}
	q := newBinqSource(t, "package q\n\nrecord Item {\n"+fields.String()+"}\n\nlet few: table Item = {\n"+rows.String()+"}\n"+binqTailEmit)
	s := allocPerByteOf(t, q)
	if s != bitsPerByte {
		t.Errorf("FewAllocPerByte is %d, want 8 (a row of 240 bytes in at least 30)", s)
	}
	file := tinyChunks(q.bv.file)
	n, ok := allocated(t, q.driver(t), q.bv.file, file)
	if bound := uint64(len(file) * s); ok || n > bound {
		t.Errorf("a head claiming %d rows over %d-byte chunks: allocated %d (accepted %v), past n × S = %d", claimedRows, tinyChunk, n, ok, bound)
	}
}

// tinyChunks is file with each chunk 8 zero bytes, its directory and checksums rewritten: the head still claims every row.
func tinyChunks(file []byte) []byte {
	l := layoutOf(file)
	b := append([]byte(nil), file[:l.h]...)
	for c := range l.chunks {
		binary.LittleEndian.PutUint32(b[l.dir+c*dirEntryWidth:], uint32(l.h+(c+1)*tinyChunk))
		b = append(b, make([]byte, tinyChunk)...)
	}
	return l.seal(b)
}

// DECISIONS 401, CODEGEN.md §5.9 (ADR-0028 §7 test 5): the pipeline example's data, loaded once, walked by 16 goroutines under -race, every row dumped equal to one goroutine's dump.
func TestBinHammer(t *testing.T) {
	t.Parallel()
	files := map[string][]byte{}
	err := filepath.WalkDir(pipelineGo, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(pipelineGo, path)
		files[filepath.ToSlash(rel)] = readText(t, path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	files["data/potions.cbin"] = readText(t, pipelineData)
	files["hammer_test.go"] = readText(t, hammerTest)
	files["go.mod"] = []byte("module example.com/potions\n\ngo " + goVersion(t) + "\n")
	dir := writeModule(t, files, "", "", nil)
	run(t, dir, exec.Command("go", "vet", "./..."))
	run(t, dir, exec.Command("go", "test", "-race", "-count=1", "-run", "TestBinHammer", "."))
}
