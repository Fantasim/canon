package cppgen_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
)

// writeFiles writes the generated files into dir.
func writeFiles(t *testing.T, dir string, files []ir.File) {
	t.Helper()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.Path), f.Content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// writeTree writes the generated files and the driver, as main.cpp, into dir.
func writeTree(t *testing.T, dir string, files []ir.File, driver string) {
	t.Helper()
	writeFiles(t, dir, files)
	copyFile(t, filepath.Join("testdata", "main", driver), filepath.Join(dir, "main.cpp"), same)
}

// copyFile copies a committed data file into the test tree.
func copyFile(t *testing.T, from, to string, edit func([]byte) []byte) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, edit(b), 0o644); err != nil {
		t.Fatal(err)
	}
}

func same(b []byte) []byte { return b }

// CPP-06, CODEGEN.md §5.9, §5.11, §9, IMPLEMENTATION-PLAN.md §6 M2 items 2 and 5; ADR-0028 §6.14: the snapshot reads the example's potions.cbin; one whose schema differs, its head resealed, is refused with E8154's schema text naming its path.
func TestPipelineCompilesAndRuns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, generate(t, pipeline()), "pipeline_main.cpp")
	data := filepath.Join("..", "..", "..", "examples", "pipeline", "expected", "potions.cbin")
	copyFile(t, data, filepath.Join(dir, "good", "potions.cbin"), same)
	copyFile(t, data, filepath.Join(dir, "stale", "potions.cbin"), func(b []byte) []byte {
		return bindiff.Reseal(bytes.Replace(b, []byte(pipelineSchema), []byte("pipeline.Potion@00000000"), 1))
	})
	if err := os.MkdirAll(filepath.Join(dir, "missing"), 0o755); err != nil {
		t.Fatal(err)
	}
	outs := buildAndRun(t, dir, []string{"pipeline.gen.cpp", "pipeline_conformance.gen.cpp", "main.cpp"}, dir)
	for _, out := range outs {
		if !strings.Contains(out, "failures: 0\n") {
			t.Errorf("driver output:\n%s", out)
		}
		want := "stale: " + diag.E8154.TextSchema(filepath.Join(dir, "stale")+"/potions.cbin", "pipeline.Potion@00000000", "pipeline.Potion@4a455977") + "\n"
		if !strings.Contains(out, want) {
			t.Errorf("schema refusal:\n%s\nwant the line\n%s", out, want)
		}
	}
}

// CONFORMANCE.md §7.2: a disagreeing vector is counted and printed in the §7.2 format.
func TestConformanceReportsAFailure(t *testing.T) {
	t.Parallel()
	p := pipeline()
	healFor := p.Types[0].(*ir.Record).Methods[1]
	healFor.Vectors[0].Want = num(201)
	healFor.Vectors[3].Code = codeOverflow
	dir := t.TempDir()
	writeTree(t, dir, generate(t, p), "conformance_main.cpp")
	compilers, include := cxx.Toolchain(t)
	for _, cc := range compilers {
		bin := filepath.Join(dir, filepath.Base(cc))
		args := append(append([]string(nil), cxx.Flags...), "-I", include, "-o", bin,
			filepath.Join(dir, "pipeline_conformance.gen.cpp"), filepath.Join(dir, "main.cpp"))
		if out, err := compile(cc, args, dir); err != nil {
			t.Fatalf("%s: %v\n%s", cc, err, out)
		}
		var stdout, stderr bytes.Buffer
		run := exec.Command(bin)
		run.Stdout, run.Stderr = &stdout, &stderr
		if err := run.Run(); err != nil {
			t.Fatal(err)
		}
		if textOut(stdout.String()) != "failures: 2\n" {
			t.Errorf("%s: %q", cc, stdout.String())
		}
		want := "pipeline: Potion.healFor(heal=500, missingHp=200) = 200 [], canon says 201 []\n" +
			"pipeline: Potion.healFor(heal=500, missingHp=-9223372036854775808) = 0 [], canon says 0 [" + string(codeOverflow) + "]\n"
		if textOut(stderr.String()) != want {
			t.Errorf("%s: stderr\n%s\nwant\n%s", cc, stderr.String(), want)
		}
	}
}

