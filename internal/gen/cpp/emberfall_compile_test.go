package cppgen_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
)

// emberTree writes game.tone, game.core and game.world (in mode m), and game.camp beside a data world, at their outputs under dir, then the driver as main.cpp, and returns the sources to compile.
func emberTree(t *testing.T, dir string, m ir.Mode, driver string) []string {
	t.Helper()
	var sources []string
	packages := []*ir.Package{emberTone(), emberCoreFor(m), emberWorld(m)()}
	if m == ir.ModeData {
		packages = append(packages, emberCamp())
	}
	for _, p := range packages {
		e := cppEmit(p)
		out := filepath.Join(dir, filepath.FromSlash(e.Dir))
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFiles(t, out, generate(t, p))
		segs := strings.Split(p.Name, ".")
		sources = append(sources, e.Dir+"/"+segs[len(segs)-1]+".gen.cpp")
	}
	copyFile(t, filepath.Join("testdata", "main", driver), filepath.Join(dir, "main.cpp"), same)
	return append(sources, "main.cpp")
}

// CODEGEN.md §2.8 Literals, §5.9, §5.10, §5.14, DECISIONS 323: baked literals through the owner's hooks.
func TestEmberfallBakedCompilesAndRuns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sources := emberTree(t, dir, ir.ModeBaked, "emberfall_baked_main.cpp")
	for _, out := range buildAndRun(t, dir, sources) {
		if !strings.HasSuffix(out, "failures: 0\n") {
			t.Errorf("driver output:\n%s", out)
		}
	}
}

// CODEGEN.md §2.8, §5.13, §5.14: a types-mode decoder reads another package's classes with its readers.
func TestEmberfallTypesCompilesAndRuns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sources := emberTree(t, dir, ir.ModeTypes, "emberfall_types_main.cpp")
	for _, out := range buildAndRun(t, dir, sources) {
		if !strings.HasSuffix(out, "failures: 0\n") || !strings.Contains(out, "$.levels.status: no entry gone\n") {
			t.Errorf("driver output:\n%s", out)
		}
	}
}

// emberRange is a LevelRange's levels and labels, and emberLevels the LevelRange in the value notation (binread_values_test.go), its tone, status and stored width given.
type emberRange struct {
	lo, hi int
	labels string
}

func emberLevels(r emberRange, tone, status string, width int) string {
	return fmt.Sprintf(`{"min": %d, "max": %d, "labels": [%s], "tone": %q, "status": %q, "$width": %d}`, r.lo, r.hi, r.labels, tone, status, width)
}

// emberZones is zones.cbin's value in the notation: the forest of every construct, its gear's kind, best, soft cell and first pairs stat as given.
func emberZones(kind, best, soft, stat string) string {
	return `{"forest": {"levels": ` + emberLevels(emberRange{1, 5, `"a", "b"`}, "soft", "open", 4) + `, "trail": [` + emberLevels(emberRange{2, 4, ""}, "loud", "closed", 2) + `], ` +
		`"byName": {"east": ` + emberLevels(emberRange{3, 9, ""}, "soft", "open", 6) + `}, "reward": {"$case": "coins", "amount": 3}, "tone": "loud", "param": {"$arm": "loud", "v": 7}, ` +
		`"markers": {"gate": {"code": "g", "next": {"code": "n"}}, "well": {"$retired": true, "code": "w"}}, "bonuses": [{"stat": "` + stat + `", "value": 2}, {"stat": "b", "value": 1}], ` +
		`"kit": {"items": {"sword": {"name": "Sword"}}}, "bell": {"chimes": {"c1": {"$retired": true, "pitch": 440}}}, ` +
		`"gear": {"kind": "` + kind + `", "$best": "` + best + `", "$kindFor": {"soft": "` + soft + `", "loud": null}}, "$band": ` + emberLevels(emberRange{10, 20, ""}, "loud", "closed", 10) + `}}`
}

// emberHeld holds game.core's baked table statuses, whose closed id a data reader of game.world holds (bindiff.HeldOf; BINARY.md §6.3).
var emberHeld = binwire.Held{"game.core.statuses": {"open": true, "closed": true}}

// emberBad is one zones file of bad/ whose ref into game.core's keyed list kinds names no element of it: its name, its value in the notation, the key and the site its refusal names.
type emberBad struct{ name, text, key, site string }

