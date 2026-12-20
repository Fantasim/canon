package shgen_test

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/shell"
)

// The run test (ADR-0029 §5.2, GEN-SH-RUN): what the files say, read from real shells and compared with SHELL.md §4 as the test's own reference (run_ref_test.go) maps the IR's values.
const (
	clipLen        = 80
	hostileLets    = 120
	hostileRows    = 30
	exprPrefix     = "RS_"
	baitFile       = "h"
	bashLog        = "bash %s (%s)"
	ranPrefix      = "a value ran a command: "
	rejectedPrefix = "the shell rejected the file: "
	rejectScript   = `set -eu; f() { . "$1"; }; f "$1"`
	flagC          = "-c"
	nameSh         = "sh"
	nameBusybox    = "busybox"
	hitMark        = "$(: > "
	batchLog       = "seed %d: %d names, %d bytes"
)

// hostileSeeds are P1's seed numbers (fuzzq's runs 7, 11 and 31), here feeding another generator: the same numbers do not draw the same strings.
var hostileSeeds = []uint64{7, 11, 31}

// runCase is one fixture: its package, its prefix, whether it is POSIX sh (no collection, SH-21), and the plain lists whose _LEN it holds.
type runCase struct {
	name   string
	build  func() *ir.Package
	prefix string
	posix  bool
	lens   map[string]string
}

// runCases are the shapes of SH-09 to SH-12: scalars, records with a none at each level, every collection, retired entries, empty collections, consts.
var runCases = []runCase{
	{name: "scalars", build: func() *ir.Package { return scalars("it's $HOME `id` \\ \"q\"\n") }, posix: true},
	{name: "records", build: recordsPkg, posix: true},
	{name: "consts", build: constsPkg, posix: true},
	{name: "consts, prefixed", build: constsPkg, prefix: exprPrefix, posix: true},
	{name: "collections", build: collections, lens: map[string]string{"OPTS_LEN": "3", "EMPTY_LEN": "0"}},
	{name: "scalar lists", build: scalarListsPkg, lens: map[string]string{"FLAGS_LEN": "2", "FLOATS_LEN": "4", "WAITS_LEN": "2", "COLORS_LEN": "2",
		"REFS_LEN": "2", "TEXTS_LEN": "5", "ALL_NONE_LEN": "2", "EMPTY_LEN": "0", "NUMS_LEN": "3"}},
	{name: "record lists", build: recordListsPkg, lens: map[string]string{"ROWS_LEN": "2", "MAYBE_LEN": "3", "CFG_NONE_HOSTS_LEN": "", "CFG_EMPTY_HOSTS_LEN": "0",
		"CFG_FULL_HOSTS_LEN": "2"}},
	{name: "ref chain, enum wire", build: refsByEnum},
	{name: "ref chain, @json(codes) enum", build: refsByCodes},
	{name: "refs into a stable table", build: stableRefsPkg, lens: map[string]string{"ALL_LEN": "2"}},
	{name: "dependent maps", build: depMapPkg},
	{name: "float edges", build: floatEdgesPkg, lens: map[string]string{"FS_LEN": "2"}},
	{name: "maps", build: mapsPkg},
	{name: "tables", build: tablesPkg},
	{name: "consts, collections, prefixed", build: constsCollectionsPkg, prefix: exprPrefix},
}

// runTools finds the shells and logs the bash version with the result.
func runTools(t *testing.T) shell.Tools {
	t.Helper()
	tl := shell.Find(t)
	t.Logf(bashLog, tl.Bash.Version, tl.Bash.Path)
	return tl
}

// posixTools are the shells that source a file without arrays (SH-21): bash, dash and busybox.
func posixTools(tl shell.Tools) []shell.Tool { return []shell.Tool{tl.Bash, tl.Dash, tl.Busybox} }

// runFile writes p's bash file and returns it with the reference's variables for it.
func runFile(t *testing.T, p *ir.Package, prefix string) (string, map[string]shell.Var) {
	t.Helper()
	content := generate(t, p, emit(p, ir.TargetBash, "a.sh", prefix))
	return content, referenceOf(t, p, prefix)
}

