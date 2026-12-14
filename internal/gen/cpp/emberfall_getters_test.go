package cppgen_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// getterNoEntry is what every noEntry refusal holds between its site and its key (ERRORS.md E8154 noEntry): a C++ reader refuses a key naming no element of another package's keyed list with it where binwire.Verdict, holding no keyed list, accepts the file (CODEGEN.md §5.9).
var getterNoEntry = func() string {
	site, key := "\x01", "\x02"
	full := diag.E8154.TextNoEntry("", 0, site, key)
	return full[strings.Index(full, site)+len(site) : strings.LastIndex(full, key)]
}()

// getterFiles are the zones files the getters test reads, with the verdict binwire.Verdict gives each in strict mode with the reader's held set (bindiff.HeldOf): the good file, every strict file of its directed hostile set, seeded mutants, and emberBads, each with a key naming no element of game.core's kinds.
func getterFiles(t *testing.T, world *ir.Package, zones *ir.Value) ([]brFile, []bindiff.Result) {
	t.Helper()
	held := bindiff.HeldOf([]*ir.Package{emberCoreFor(ir.ModeData), emberTone()}, world, cppEmit(world))
	good := bvFile(t, world, zones, emberZones("a", "b", "b", "a"))
	files := []brFile{{"good", good}}
	want := []bindiff.Result{brWant(t, world, zones, good, held)}
	cases, err := bindiff.Hostile(good, world, zones, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if c.Mode != binwire.Strict {
			continue
		}
		h := binwire.Held{}
		maps.Copy(h, held)
		maps.Copy(h, c.Held)
		files, want = append(files, brFile{c.Name, c.File}), append(want, brWant(t, world, zones, c.File, h))
	}
	for i, m := range bindiff.Mutants(good, brMutants) {
		files, want = append(files, brFile{fmt.Sprintf("mutant %d %v", i, m.Ops), m.File}), append(want, brWant(t, world, zones, m.File, held))
	}
	for _, c := range emberBads {
		b := bvFile(t, world, zones, c.text)
		files, want = append(files, brFile{"bad " + c.name, b}), append(want, brWant(t, world, zones, b, held))
	}
	return files, want
}

// CODEGEN.md §2.8 Refs, §5.9 (review finding 2 of CPP-BINREAD round 3), BINARY.md §6.3: every file of game.world's zones' directed hostile set, seeded mutants of it and the four files naming no element of game.core's keyed list, read by the C++ data reader built with -fsanitize=address,undefined,alignment in every compiler: each accepted file has every resolved getter of every row called and read through (into kinds and into statuses, at a field, a list element, a map value, a pairs element, a stored result and lookup cells) without a sanitizer report, and each verdict is binwire.Verdict's, but for a key naming no element of kinds, which the C++ reader alone refuses `noEntry` as it reads it; the good file is accepted and each of emberBads refused.
func TestBinReadForeignGettersSafe(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	world := emberWorld(ir.ModeData)()
	zones := bvValue(t, world, "zones")
	files, want := getterFiles(t, world, zones)
	dir := t.TempDir()
	sources := emberTree(t, dir, ir.ModeData, "emberfall_getters_main.cpp")
	args := make([]string, len(files))
	for i, f := range files {
		args[i] = filepath.Join(dir, "in", fmt.Sprintf("%04d%s", i, binExt))
		writeBytes(t, args[i], f.data)
	}
	for _, out := range buildAndRunModes(t, dir, sources, [][]string{brSanitize}, args...) {
		got, err := bindiff.Parse(strings.NewReader(out))
		if err != nil || len(got) != len(files) {
			t.Fatalf("%v, %d blocks for %d files:\n%s", err, len(got), len(files), out)
		}
		getterCompare(t, files, got, want)
	}
}

// getterCompare fails each file whose C++ verdict is not binwire.Verdict's, unless binwire accepts it and C++ refuses it `noEntry`; the good file must be accepted and the last len(emberBads) files refused so.
func getterCompare(t *testing.T, files []brFile, got, want []bindiff.Result) {
	t.Helper()
	bads := 0
	for i, r := range got {
		noEntry := want[i].OK && !r.OK && strings.Contains(r.Err, getterNoEntry)
		if noEntry && i >= len(files)-len(emberBads) {
			bads++
		}
		if !noEntry && (r.OK != want[i].OK || r.Err != want[i].Err) {
			t.Errorf("%s: C++ %q (ok %v), binwire %q (ok %v)", files[i].value, r.Err, r.OK, want[i].Err, want[i].OK)
		}
	}
	if !got[0].OK || bads != len(emberBads) {
		t.Errorf("the good file accepted: %v; %d of the %d bad keys refused noEntry", got[0].OK, bads, len(emberBads))
	}
}
