package cppgen_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
)

const (
	clockTSFile = "clock.ts"
	clockTSMain = "run.mjs"
	// clockTSScript reads each argument's file through parse<T> then decode<T> (of the text JSON.parse reads), printing the milliseconds of each field or the error's text.
	clockTSScript = `import {parseClockDoc, decodeClockDoc} from './js/clock.js';
import fs from 'node:fs';
const show = (read) => { try { const v = read().value; const after = v.event.kind === 'wait' ? v.event.after : -1; return ['millis', 'secs', 'mins', 'hours', 'days'].map((k) => k + '=' + v[k]).join(' ') + ' waits=' + v.waits[0] + ' maybe=' + (v.maybe ?? 'none') + ' legacy=' + v.legacyDelay + ' after=' + after; } catch (e) { return String(e.message); } };
for (const p of process.argv.slice(2)) {
  const text = fs.readFileSync(p, 'utf8');
  console.log(show(() => parseClockDoc(text)) + '\t' + show(() => decodeClockDoc(JSON.parse(text))));
}
`
)

// jsonParseInfinite reports a number token that JSON.parse reads as Infinity.
func jsonParseInfinite(raw string) bool {
	_, err := strconv.ParseFloat(raw, 64)
	return errors.Is(err, strconv.ErrRange) && !strings.Contains(raw, "e-")
}

// clockTSBuild writes the generated TypeScript of demo.clock and the runner into a directory and returns it with the source files.
func clockTSBuild(t *testing.T) (dir string, sources []string) {
	t.Helper()
	p, _ := clockPackage()
	e := &ir.Emit{Target: ir.TargetTS, Out: clockTSFile, FileName: clockTSFile, Dir: "demo/clock/out/ts", Mode: ir.ModeTypes}
	files, err := tsgen.Generate(p, e)
	if err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	for _, f := range files {
		path := filepath.Join(dir, f.Path)
		if err := os.WriteFile(path, f.Content, 0o644); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(f.Path, ".ts") {
			sources = append(sources, path)
		}
	}
	for _, f := range [][2]string{{"package.json", `{"type":"module"}`}, {clockTSMain, clockTSScript}} {
		if err := os.WriteFile(filepath.Join(dir, f[0]), []byte(f[1]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, sources
}

// clockTSRun compiles the sources with compiler c and runs durCases' files through the runner: its lines.
func clockTSRun(t *testing.T, tc tsc.Toolchain, c tsc.Compiler, dir string, sources []string) []string {
	t.Helper()
	args := append([]string{c.Script, "--outDir", filepath.Join(dir, "js")}, tsc.Args(tc.Typings, sources...)...)
	if out, err := exec.Command(tc.Node, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", c.Name, err, out)
	}
	cases := make([]string, len(durCases))
	for i, d := range durCases {
		cases[i] = d.write(t, dir)
	}
	out, err := exec.Command(tc.Node, append([]string{filepath.Join(dir, clockTSMain)}, cases...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", c.Name, err, out)
	}
	return strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
}

// WIRE.md §5.1, CODEGEN.md §5.13 (Failure texts): the TypeScript types-mode decoders, parse<T> of the text and decode<T> of the parsed value, turn every source-wire Duration of durCases into the line the Go and C++ decoders give (TestSourceDurationParity); the width of an integer is the one exception §5.13 grants, not a Duration's. It does not skip when CANON_REQUIRE_TS is set.
func TestSourceDurationParityTS(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles generated TypeScript")
	}
	tc := tsc.Find(t)
	dir, sources := clockTSBuild(t)
	for _, c := range tc.Compilers {
		got := clockTSRun(t, tc, c, dir, sources)
		if len(got) != len(durCases) {
			t.Fatalf("%s: %d lines for %d cases", c.Name, len(got), len(durCases))
		}
		clockTSCompare(t, c.Name, got)
	}
}

// clockTSCompare reports each line of got, parse's then decode's, that is not its case's dump.
func clockTSCompare(t *testing.T, compiler string, got []string) {
	t.Helper()
	for i, d := range durCases {
		for k, line := range strings.Split(got[i], "\t") {
			if k == 1 && (d.limit || jsonParseInfinite(d.raw)) { // decode<T> is handed JSON.parse's value, which holds no token past a double's range
				continue
			}
			if line != d.dump() {
				t.Errorf("%s %s: %s (%s):\n got %s\nwant %s", compiler, []string{"parse", "decode"}[min(k, 1)], d.name, d.raw, line, d.dump())
			}
		}
	}
}