// ranProblems is a command a value ran (SH-22: a file in the sentinel directory), nothing for "".
func ranProblems(t *testing.T, sentinel string) []string {
	t.Helper()
	if sentinel == "" {
		return nil
	}
	ran, err := os.ReadDir(sentinel)
	if err != nil {
		t.Fatal(err)
	}
	if len(ran) > 0 {
		return []string{ranPrefix + ran[0].Name()}
	}
	return nil
}

// sourceProblems sources content in tool and returns what differs from want, and a command a value ran in sentinel.
func sourceProblems(t *testing.T, tool shell.Tool, content string, want map[string]shell.Var, sentinel string) []string {
	t.Helper()
	return append(diffVars(sourced(t, tool, content), want), ranProblems(t, sentinel)...)
}

// mutantProblems is sourceProblems for a file that may not be shell: one the shell rejects (Source would fail the test) is a problem, a command it ran before that too.
func mutantProblems(t *testing.T, tool shell.Tool, content string, want map[string]shell.Var, sentinel string) []string {
	t.Helper()
	t.Chdir(t.TempDir()) // a mutant that redirects writes where Source runs it, never in the package directory
	file := filepath.Join(t.TempDir(), "m.sh")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{flagC, rejectScript, nameSh, file}
	if tool.Name == nameBusybox {
		args = append([]string{nameSh}, args...)
	}
	cmd := exec.Command(tool.Path, args...)
	cmd.Env, cmd.Dir = []string{}, t.TempDir() // a mutant that redirects writes where it runs
	if out, err := cmd.CombinedOutput(); err != nil {
		return append([]string{rejectedPrefix + clip(string(out))}, ranProblems(t, sentinel)...)
	}
	return sourceProblems(t, tool, content, want, sentinel)
}

// SH-08 to SH-12, SH-19 to SH-21, SH-04, SH-09: every fixture's file is sourced (twice, in a function) and every name's bytes, and the set of names, equal the reference's; a fixture without a collection is also sourced by dash and busybox. (No sentinel here: the hostile tests hold SH-22.)
func TestRunFixtures(t *testing.T) {
	tl := runTools(t)
	for _, c := range runCases {
		content, want := runFile(t, c.build(), c.prefix)
		tools := []shell.Tool{tl.Bash}
		if c.posix {
			tools = posixTools(tl)
		}
		for _, tool := range tools {
			t.Run(c.name+"/"+tool.Name, func(t *testing.T) {
				for _, p := range sourceProblems(t, tool.OrSkip(t), content, want, "") {
					t.Error(p)
				}
			})
		}
	}
}

// SH-11: every plain list writes its _LEN, a none counted (SH-10), an optional list that is none writing none; the reference and the shell agree on each.
func TestRunLen(t *testing.T) {
	bash := runTools(t).Bash
	for _, c := range runCases {
		if len(c.lens) == 0 {
			continue
		}
		content, want := runFile(t, c.build(), c.prefix)
		res := sourced(t, bash, content)
		for _, name := range slices.Sorted(maps.Keys(c.lens)) {
			n, ok := res.Vars[name]
			switch {
			case c.lens[name] == "" && !ok:
			case c.lens[name] == "" || !ok || n.Kind != shell.KindScalar || n.Value != c.lens[name]:
				t.Errorf("%s: %s: %s = %v (%v), want %q", c.name, name, name, n, ok, c.lens[name])
			case want[name].Value != c.lens[name]:
				t.Errorf("%s: the reference holds %q at %s, want %q", c.name, want[name].Value, name, c.lens[name])
			}
		}
	}
}

// SH-19 to SH-22, SH-09 (ADR-0029 §5.2): P1's hostile fragments, and strings drawn from them, as lets, a record, an enum member and a ref: bash, dash and busybox read every one back as its bytes; no command ran.
func TestRunHostileScalars(t *testing.T) {
	tl := runTools(t)
	for i, seed := range hostileSeeds {
		sentinel := t.TempDir()
		content, want := runFile(t, hostileScalarsPkg(newPool(seed, sentinel), hostileLets, i == 0), "")
		t.Logf(batchLog, seed, len(want), len(content))
		for _, tool := range posixTools(tl) {
			t.Run(tool.Name, func(t *testing.T) {
				for _, p := range sourceProblems(t, tool.OrSkip(t), content, want, sentinel) {
					t.Error(p)
				}
			})
		}
	}
}