// shopSword and shopAnvil are items of demo.shop's items in the value notation (binread_values_test.go): its fields, then its stored results.
const shopSword = `"sword": {"code": 300, "label": "Sword", "price": 12.5, "weight": 3.25, "tradable": true, "tone": "series_1", "element": "WATER", "delay": 2000, "note": null, "bonus": null, "origin": {"x": -3, "y": 4}, "tags": ["sharp", "metal"], "path": [{"x": 1, "y": 2}, {"x": 3, "y": 4}], "reward": {"$case": "item", "itemId": "II_GEM", "count": 5}, "shelf": "front", "legacyMax": 9, ` +
	`"$heavy": false, "$nick": "blade", "$rank": {"warning": {"false": 0, "true": 1}, "info": {"false": 10, "true": 11}, "series_1": {"false": 20, "true": 21}, "legacy": {"false": 30, "true": 31}}, "$labelIn": {"FIRE": "fire", "WATER": null}, "$best": "anvil", "$related": ["air", "anvil"], "$pairFor": {"warning": "air", "info": null, "series_1": null, "legacy": null}, "$kin": {"false": [], "true": ["air", "anvil"]}}`

const shopAnvil = `"anvil": {"$retired": true, "code": 7, "label": "Anvil", "price": 1, "weight": 150, "tradable": false, "tone": "legacy", "element": "FIRE", "delay": 0, "note": "heavy", "bonus": -2, "origin": null, "tags": [], "path": [], "reward": {"$case": "gold", "amount": 9000000000}, "shelf": null, "legacyMax": -1, ` +
	`"$heavy": true, "$nick": null, "$rank": {"warning": {"false": 100, "true": 101}, "info": {"false": 110, "true": 111}, "series_1": {"false": 120, "true": 121}, "legacy": {"false": 130, "true": 131}}, "$labelIn": {"FIRE": null, "WATER": "wet"}, "$best": "anvil", "$related": null, "$pairFor": {"warning": null, "info": null, "series_1": null, "legacy": null}, "$kin": {"false": ["sword"], "true": []}}`

// shopAir is the third item, its $best given.
func shopAir(best string) string {
	return `"air": {"code": 12, "label": "Air", "price": 0, "weight": 0, "tradable": true, "tone": "warning", "element": "FIRE", "delay": 60000, "note": null, "bonus": 0, "origin": {"x": 0, "y": 0}, "tags": ["free"], "path": [], "reward": {"$case": "nothing"}, "shelf": "back", "legacyMax": 0, ` +
		`"$heavy": false, "$nick": null, "$rank": {"warning": {"false": 200, "true": 201}, "info": {"false": 210, "true": 211}, "series_1": {"false": 220, "true": 221}, "legacy": {"false": 230, "true": 231}}, "$labelIn": {"FIRE": null, "WATER": null}, "$best": "` + best + `", "$related": [], "$pairFor": {"warning": null, "info": "sword", "series_1": null, "legacy": null}, "$kin": {"false": [], "true": []}}`
}

// shopConfig is demo.shop's config in the value notation: an inline variant, a record holding itself, refs into items.
const shopConfig = `{"motd": "Welcome", "spawn": {"x": 10, "y": -20}, "event": {"$case": "item", "itemId": "II_KEY", "count": 1}, "flags": ["warning", "info"], "scale": 1.5, ` +
	`"tree": {"label": "root", "next": {"label": "second", "next": null, "kids": [], "hot": null, "badge": null}, "kids": [{"label": "leaf", "next": null, "kids": [], "hot": "sword", "badge": {"$case": "plain"}}], "hot": "air", "badge": {"$case": "star", "of": "anvil"}}, ` +
	`"featured": "sword", "picks": ["air", "sword"], "alts": ["anvil"]}`

