package cppgen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	clockPkg  = "demo.clock"
	clockDoc  = "ClockDoc"
	clockFile = "clock.json"
	// The Duration texts CODEGEN.md §5.13's Failure texts bind in every target.
	durNull   = "null"
	durNumber = "expected a number"
	durRange  = "expected a duration within the Duration range"
	durWhole  = "expected a whole number of milliseconds"
)

// clockSlot is one place a Duration is read in demo.clock's Clock: its error path under $.value, the JSON text holding it (%s is the number), and the label its dump line gives it.
type clockSlot struct {
	key, site, label string
}

// clockSlots: a Duration of each wire unit, then one in a list, in an optional, under @json(path:) and in a variant case's field (WIRE.md §5.1, §5.4, §5.5.3, §5.6).
var clockSlots = []clockSlot{
	{"millis", `"millis": %s`, "millis"}, {"secs", `"secs": %s`, "secs"}, {"mins", `"mins": %s`, "mins"}, {"hours", `"hours": %s`, "hours"}, {"days", `"days": %s`, "days"},
	{"waits[0]", `"waits": [%s]`, "waits"}, {"maybe", `"maybe": %s`, "maybe"}, {"legacy.delay", `"legacy": {"delay": %s}`, "legacy"},
	{"event.after", `"event": {"kind": "wait", "after": %s}`, "after"},
}

// clockUnits are Clock's first fields: one Duration of each wire unit, its wire key, and its unit (WIRE.md §5.1).
var clockUnits = []struct {
	key  string
	unit types.Unit
}{{"millis", types.UnitMs}, {"secs", types.UnitS}, {"mins", types.UnitM}, {"hours", types.UnitH}, {"days", types.UnitD}}

// clockStart is a ClockDoc with every Duration 0.
func clockStart() string { return clockWith("", "") }

// clockWith is clockStart with the slot at key holding raw.
func clockWith(key, raw string) string {
	parts := make([]string, len(clockSlots))
	for i, s := range clockSlots {
		parts[i] = fmt.Sprintf(s.site, map[bool]string{true: raw, false: "0"}[s.key == key])
	}
	return `{"value": {` + strings.Join(parts, ", ") + `}}`
}

// clockPackage is demo.clock in types mode in C++ and Go: a record of one Duration per wire unit, and ClockDoc holding it.
func clockPackage() (*ir.Package, *ir.Emit) {
	clock := &ir.Record{Pkg: clockPkg, Name: "Clock"}
	for _, u := range clockUnits {
		f := field(u.key, u.key, "", tDuration)
		f.Unit = u.unit
		clock.Fields = append(clock.Fields, f)
	}
	secs := func(f *ir.Field) *ir.Field {
		f.Unit = types.UnitS
		return f
	}
	maybe := secs(field("maybe", "maybe", "", tDuration))
	maybe.Optional, maybe.Default = true, &value.None{}
	wait := &ir.Variant{Pkg: clockPkg, Name: "Event", Tag: "kind", Cases: []*ir.Case{
		{Name: "wait", Wire: "wait", Fields: []*ir.Field{secs(field("after", "after", "", tDuration))}},
	}}
	clock.Fields = append(clock.Fields, secs(field("waits", "waits", "", listOf(tDuration))), maybe,
		secs(&ir.Field{Name: "legacyDelay", WirePath: []string{"legacy", "delay"}, Type: tDuration}),
		field("event", "event", "", ir.TypeRef{Kind: types.Variant, Named: wait}))
	p := &ir.Package{Name: clockPkg, Dir: "demo/clock", Types: []ir.Type{wait, clock}}
	p.Types = append(p.Types, holding(clockPkg, clockDoc, "value", ir.TypeRef{Kind: types.Record, Named: clock}))
	p.Emits = typesEmits(p, "clock")
	return p, p.Emits[1]
}

// durCase is one source-wire Duration token at one unit's field: the milliseconds both decoders read, or the text they refuse it with.
type durCase struct {
	name, key, raw string
	ms             int64
	err            string
	none           bool // an optional left none
	// limit: a token whose double is not the token (9223372036854.0001): C++'s types decoders judge the double (DECISIONS 699, a limit of v0.5), as does TypeScript's decode<T>, which is handed one.
	limit bool
}

// dump is the line both drivers print for a value: the milliseconds of each field.
func (c durCase) dump() string {
	if c.err != "" {
		return clockDoc + ": $.value." + c.key + ": " + c.err
	}
	parts := make([]string, len(clockSlots))
	for i, s := range clockSlots {
		got := "0"
		if s.key == c.key {
			got = strconv.FormatInt(c.ms, 10)
			if c.none {
				got = "none"
			}
		}
		parts[i] = s.label + "=" + got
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
	{name: "ms_max_half", key: "millis", raw: "9223372036854.5", err: durRange},
	{name: "ms_min_half", key: "millis", raw: "-9223372036854.5", err: durRange},
	{name: "ms_over_half", key: "millis", raw: "9223372036855.5", err: durRange},
	{name: "ms_max_tenth_thousandth", key: "millis", raw: "9223372036854.0001", err: durRange, limit: true},
	{name: "d_last_over_half", key: "days", raw: "106751.99116730063", err: durRange},
	{name: "ms_over_long", key: "millis", raw: "100000000000000000000.0000000000000000000000000000000000000000000000000000000000000000000001", err: durRange},
	{name: "list_int", key: "waits[0]", raw: "2", ms: 2000},
	{name: "list_over", key: "waits[0]", raw: "9223372037", err: durRange},
	{name: "list_not_whole", key: "waits[0]", raw: "0.0005", err: durWhole},
	{name: "list_kind", key: "waits[0]", raw: "[]", err: durNumber},
	{name: "list_null", key: "waits[0]", raw: "null", err: durNull},
	{name: "optional_int", key: "maybe", raw: "1.5", ms: 1500},
	{name: "optional_none", key: "maybe", raw: "null", none: true},
	{name: "optional_over", key: "maybe", raw: "-9223372037", err: durRange},
	{name: "optional_kind", key: "maybe", raw: "true", err: durNumber},
	{name: "path_int", key: "legacy.delay", raw: "0.25", ms: 250},
	{name: "path_over", key: "legacy.delay", raw: "9223372037", err: durRange},
	{name: "path_not_whole", key: "legacy.delay", raw: "0.0005", err: durWhole},
	{name: "path_null", key: "legacy.delay", raw: "null", err: durNull},
	{name: "case_int", key: "event.after", raw: "3", ms: 3000},
	{name: "case_over", key: "event.after", raw: "9223372037", err: durRange},
	{name: "case_not_whole", key: "event.after", raw: "0.0005", err: durWhole},
	{name: "case_kind", key: "event.after", raw: "{}", err: durNumber},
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
	text := clockWith(c.key, c.raw)
	if text == clockStart() {
		t.Fatalf("%s: no slot %s", c.name, c.key)
	}
	path := filepath.Join(caseDir, clockFile)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// WIRE.md §5.1, CODEGEN.md §5.13 (Failure texts): the Go and C++ types-mode decoders turn every source-wire Duration of durCases into the same line. It fails on a C++ runtime whose SourceDuration answers an out-of-range integer or a non-number with the integer text.
func TestSourceDurationParity(t *testing.T) {
	t.Parallel()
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
			if got[i] != c.dump() && !(c.limit && target == "c++") {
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