// SH-10, SH-11, SH-20, SH-22: hostile keys and values in every collection (a list, a sparse list, a map, an enum-keyed map, a map of records, a table with retired entries, a keyed list, a list of records): bash reads every name's bytes back, and nothing ran.
func TestRunHostileCollections(t *testing.T) {
	tl := runTools(t)
	for _, seed := range hostileSeeds {
		sentinel := t.TempDir()
		content, want := runFile(t, hostileCollectionsPkg(newPool(seed, sentinel), hostileRows), "")
		t.Logf(batchLog, seed, len(want), len(content))
		for _, p := range sourceProblems(t, tl.Bash, content, want, sentinel) {
			t.Error(p)
		}
	}
}

// perturbations are wrong expectations: each changes the reference of collections() in one way the oracle must report.
var perturbations = []struct {
	name string
	do   func(map[string]shell.Var)
}{
	{"a name the file defines is missing", func(m map[string]shell.Var) { delete(m, "SCORES") }},
	{"a name the file does not define is expected", func(m map[string]shell.Var) { m["EXTRA"] = scalar("x") }},
	{"a scalar's bytes", func(m map[string]shell.Var) { m["OPTS_LEN"] = scalar("2") }},
	{"an element's bytes", func(m map[string]shell.Var) {
		m["SCORES"] = changed(m["SCORES"], func(e []shell.Elem) { e[0].Value += "x" })
	}},
	{"an element's subscript", func(m map[string]shell.Var) { m["OPTS"] = changed(m["OPTS"], func(e []shell.Elem) { e[1].Key = "1" }) }},
	{"an element is missing", func(m map[string]shell.Var) {
		m["ITEMS_ID"] = changed(m["ITEMS_ID"], func(e []shell.Elem) { e[0].Key = "8" })
	}},
	{"an array's kind", func(m map[string]shell.Var) { v := m["SCORES_KEYS"]; v.Kind = shell.KindAssoc; m["SCORES_KEYS"] = v }},
	{"an array is a scalar", func(m map[string]shell.Var) { m["EMPTY"] = scalar("") }},
}

// changed is v with its elements copied and f applied to the copy.
func changed(v shell.Var, f func([]shell.Elem)) shell.Var {
	v.Elems = slices.Clone(v.Elems)
	f(v.Elems)
	return v
}

// ADR-0029 §5.2 (the oracle bites): the reference equals a correct file's variables; each wrong expectation is reported.
func TestRunOracleReportsWrongExpectations(t *testing.T) {
	content, want := runFile(t, collections(), "")
	res := sourced(t, runTools(t).Bash, content)
	if probs := diffVars(res, want); len(probs) > 0 {
		t.Fatalf("the reference differs from a correct file: %v", probs)
	}
	for _, p := range perturbations {
		wrong := maps.Clone(want)
		p.do(wrong)
		if len(diffVars(res, wrong)) == 0 {
			t.Errorf("%s: not reported", p.name)
		}
	}
}

// mutateQuote is P1's mutant of SH-19 applied to a generated file: a quote written as a bare ' (the escape \” dropped).
func mutateQuote(content string) string { return strings.ReplaceAll(content, "'\\''", "'") }