// emberBads are the four positions a Gear or StatBonus refs kinds at: a field, a lookup cell, a pairs element, a stored result (CODEGEN.md §2.8 Refs).
var emberBads = []emberBad{
	{"zones", emberZones("zz", "b", "b", "a"), "zz", "game.core.Gear.kind"},
	{"cells", emberZones("a", "b", "yy", "a"), "yy", "game.core.Gear.$kindFor()"},
	{"pairs", emberZones("a", "b", "b", "nope"), "nope", "game.core.StatBonus.stat"},
	{"best", emberZones("a", "nope", "b", "a"), "nope", "game.core.Gear.$best"},
}

// emberFiles writes the data driver's files under files, and bad/ beneath it, by binwire, and returns the bad files' lines: the bad bands file's refusal, binwire.Verdict's text, then each of emberBads refused `noEntry` at its key's first byte (CODEGEN.md §5.9), which binwire.Verdict, holding no keyed list, accepts.
func emberFiles(t *testing.T, files string) string {
	t.Helper()
	world, camp := emberWorld(ir.ModeData)(), emberCamp()
	bands, zones := bvValue(t, world, "bands"), bvValue(t, world, "zones")
	write := func(path string, p *ir.Package, v *ir.Value, text string) []byte {
		b := bvFile(t, p, v, text)
		writeBytes(t, filepath.Join(files, filepath.FromSlash(path)), b)
		return b
	}
	write("zones"+binExt, world, zones, emberZones("a", "b", "b", "a"))
	write("bands"+binExt, world, bands, `{"low": `+emberLevels(emberRange{1, 3, ""}, "soft", "open", 2)+`, "high": `+strings.Replace(emberLevels(emberRange{4, 8, ""}, "loud", "closed", 4), "{", `{"$retired": true, `, 1)+`}`)
	write("start"+binExt, world, bvValue(t, world, "start"), emberLevels(emberRange{1, 2, ""}, "loud", "open", 1))
	write("camp"+binExt, camp, camp.Values[0], `{"levels": `+emberLevels(emberRange{7, 9, ""}, "loud", "closed", 2)+`}`)
	bad := write("bad/bands"+binExt, world, bands, `{"low": `+emberLevels(emberRange{1, 3, ""}, "soft", "nowhere", 2)+`}`)
	path := filepath.Join(files, "bad", "bands"+binExt)
	lines := "bad: " + bvVerdict(t, world, bands, bad, binwire.Reader{Label: path, Held: emberHeld}) + "\n"
	for _, c := range emberBads {
		b := write("bad/"+c.name+binExt, world, zones, c.text)
		if _, err := binwire.Verdict(world, zones, b, binwire.Reader{Mode: binwire.Strict, Held: emberHeld}); err != nil {
			t.Fatalf("%s: binwire refuses it: %v", c.name, err)
		}
		key := append([]byte{byte(len(c.key))}, c.key...) // a String key: its uvarint length, then its bytes (BINARY.md §4.4)
		if bytes.Count(b, key) != 1 {
			t.Fatalf("%s: the key %q is not once in the file", c.name, c.key)
		}
		at := int64(bytes.Index(b, key))
		lines += "bad " + c.name + ": " + diag.E8154.TextNoEntry(filepath.Join(files, "bad", c.name+binExt), at, c.site, c.key) + "\n"
	}
	return lines
}

// CODEGEN.md §2.8 Readers and Refs, §5.9, §7.6, DECISIONS 323; BINARY.md §6.3: readers of another package's classes read binwire's files and build them through the owner's hooks; a key into the owner's baked table that names no entry is `unknownValue`, binwire.Verdict's text; a key naming no element of the owner's keyed list, in a field, a lookup cell, a pairs element or a stored result, is refused `noEntry` as it is read (CODEGEN.md §5.9, beyond binwire.Verdict, which holds no keyed list), so no resolved getter meets a missing row; run once more under -fsanitize=address,undefined,alignment.
func TestEmberfallDataCompilesAndRuns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sources := emberTree(t, dir, ir.ModeData, "emberfall_data_main.cpp")
	files := filepath.Join(dir, "files")
	want := emberFiles(t, files)
	for _, out := range buildAndRunModes(t, dir, sources, [][]string{nil, brSanitize}, files, filepath.Join(files, "bad")) {
		if !strings.HasSuffix(out, "failures: 0\n") || !strings.Contains(out, want) {
			t.Errorf("driver output:\n%s\nwant the lines\n%s", out, want)
		}
	}
}
