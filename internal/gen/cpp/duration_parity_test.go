package cppgen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

const (
	clockPkg  = "demo.clock"
	clockDoc  = "ClockDoc"
	clockFile = "clock.json"
	// The Duration texts CODEGEN.md §5.13's Failure texts bind in every target.
	durNull    = "null"
	durNumber  = "expected a number"
	durRange   = "expected a duration within the Duration range"
	durWhole   = "expected a whole number of milliseconds"
	clockStart = `{"value": {"millis": 0, "secs": 0, "mins": 0, "hours": 0, "days": 0}}`
)

// clockUnits are ClockDoc.value's fields: one Duration of each wire unit, its wire key, and its unit (WIRE.md §5.1).
var clockUnits = []struct {
	key  string
	unit types.Unit
}{{"millis", types.UnitMs}, {"secs", types.UnitS}, {"mins", types.UnitM}, {"hours", types.UnitH}, {"days", types.UnitD}}

// clockPackage is demo.clock in types mode in C++ and Go: a record of one Duration per wire unit, and ClockDoc holding it.
func clockPackage() (*ir.Package, *ir.Emit) {
	clock := &ir.Record{Pkg: clockPkg, Name: "Clock"}
	for _, u := range clockUnits {
		f := field(u.key, u.key, "", tDuration)
		f.Unit = u.unit
		clock.Fields = append(clock.Fields, f)
	}
	p := &ir.Package{Name: clockPkg, Dir: "demo/clock", Types: []ir.Type{clock}}
	p.Types = append(p.Types, holding(clockPkg, clockDoc, "value", ir.TypeRef{Kind: types.Record, Named: clock}))
	p.Emits = typesEmits(p, "clock")
	return p, p.Emits[1]
}

// durCase is one source-wire Duration token at one unit's field: the milliseconds both decoders read, or the text they refuse it with.
type durCase struct {
	name, key, raw string
	ms             int64
	err            string
}

// dump is the line both drivers print for a value: the milliseconds of each field.
func (c durCase) dump() string {
	if c.err != "" {
		return clockDoc + ": $.value." + c.key + ": " + c.err
	}
	var parts []string
	for _, u := range clockUnits {
		ms := int64(0)
		if u.key == c.key {
			ms = c.ms
		}
		parts = append(parts, fmt.Sprintf("%s=%d", u.key, ms))
	}
	return strings.Join(parts, " ")
}

