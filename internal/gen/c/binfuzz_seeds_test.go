package cgen_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	cgen "github.com/fantasim/canonlang/internal/gen/c"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

const (
	// fuzzExample is the acceptance package's directory in the examples.
	fuzzExample = examplesDir + "/features/binary"
	// fuzzHostile is its hostile set's directory, and fuzzSplitAt what a hostile file's path is split at into segments.
	fuzzHostile, fuzzSplitAt = "hostile", "/._-"
	// fuzzMutants is how many seeded mutants of each good file seed the corpus, fuzzFew of those a quick run reads and of the chunked table.
	fuzzMutants, fuzzFew = 16, 2
	// fuzzRound is what -max_len is rounded up to a multiple of.
	fuzzRound = 4096
	// fuzzVariants are the ways the entry reads a file, a good file seeded in each, the others in turn (data_fuzz.c.txt).
	fuzzVariants = 8
	// fuzzItems is the table that is seeded again with rows enough for fuzzChunks chunks, fuzzExtra of them added, and fuzzKindAt and fuzzRowsAt its head's kind and row count (BINARY.md §5.2).
	fuzzItems, fuzzChunks, fuzzExtra = "items", 3, 510
	fuzzKindAt, fuzzRowsAt           = 12, 20
	fuzzKindTable                    = 3
	// rowsPerChunk is a chunk's rows (BINARY.md §5.4).
	rowsPerChunk = 256
	// fuzzItemsOpen opens the table's literal in binary.canon; fuzzItemsSource is that file under the examples.
	fuzzItemsOpen, fuzzItemsSource = "let items: stable table Item = {\n", "features/binary/binary.canon"
)

// fuzzInput is a file as the entry reads it: byte 0 the value and the way it is read, then the file.
func fuzzInput(values []string, value string, variant int, file []byte) []byte {
	return append([]byte{byte(slices.Index(values, value) + len(values)*variant)}, file...)
}

// fuzzSeeds are the inputs the fuzz starts from: of each value its file read every way, then fuzzDamaged's files, each read in turn one of those ways.
func fuzzSeeds(t *testing.T, few bool) [][]byte {
	t.Helper()
	values := fuzzValues(t)
	var out [][]byte
	for _, name := range values {
		good := fuzzValue(t, name)
		for v := range fuzzVariants {
			out = append(out, fuzzInput(values, name, v, good.bytes))
		}
	}
	for i, a := range fuzzDamaged(t, few) {
		out = append(out, fuzzInput(values, a.v.Name, i%fuzzVariants, a.bytes))
	}
	return out
}

// fuzzDamaged are the files beside the good ones: each value's directed hostile files and mutants, the package's hostile set, and the chunked table's file and its mutants. few leaves out the directed files, all but fuzzFew mutants and the chunked table, which cost a run that only reads them seconds.
func fuzzDamaged(t *testing.T, few bool) []asked {
	t.Helper()
	values := fuzzValues(t)
	var out []asked
	for _, name := range values {
		good := fuzzValue(t, name)
		if !few {
			out = append(out, hostile(t, []asked{good}, fuzzMutants)...)
			continue
		}
		for i, m := range bindiff.Mutants(good.bytes, fuzzFew) {
			out = append(out, asked{fmt.Sprintf("%s mutant %d", name, i), good.p, good.v, m.File})
		}
	}
	out = append(out, fuzzHostileSet(t, values)...)
	if few { // the chunked table takes a second build of the project, three seconds
		return out
	}
	items := fuzzValue(t, fuzzItems)
	items.bytes = fuzzChunked(t)
	out = append(out, items)
	for i, m := range bindiff.Mutants(items.bytes, fuzzFew) {
		out = append(out, asked{fmt.Sprintf("chunked mutant %d", i), items.p, items.v, m.File})
	}
	return out
}

// fuzzHostileSet are the package's hostile files, each as the values its path names (a segment that is a value's name), else as every value.
func fuzzHostileSet(t *testing.T, values []string) []asked {
	t.Helper()
	dir := filepath.Join(fuzzExample, fuzzHostile)
	var out []asked
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != binExt {
			return err
		}
		data, err := os.ReadFile(p)
		segments := strings.FieldsFunc(filepath.Base(p), func(r rune) bool { return strings.ContainsRune(fuzzSplitAt, r) })
		named := slices.DeleteFunc(slices.Clone(values), func(v string) bool { return !slices.Contains(segments, v) })
		if len(named) == 0 {
			named = values
		}
		for _, name := range named {
			a := fuzzValue(t, name)
			out = append(out, asked{filepath.Base(p), a.p, a.v, data})
		}
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) || len(out) == 0 {
		t.Fatalf("%s: %d files: %v", dir, len(out), err)
	}
	return out
}