// ADR-0029 §5.2, §5.3 (the oracle bites): P1's mutant quoting, applied to the generated file of baitPkg, reads other bytes in every shell and runs a command (SH-22), and the oracle and the sentinel report both; the unmutated file reports neither.
func TestRunOracleReportsMutantQuoting(t *testing.T) {
	tl := runTools(t)
	for _, tool := range posixTools(tl) {
		t.Run(tool.Name, func(t *testing.T) {
			tool = tool.OrSkip(t)
			t.Chdir(t.TempDir()) // a mutant that redirects writes where Source runs it, never in the package directory
			dir := t.TempDir()
			content, want := runFile(t, baitPkg(dir), "")
			if probs := sourceProblems(t, tool, content, want, dir); len(probs) > 0 {
				t.Fatalf("the unmutated file: %v", probs)
			}
			probs := sourceProblems(t, tool, mutateQuote(content), want, dir)
			if len(probs) == 0 || !slices.ContainsFunc(probs, func(p string) bool { return strings.HasPrefix(p, ranPrefix) }) {
				t.Errorf("the mutant file was read back, or ran nothing: %v", probs)
			}
			if _, err := os.Stat(dir + "/" + baitFile); err != nil {
				t.Errorf("the mutant's command left no file: %v", err)
			}
		})
	}
}

// doubleQuoted is P1's other mutant of SH-19: each name and text of the reference written as NAME="text" with only the double quote escaped; the texts that run a command through $(...) come first, since a text ending in a backslash swallows the lines after it.
func doubleQuoted(want map[string]shell.Var, sentinel string) string {
	names := slices.Sorted(maps.Keys(want))
	hits := func(n string) bool { return strings.Contains(want[n].Value, hitMark+sentinel) }
	slices.SortStableFunc(names, func(a, b string) int {
		switch {
		case hits(a) == hits(b):
			return 0
		case hits(a):
			return -1
		}
		return 1
	})
	var b strings.Builder
	for _, n := range names {
		b.WriteString(n + "=\"" + strings.ReplaceAll(want[n].Value, "\"", "\\\"") + "\"\n")
	}
	return b.String()
}

// expanding are texts a double quote reads as other bytes though nothing runs: a doubled backslash, a backslash before a line break.
var expanding = map[string]string{"EXPAND_BACKSLASH": "x\\\\y", "EXPAND_JOIN": "p\\\nq"}

// parseable is the part of want that a double-quote mutant file still parses without a command (no $ or backtick, no trailing backslash), with the texts of expanding.
func parseable(want map[string]shell.Var) map[string]shell.Var {
	out := map[string]shell.Var{}
	for n, v := range expanding { //canon:unordered a map built from a map
		out[n] = scalarOf(v)
	}
	for _, n := range slices.Sorted(maps.Keys(want)) {
		if v := want[n].Value; !strings.ContainsAny(v, "$`") && !strings.HasSuffix(v, "\\") {
			out[n] = want[n]
		}
	}
	return out
}

// ADR-0029 §5.3 (the oracle bites, P1's two mutant quotings over the hostile table): the unescaped single-quote mutant of a generated file, and the double-quote mutant built from the reference's names and texts, are each reported in every shell; the double-quote one also runs a command the sentinel directory catches (SH-22).
func TestRunOracleReportsMutantsOverHostileTable(t *testing.T) {
	for _, tool := range posixTools(runTools(t)) {
		t.Run(tool.Name, func(t *testing.T) {
			tool = tool.OrSkip(t)
			single := t.TempDir()
			content, want := runFile(t, hostileScalarsPkg(newPool(hostileSeeds[0], single), hostileLets, false), "")
			if probs := mutantProblems(t, tool, mutateQuote(content), want, single); len(probs) == 0 {
				t.Errorf("the unescaped single-quote mutant was read back")
			}
			double := t.TempDir()
			_, want = runFile(t, hostileScalarsPkg(newPool(hostileSeeds[0], double), hostileLets, false), "")
			probs := mutantProblems(t, tool, doubleQuoted(want, double), want, double)
			if len(probs) == 0 || !slices.ContainsFunc(probs, func(p string) bool { return strings.HasPrefix(p, ranPrefix) }) {
				t.Errorf("the double-quote mutant was read back, or ran nothing: %d problems", len(probs))
			}
			sub := parseable(want)
			probs = mutantProblems(t, tool, doubleQuoted(sub, ""), sub, "")
			if !slices.ContainsFunc(probs, func(p string) bool { return !strings.HasPrefix(p, rejectedPrefix) && !strings.HasPrefix(p, ranPrefix) }) {
				t.Errorf("the double-quote mutant over the texts that parse was not read as other bytes: %v", probs)
			}
		})
	}
}