// durCases: WIRE.md §5.1, CODEGEN.md §5.13 (Failure texts): the Go and C++ types-mode decoders read a Duration's integer or fraction of each unit alike, and refuse it, out of range on either side, not a whole number of milliseconds, of another JSON kind or null, with one text.
var durCases = []durCase{
	{name: "ms_int", key: "millis", raw: "1500", ms: 1500},
	{name: "ms_negative", key: "millis", raw: "-7", ms: -7},
	{name: "ms_negzero", key: "millis", raw: "-0", ms: 0},
	{name: "ms_float_whole", key: "millis", raw: "2.0", ms: 2},
	{name: "ms_exp", key: "millis", raw: "1e3", ms: 1000},
	{name: "ms_max", key: "millis", raw: "9223372036854", ms: 9223372036854},
	{name: "ms_min", key: "millis", raw: "-9223372036854", ms: -9223372036854},
	{name: "ms_over", key: "millis", raw: "9223372036855", err: durRange},
	{name: "ms_under", key: "millis", raw: "-9223372036855", err: durRange},
	{name: "ms_over_unsigned", key: "millis", raw: "9223372036854775808", err: durRange},
	{name: "ms_over_float", key: "millis", raw: "18446744073709551616", err: durRange},
	{name: "ms_half", key: "millis", raw: "1.5", err: durWhole},
	{name: "s_int", key: "secs", raw: "2", ms: 2000},
	{name: "s_fraction", key: "secs", raw: "0.5", ms: 500},
	{name: "s_milli", key: "secs", raw: "0.001", ms: 1},
	{name: "s_exp_fraction", key: "secs", raw: "1.25e1", ms: 12500},
	{name: "s_max_int", key: "secs", raw: "9223372036", ms: 9223372036000},
	{name: "s_over_int", key: "secs", raw: "9223372037", err: durRange},
	{name: "s_under_int", key: "secs", raw: "-9223372037", err: durRange},
	{name: "s_over_fraction", key: "secs", raw: "9223372036.855", err: durRange},
	{name: "s_under_fraction", key: "secs", raw: "-9223372036.855", err: durRange},
	{name: "s_huge", key: "secs", raw: "1e400", err: durRange},
	{name: "s_tenth_ms", key: "secs", raw: "0.0005", err: durWhole},
	{name: "s_not_whole", key: "secs", raw: "1.0015", err: durWhole},
	{name: "m_int", key: "mins", raw: "3", ms: 180000},
	{name: "m_fraction", key: "mins", raw: "1.5", ms: 90000},
	{name: "m_over", key: "mins", raw: "153722868", err: durRange},
	{name: "m_not_whole", key: "mins", raw: "0.00001", err: durWhole},
	{name: "h_int", key: "hours", raw: "2", ms: 7200000},
	{name: "h_fraction", key: "hours", raw: "0.25", ms: 900000},
	{name: "h_over", key: "hours", raw: "-2562048", err: durRange},
	{name: "d_int", key: "days", raw: "106751", ms: 9223286400000},
	{name: "d_fraction", key: "days", raw: "0.5", ms: 43200000},
	{name: "d_over", key: "days", raw: "106752", err: durRange},
	{name: "d_under", key: "days", raw: "-106752", err: durRange},
	{name: "d_not_whole", key: "days", raw: "0.00000001", err: durWhole},
	{name: "string", key: "secs", raw: `"5"`, err: durNumber},
	{name: "bool", key: "millis", raw: "true", err: durNumber},
	{name: "array", key: "secs", raw: "[1]", err: durNumber},
	{name: "empty_array", key: "mins", raw: "[]", err: durNumber},
	{name: "object", key: "hours", raw: "{}", err: durNumber},
	{name: "null", key: "days", raw: "null", err: durNull},
}

// write writes the case's file under dir and returns the drivers' argument.
func (c durCase) write(t *testing.T, dir string) string {
	t.Helper()
	caseDir := filepath.Join(dir, c.name)
	if err := os.MkdirAll(caseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(clockStart, `"`+c.key+`": 0`, `"`+c.key+`": `+c.raw, 1)
	if text == clockStart {
		t.Fatalf("%s: no field %s", c.name, c.key)
	}
	path := filepath.Join(caseDir, clockFile)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// WIRE.md §5.1, CODEGEN.md §5.13 (Failure texts): the Go and C++ types-mode decoders turn every source-wire Duration of durCases into the same line. It fails on a C++ runtime whose SourceDuration answers an out-of-range integer or a non-number with the integer text.
func TestSourceDurationParity(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles generated Go and C++")
	}
	p, goEmit := clockPackage()
	dir := t.TempDir()
	args := make([]string, len(durCases))
	for i, c := range durCases {
		args[i] = c.write(t, dir)
	}
	check := func(target, out string) {
		got := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if len(got) != len(durCases) {
			t.Fatalf("%s: %d lines for %d cases:\n%s", target, len(got), len(durCases), out)
		}
		for i, c := range durCases {
			if got[i] != c.dump() {
				t.Errorf("%s: %s (%s):\n got %s\nwant %s", target, c.name, c.raw, got[i], c.dump())
			}
		}
	}
	check("go", runGo(t, []parityUnit{{p, goEmit, "clock.gen.cpp"}}, "clock_main.go", args))
	writeFiles(t, dir, generate(t, p))
	copyFile(t, filepath.Join("testdata", "main", "clock_main.cpp"), filepath.Join(dir, "main.cpp"), same)
	for _, out := range buildAndRun(t, dir, []string{"main.cpp", "clock.gen.cpp"}, args...) {
		check("c++", out)
	}
}