// fuzzRow is a row of a table's literal: its body.
var fuzzRow = regexp.MustCompile(`(?ms)^  \w+ \{(.*?)^  \}$`)

// shortestRow is the shortest row body of the literal table opens, which ends at its first closing brace at a line's start.
func shortestRow(table []byte) []byte {
	rows, _, _ := bytes.Cut(table, []byte("\n}\n"))
	var best []byte
	for _, m := range fuzzRow.FindAllSubmatch(append(rows, '\n'), -1) {
		if best == nil || len(m[1]) < len(best) {
			best = m[1]
		}
	}
	return best
}

var fuzzChunkedFile memo.Memo[[]byte]

// fuzzChunked is the file of the table with fuzzExtra more rows, copies of its first: the reader's schema, in fuzzChunks chunks.
func fuzzChunked(t *testing.T) []byte {
	t.Helper()
	return fuzzChunkedFile.Get(t, "the chunked table", func() []byte {
		dir := fixture.Project(t, examplesDir)
		path := filepath.Join(dir, filepath.FromSlash(fuzzItemsSource))
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		head, table, ok := bytes.Cut(src, []byte(fuzzItemsOpen))
		body := shortestRow(table)
		if !ok || body == nil {
			t.Fatalf("%s: no row of %q", path, fuzzItemsOpen)
		}
		var rows strings.Builder
		for i := range fuzzExtra {
			fmt.Fprintf(&rows, "  r%d {%s  }\n", i, body)
		}
		if err := os.WriteFile(path, slices.Concat(head, []byte(fuzzItemsOpen), []byte(rows.String()), table), 0o644); err != nil {
			t.Fatal(err)
		}
		file := fuzzBuild(t, dir, ir.TargetBin).bins[fuzzData+fuzzItems]
		items := fuzzValue(t, fuzzItems)
		if r, err := bindiff.Reference(items.p, items.v, file, binwire.Strict, heldBy(fuzzProject(t).pkgs, items.p)); err != nil || !r.OK {
			t.Fatalf("binwire refuses the chunked table: %v %s", err, r.Err)
		}
		if len(file) <= fuzzRowsAt+1 || file[fuzzKindAt] != fuzzKindTable {
			t.Fatalf("the chunked table is no kind %d file", fuzzKindTable)
		}
		rowCount := int(file[fuzzRowsAt]) | int(file[fuzzRowsAt+1])<<8
		if (rowCount+rowsPerChunk-1)/rowsPerChunk < fuzzChunks {
			t.Fatalf("the chunked table has %d rows, fewer than %d chunks", rowCount, fuzzChunks)
		}
		return file
	})
}

// ADR-0031 §5.3 (its corpus replayed through the differential): each file of the kept corpus (-binfuzz.replay), and of the seeds, as it is and resealed, gets binwire.Verdict's verdict from the driver built under the sanitizers, byte for byte.
func TestCBinReaderReplay(t *testing.T) {
	if *fuzzReplay == "" {
		t.Skip("make fuzz-c-reader runs it: -binfuzz.replay=<directory>")
	}
	values := fuzzValues(t)
	p := fuzzProject(t).pkg(t, fuzzPkg)
	paths, err := filepath.Glob(filepath.Join(*fuzzReplay, "*"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("%s holds no file: %v", *fuzzReplay, err)
	}
	inputs := fuzzSeeds(t, false)
	for _, path := range paths {
		in, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, in)
	}
	var asks []asked
	for i, in := range inputs {
		if len(in) == 0 {
			continue
		}
		a := fuzzValue(t, values[int(in[0])%len(values)])
		a.name, a.bytes = fmt.Sprintf("input %d", i), in[1:]
		sealed := a
		sealed.name, sealed.bytes = a.name+" resealed", bindiff.Reseal(slices.Clone(a.bytes))
		asks = append(asks, a, sealed)
	}
	made, err := cgen.DriverSource(p, cEmit(p))
	if err != nil || len(made) != 1 {
		t.Fatalf("DriverSource wrote %d files: %v", len(made), err)
	}
	files, sources := fuzzSources(t, made[0].Content)
	prog := cProgram{t.TempDir(), sanitized, files, sources}.linked(t)
	c := fuzzProject(t).corpus(t, p.Name, asks)
	bad := c.disagreements(t, prog)
	for _, name := range slices.Sorted(maps.Keys(bad)) {
		t.Errorf("%s:\n%s", name, bad[name])
	}
	t.Logf("%d inputs, %d of them the corpus's, read as they are and resealed", len(inputs), len(paths))
}