// shopShelves is demo.shop's shelves in the value notation, front's next ref given.
func shopShelves(next string) string {
	return `[{"id": "front", "slots": -1, "items": ["sword", "anvil"], "next": "` + next + `", "bonuses": [{"stat": "warning", "amount": 3}, {"stat": "info", "amount": 5}], "delete": 7, "i": 30, "flags": ["a", "c"], "waits": [1000, 2000]},` +
		` {"id": "back", "slots": 12, "items": [], "next": null, "bonuses": [], "delete": 8, "i": 31, "flags": [], "waits": []}]`
}

// shopBinFiles writes demo.shop's files by binwire under dir: good/ (the snapshot's items and config, shelves, home), bad/shelves.cbin, whose ref names no shelf, and badsnap/ (items, whose $best names no item; config); it returns the two refusals binwire.Verdict gives.
func shopBinFiles(t *testing.T, p *ir.Package, dir string) (bad, badsnap string) {
	t.Helper()
	write := func(path, name, text string) []byte {
		b := bvFile(t, p, bvValue(t, p, name), text)
		writeBytes(t, filepath.Join(dir, filepath.FromSlash(path)), b)
		return b
	}
	items := "{" + shopSword + ", " + shopAnvil + ", " + shopAir("sword") + "}"
	write("good/items"+binExt, "items", items)
	write("good/config"+binExt, "config", shopConfig)
	write("good/shelves"+binExt, "shelves", shopShelves("back"))
	write("good/home"+binExt, "home", `{"x": 5, "y": -6}`)
	badFile := write("bad/shelves"+binExt, "shelves", shopShelves("nowhere"))
	snapFile := write("badsnap/items"+binExt, "items", "{"+shopSword+", "+shopAnvil+", "+shopAir("nope")+"}")
	write("badsnap/config"+binExt, "config", shopConfig)
	bad = bvVerdict(t, p, bvValue(t, p, "shelves"), badFile, binwire.Reader{Label: filepath.Join(dir, "bad", "shelves"+binExt)})
	badsnap = bvVerdict(t, p, bvValue(t, p, "items"), snapFile, binwire.Reader{Label: filepath.Join(dir, "badsnap") + "/items" + binExt})
	return bad, badsnap
}

// CODEGEN.md §4, §5, §7.2, §7.6, CONFORMANCE.md §2–§3; BINARY.md §6.3: every construct compiles and reads back from binwire's files; a ref naming no row is `noEntry` as it is read, in a value and in a snapshot, binwire.Verdict's text.
func TestConstructsCompileAndRun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p := constructs()
	writeTree(t, dir, generate(t, p), "shop_main.cpp")
	bad, badsnap := shopBinFiles(t, p, dir)
	outs := buildAndRun(t, dir, []string{"shop.gen.cpp", "shop_conformance.gen.cpp", "main.cpp"}, dir)
	for _, out := range outs {
		if !strings.Contains(out, "failures: 0\n") {
			t.Errorf("driver output:\n%s", out)
		}
		if want := "bad: " + bad + "\n"; !strings.Contains(out, want) {
			t.Errorf("read error:\n%s\nwant the line\n%s", out, want)
		}
		if want := "badsnap: " + badsnap + "\n"; !strings.Contains(out, want) {
			t.Errorf("snapshot error:\n%s\nwant the line\n%s", out, want)
		}
	}
}

// A lookup argument that is no member of its enum aborts instead of reading past the table
// (log-2026-09-24, gen/cpp review calls).
func TestLookupNonMemberAborts(t *testing.T) {
	t.Parallel()
	compilers, include := cxx.Toolchain(t)
	dir := t.TempDir()
	writeTree(t, dir, generate(t, constructs()), "abort_main.cpp")
	bin := filepath.Join(dir, "abort")
	args := append(append([]string(nil), cxx.Flags...), "-I", dir, "-I", include, "-o", bin, filepath.Join(dir, "main.cpp"))
	if out, err := compile(compilers[0], args, dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	err := exec.Command(bin).Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.Exited() {
		t.Errorf("run: %v, want an abort", err)
	}
}
