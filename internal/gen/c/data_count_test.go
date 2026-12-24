package cgen_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/fixture"
)

// edited is the data fixtures' project without the two packages the tests write a part of, built again with old replaced by put in one of its sources.
func edited(t *testing.T, source, old, put string) *dataBuild {
	t.Helper()
	dir := fixture.Project(t, dataDir)
	for _, name := range []string{shapeName, knotsName} {
		if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, filepath.FromSlash(source))
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(text), old) != 1 {
		t.Fatalf("%s holds %q %d times, want once", source, old, strings.Count(string(text), old))
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(text), old, put, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return built(t, dir)
}

// renamed is file under schema identifier id, as long as its own (BINARY.md §5.3).
func renamed(t *testing.T, file []byte, id string) []byte {
	t.Helper()
	out := bytes.Clone(file)
	if n := int(file[schemaAt]); n != len(id) {
		t.Fatalf("a schema identifier of %d bytes, want %q", n, id)
	}
	copy(out[schemaText:], id)
	return bindiff.Reseal(out)
}

// CODEGEN.md §8a.12 CBR-02, BINARY.md §6.1 step 14 (ADR-0031 §9.2 TestCBinRefCount): a keyed list whose row count is outside its refinement is `elementCount` at offset 20, naming the value, after every rule of the head and before any of a chunk.
func TestCBinRefCount(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	p := b.pkg(t, "plain")
	v := valueOf(t, p, "bounds")
	const refined, name = "let bounds: [Bounds](1..=3) keyed by both = [", "plain.bounds"
	row := func(both string) string {
		return "  { both: " + both + `, above: 9, below: -3, small: 200, wide: 5, mid: -300, wait: 1s, unit: 0.0, half: -0.5, up: 0.25, ratio: -2.5, part: 0.5, short: "", code: "ab", some: "x" },` + "\n"
	}
	one := renamed(t, edited(t, "plain/plain.canon", refined, "let bounds: [Bounds] keyed by both = [\n"+row("9")+"]\n\n/// Kept.\nlet kept: [Bounds] keyed by both = [").bins[name], v.Schema)
	four := renamed(t, edited(t, "plain/plain.canon", refined, "let bounds: [Bounds] keyed by both = [\n"+row("9")+row("8")).bins[name], v.Schema)
	three := renamed(t, edited(t, "plain/plain.canon", refined, "let bounds: [Bounds] keyed by both = [\n"+row("9")).bins[name], v.Schema)
	none := renamed(t, edited(t, "plain/plain.canon", refined, "let bounds: [Bounds] keyed by both = []\n\n/// Kept.\nlet kept: [Bounds] keyed by both = [").bins[name], v.Schema)
	late, early := bytes.Clone(four), bytes.Clone(four)
	late[len(late)-1] ^= 1                  // the chunk's checksum
	early[word32(early, headSizeAt)-9] ^= 1 // a byte before the head's checksum
	got := b.judged(t, sharedProgram(t), []asked{
		{"three rows", p, v, three},
		{"four rows", p, v, four},
		{"four rows, then a chunk fault", p, v, late},
		{"a head fault, then four rows", p, v, early},
		{"four rows, a fault in the order", p, v, bindiff.Reseal(bytes.Clone(early))},
		{"no row", p, v, none},
		{"one row", p, v, one},
	})
	for i, want := range []string{"", "elementCount", "elementCount", "headChecksum", "order", "elementCount", ""} {
		variant := ""
		if got[i].refusal != nil {
			variant = got[i].refusal.Variant
		}
		if variant != want {
			t.Errorf("file %d is refused %q, want %q", i, variant, want)
		}
	}
}
