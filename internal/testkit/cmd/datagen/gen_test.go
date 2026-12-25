package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	bingen "github.com/fantasim/canonlang/internal/gen/bin"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/rng"
)

// The bounds of B1-B8 (ADR-0028 §10.4 Decision 5, adjudication B3), canon 0.4.0's bytes kept per row, the default scales and the numbers the tests name.
const (
	noBound            = -1 // no caller's bound: the table names C's, and a row it lacks misses
	boundCB2           = 0.10
	boundCB2Cxx        = 0.8
	boundCB3           = 0.02
	boundCB3Cxx        = 0.8
	boundCB4           = 0
	boundCB5           = 64 << 10
	boundCB6           = 0
	boundCB6Context    = 56
	boundCB7Mem        = 8 << 10
	boundCRow          = 1000 // nanoseconds
	boundCWalk         = 0.5
	boundCScan         = 20
	boundB1            = 0.10
	boundB2            = 0.10
	boundB2JSON        = 0.5
	boundB3Native      = 0.02
	boundB3TS          = 5 * time.Millisecond
	boundB3TSScale     = 1.5
	boundB4            = 0.05
	boundB5Native      = 0.25
	boundB5TS          = 0.6
	boundB6Rows        = 1.05
	boundB6Cpp         = 0.75
	boundB6Go          = 0.75
	boundB6TS          = 1.15
	boundB6TS10x       = 1.25
	boundRealB2TS      = 0.15
	boundRealB4Cpp     = 0.15
	boundRealB6Go      = 1.25
	boundRealB6Cpp     = 1.10
	boundB7            = 12
	capB7              = 3 << 30
	boundB8CPU         = 1.25
	boundB8RSS         = 1.10
	boundB8Emit        = 1.5
	defaultScales      = "1 10 100"
	smallEnumMax       = 256
	enumMaxMembers     = 12000
	rowsSmall          = 120
	scaleCheck         = 3
	permilleScale      = 1000
	ratePermille       = 25
	adrNonePermille    = 665
	adrDefaultPermille = 87
	defaultedFields    = 21
	jsonTextMin        = 13_000_000
	jsonTextMax        = 18_500_000
	profileSample      = 10
)

// canon 0.4.0's bytes kept per row of the types decoders on the bench table, measured once on 2026-12-14 with
// `go test ./internal/testkit/cmd/datagen -run TestV040KeptPerRow -datagen.v040 <canon built from git archive v0.4.0>` (two runs: Go
// 896.67 and 898.02, C++ 1113.77 twice). They never change afterwards.
const (
	v040KeptPerRowCpp = 1114
	v040KeptPerRowGo  = 897
)

// errBadScale is a -datagen.scales word that is no positive whole number.
var errBadScale = errors.New("-datagen.scales must be positive whole numbers")

// ADR-0028 §10.4 Decision 2 with the real Item's shape (log 2026-12-14 01:40, 04:05): 90 fields, 81 optional, 21 with a default; 28 Int32, 3 dependent, 33 enum (23 of at most 256 members, 10 up to 12,000), 4 ref (2 own, 2 into the 21,287 texts), 6 String, 4 Float, 5 Duration, 5 Bool, 1 flag list, 1 nested record; a 1x JSON text within §10.1's 13-18.5 MB.
func TestProfile(t *testing.T) {
	fields := fieldsOf(rng.New(seed), rows1x)
	count := map[kind]int{}
	optional, defaulted, small, big, own, text := 0, 0, 0, 0, 0, 0
	for _, f := range fields {
		count[f.kind]++
		if f.optional {
			optional++
		}
		if f.def != "" {
			defaulted++
		}
		switch {
		case f.kind == kindEnum && f.size <= smallEnumMax:
			small++
		case f.kind == kindEnum:
			big++
		case f.kind == kindRef && f.typ == refOwnType:
			own++
		case f.kind == kindRef:
			text++
		}
	}
	want := map[kind]int{kindInt: 28, kindDep: 3, kindEnum: 33, kindRef: 4, kindString: 6, kindFloat: 4, kindDuration: 5, kindBool: 5, kindFlags: 1, kindNested: 1}
	for k, n := range want {
		if count[k] != n {
			t.Errorf("kind %d: %d fields, want %d", k, count[k], n)
		}
	}
	if len(fields) != 90 || optional != 81 || defaulted != defaultedFields {
		t.Errorf("%d fields, %d optional, %d with a default; want 90, 81 and %d", len(fields), optional, defaulted, defaultedFields)
	}
	if small != 23 || big != 10 || own != 2 || text != 2 {
		t.Errorf("enums %d small and %d big, refs %d and %d", small, big, own, text)
	}
	if slices.Max(bigEnumSizes[:]) != enumMaxMembers {
		t.Errorf("the largest enum has %d members, want %d", slices.Max(bigEnumSizes[:]), enumMaxMembers)
	}
	got := jsonTextOf1x(t)
	t.Logf("the 1x JSON text: about %d bytes", got)
	if got < jsonTextMin || got > jsonTextMax {
		t.Errorf("the 1x JSON text is about %d bytes, want %d to %d (ADR-0028 §10.1)", got, jsonTextMin, jsonTextMax)
	}
}

// jsonTextOf1x is the size of the 1x JSON text, from a tenth of its rows (the rows are drawn alike at every size, and
// the evaluator at 1x is the bench's): the bytes the build's `@text` writer gives that sample, times ten.
func jsonTextOf1x(t *testing.T) int {
	t.Helper()
	n := rows1x / profileSample
	dir := filepath.Join(t.TempDir(), "p")
	if err := writeProject(dir, variantTypes, n); err != nil {
		t.Fatal(err)
	}
	a := analyse(t, dir)
	_, entries := scaledItems(t, a.items, 1)
	return len(jsonFile(t, a.items, entries)) * rows1x / n
}

// ADR-0028 §10.4 Decision 2, log 2026-12-14 04:05 (R2): 66.5% of the optional cells are none (written `none` with a default, omitted without), 8.7% of a defaulted field's cells hold its default, and the Int cells not none are 78/12/10% of one, two, three or four bytes.
func TestRates(t *testing.T) {
	r := rng.New(seed)
	g := newRowGen(r, fieldsOf(r, rows1x), rows1x)
	var c rateCount
	for range rows1x {
		disc := map[string]string{}
		for _, f := range g.fields {
			text, written := g.field(f, disc)
			c.add(t, f, text, written)
		}
	}
	within := func(name string, got, total int, permille int) {
		t.Logf("%s: %d of %d cells, %d per mille", name, got, total, got*permilleScale/total)
		if d := got*permilleScale/total - permille; d > ratePermille || d < -ratePermille {
			t.Errorf("%s: %d of %d, want about %d per mille", name, got, total, permille)
		}
	}
	within("none", c.none, c.optional, adrNonePermille)
	within("default", c.def, c.defaultCells, adrDefaultPermille)
	ints := c.ints
	cells := ints[0] + ints[1] + ints[2]
	within("one-byte Ints", ints[0], cells, 780)
	within("two-byte Ints", ints[1], cells, 120)
	within("three- or four-byte Ints", ints[2], cells, 100)
}

// rateCount are the cells TestRates counts: the optional ones and their nones, the cells of the fields with a default
// and those that hold it, and the Int cells that are not none by magnitude class.
type rateCount struct {
	none, optional, def, defaultCells int
	ints                              [3]int
}

// add counts one cell of field f, its literal text and whether the row writes it; a none written against its field's
// default (written without one, omitted with one) ends the test.
func (c *rateCount) add(t *testing.T, f fieldSpec, text string, written bool) {
	t.Helper()
	if f.kind == kindInt && text != noneLit {
		c.ints[magnitudeClass(t, text, written)]++
	}
	if !f.optional {
		return
	}
	c.optional++
	if text == noneLit {
		c.none++
		if written != (f.def != "") {
			t.Fatalf("%s: a none is written %v with default %q", f.name, written, f.def)
		}
	}
	if f.def != "" {
		c.defaultCells++
		if !written {
			c.def++
		}
	}
}

// magnitudeClass is 0, 1 or 2 for an Int cell of one, two, or three or four bytes: a cell omitted for its default holds the default.
func magnitudeClass(t *testing.T, text string, written bool) int {
	t.Helper()
	if !written {
		text = defaultInt
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		t.Fatalf("an Int cell %q: %v", text, err)
	}
	switch {
	case n < intShortLimit:
		return 0
	case n < intMediumLimit:
		return 1
	}
	return 2
}

// Determinism (DOCTRINE §5): the same variant and rows write the same bytes; a variant changes only its emits.
func TestProjectIsDeterministic(t *testing.T) {
	first, err := itemsSource(variantFull, rowsSmall)
	second, err2 := itemsSource(variantFull, rowsSmall)
	if err != nil || err2 != nil || first != second {
		t.Fatalf("two runs differ: %v %v", err, err2)
	}
	types, err := itemsSource(variantTypes, rowsSmall)
	if err != nil || strings.Contains(types, "emit bin") || !strings.Contains(first, "emit bin") {
		t.Errorf("the types variant carries emit bin, or the full one lacks it: %v", err)
	}
	if _, err := itemsSource("nope", rowsSmall); !errors.Is(err, errBadVariant) {
		t.Errorf("an unknown variant: %v", err)
	}
}

// The command's contract (doc.go): -out is required and empty, -rows positive, -variant known.
func TestValidate(t *testing.T) {
	tests := []struct {
		name string
		o    options
		args int
		want error
	}{
		{"ok", options{out: "x", variant: variantFull, rows: 1}, 0, nil},
		{"no out", options{variant: variantFull, rows: 1}, 0, errNoOut},
		{"no rows", options{out: "x", variant: variantFull}, 0, errBadRows},
		{"variant", options{out: "x", variant: "y", rows: 1}, 0, errBadVariant},
		{"args", options{out: "x", variant: variantFull, rows: 1}, 1, errArgs},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validate(tt.o, tt.args); !errors.Is(err, tt.want) {
				t.Errorf("validate(%+v, %d) = %v, want %v", tt.o, tt.args, err, tt.want)
			}
		})
	}
	out := filepath.Join(t.TempDir(), "p")
	if code := run([]string{"-out", out, "-rows", "0"}, io.Discard); code != exitUsage {
		t.Errorf("-rows 0 exits %d, want %d", code, exitUsage)
	}
	if code := run([]string{"-out", out, "-rows", "2"}, io.Discard); code != exitOK {
		t.Errorf("a valid run exits %d", code)
	}
	if code := run([]string{"-out", out, "-rows", "2"}, io.Discard); code != exitUsage {
		t.Errorf("a second run into the same directory exits %d, want %d", code, exitUsage)
	}
}

// ADR-0028 §10.4 Decision 3: the scaled value is the 1× rows k times with fresh keys, and the build's writers give, at 1×, the bytes `canon build` wrote.
func TestScaledValue(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "p")
	if err := writeProject(dir, variantFull, rowsSmall); err != nil {
		t.Fatal(err)
	}
	a := analyse(t, dir)
	one, oneEntries := scaledItems(t, a.items, 1)
	three, threeEntries := scaledItems(t, a.items, scaleCheck)
	e := a.items.Emits[slices.IndexFunc(a.items.Emits, func(e *ir.Emit) bool { return e.Target == ir.TargetBin })]
	files, err := bingen.Generate(a.items, e)
	if err != nil || len(files) != 1 {
		t.Fatalf("bingen of the original: %v", err)
	}
	if got := binFile(t, one); string(got) != string(files[0].Content) {
		t.Errorf("the writers' 1x file is not the original's")
	}
	keys := map[string]bool{}
	for _, row := range threeEntries {
		keys[row.Ident.Key.S] = true
	}
	if len(threeEntries) != rowsSmall*scaleCheck || len(keys) != len(threeEntries) {
		t.Errorf("%d entries, %d keys; want %d each", len(threeEntries), len(keys), rowsSmall*scaleCheck)
	}
	if len(binFile(t, three)) <= len(files[0].Content) || len(jsonFile(t, a.items, threeEntries)) <= len(jsonFile(t, a.items, oneEntries)) {
		t.Errorf("the scaled files are no larger than the 1x ones")
	}
}

// ADR-0028 §10.4 Decision 5 (adjudication B3, final) and DECISIONS 693: the bounds are the ones the ADR fixes as 693 amends them, the real run's and the generated run's tables are pinned, and the scales are those of `make bench-binary`.
func TestBoundsAreTheADRs(t *testing.T) {
	want := map[string][2]float64{
		"B1": {boundB1, 0.10}, "B2": {boundB2, 0.10}, "B2 JSON.parse + decode": {boundB2JSON, 0.5},
		"B3 C++ and Go": {boundB3Native, 0.02}, "B3 TypeScript, 1x (ns)": {float64(boundB3TS), float64(5 * time.Millisecond)}, "B3 TypeScript, 100x": {boundB3TSScale, 1.5},
		"B4": {boundB4, 0.05}, "B5 C++ and Go": {boundB5Native, 0.25}, "B5 TypeScript": {boundB5TS, 0.6},
		"B6 rows": {boundB6Rows, 1.05}, "B6 C++": {boundB6Cpp, 0.75}, "B6 Go (b)": {boundB6Go, 0.75}, "B6 TypeScript": {boundB6TS, 1.15}, "B6 TypeScript 10x (DECISIONS 703)": {boundB6TS10x, 1.25},
		"real B2 TypeScript": {boundRealB2TS, 0.15}, "real B4 C++": {boundRealB4Cpp, 0.15}, "real B6 (a) Go": {boundRealB6Go, 1.25}, "real B6 (a) C++": {boundRealB6Cpp, 1.10},
		"B7": {boundB7, 12}, "B7 cap": {capB7, 3 << 30},
		"B8 CPU": {boundB8CPU, 1.25}, "B8 RSS": {boundB8RSS, 1.10}, "B8 emit": {boundB8Emit, 1.5},
	}
	for name, b := range want {
		if b[0] != b[1] {
			t.Errorf("%s: the bound is %v, the ADR says %v", name, b[0], b[1])
		}
	}
	profile := map[string][2]int{
		"rows": {rows1x, 7696}, "fields": {fieldCount, 90}, "optional": {optionalCount, 81}, "none": {nonePermille, adrNonePermille},
		"default": {defaultPermille, adrDefaultPermille}, "one-byte Ints": {intShortPermille, 780}, "two-byte Ints": {intMediumPermille, 120},
		"distinct strings": {stringDistinctPermille, 333}, "text table": {textRefTarget, 21287},
	}
	for name, p := range profile {
		if p[0] != p[1] {
			t.Errorf("%s: the profile says %d, the ADR %d", name, p[0], p[1])
		}
	}
	if scales, err := parseScales(defaultScales); err != nil || !slices.Equal(scales, []int{1, 10, 100}) {
		t.Errorf("the default scales are %v (%v), want 1 10 100", scales, err)
	}
	if _, err := parseScales("1 x"); !errors.Is(err, errBadScale) {
		t.Errorf("a scale that is no number: %v", err)
	}
	if v040KeptPerRowCpp <= 0 || v040KeptPerRowGo <= 0 {
		t.Errorf("canon 0.4.0's figures are not measured: %d, %d", v040KeptPerRowCpp, v040KeptPerRowGo)
	}
}

// parseScales is the scales of a -datagen.scales text; none when it is empty.
func parseScales(text string) ([]int, error) {
	var out []int
	for _, f := range strings.Fields(text) {
		n, err := strconv.Atoi(f)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("%q: %w", f, errBadScale)
		}
		out = append(out, n)
	}
	return out, nil
}

// The C build of the bench (ADR-0031 §5.5): the compilers, the standard of their rows, the files and names, and the C++ compiler each is compared with.
const (
	cGCC         = "gcc"
	cClang       = "clang"
	cOpt         = "-O2"
	cLinkFlag    = "-o"
	cSourceExt   = ".c"
	cDirPrefix   = "c-"
	cDriverExe   = "driver"
	cHarnessExe  = "harness"
	cHarnessFile = "harness_c.c"
	textCHarness = "text/harness_c.c.txt"
)

// The tokens of the C harness and the C++ expressions of its scan.
const (
	tokDriver     = "@DRIVER@"
	tokContainer  = "@C@"
	tokCOpen      = "@OPEN@"
	tokCRow       = "@ROW@"
	tokCName      = "@NAME@"
	tokScan       = "@SCAN@"
	tokScratch    = "@SCRATCH@"
	cNoScratch    = "0"
	cOpenFmt      = "%s(c, f->bytes, f->len, &h_err)"
	cOpenSizedFmt = "open_%s(c, f, &h_err)"
	cLenFmt       = "%s(&c)"
	cOne          = "1"
	cStringKey    = "(canon_str){ .ptr = key, .len = strlen(key) }"
	cNoRow        = "    (void)c;\n    (void)key;\n    return true;"
	cRowFmt       = "    (void)key;\n    %s row;\n    %s view;\n    if (!%s(c, %s, &row)) return false;\n    %s(c, row, &view);\n    h_sink += (uint64_t)row.i_ + (uint64_t)*(const unsigned char *)&view;\n    return true;"
	cxxScanNumber = "static_cast<std::uint64_t>(r.%s())"
	cxxScanString = "static_cast<std::uint64_t>(r.%s().size())"
	cxxScanLoop   = "for (const auto& r : c.All()) sum += %s;"
)

// The planted regression (TestCPlantedOnStandIn): the file, and what is written into it.
const (
	standInCGen = "out/data/c/binary/binary.gen.c"
	plantStdlib = "#include <stdlib.h>\n"
	plantAlloc  = "    void *volatile planted = malloc(1u);\n    free(planted);\n"
	plantSpin   = "    for (volatile uint32_t spin = 0u; spin < 100000u; ++spin) {}\n"
)

// The modes of the C programs, the keys of their lines and the walk's other argument.
const (
	modeRow      = "row"
	modeWalkmap  = "walkmap"
	modeScan3    = "scan3"
	modeArray    = "array"
	modeScan     = "scan"
	walkOpenArg  = "open"
	cOpenSuffix  = "-open"
	cAllocPrefix = modeAlloc + " "
	keyScratch   = "scratch"
	keySized     = "sized_ns"
	keyAlone     = "alone_ns"
	keyPS        = "ps"
	keyOpenNS    = "open_ns"
	keyWalkNS    = "walk_ns"
	keyViewsNS   = "views_ns"
	keyBeforeKB  = "before_kb"
	keyAfterKB   = "after_kb"
	keySizeof    = "sizeof"
	picoPerNano  = 1000.0
	tmpfsMagic   = 0x01021994
	valueItems   = "items/items"
)

// The ids of C's rows (ADR-0031 §5.5): x is against the C++ reader, o is Open alone for a value with a scratch.
const (
	idB2Open     = "B2o"
	idB2Cxx      = "B2x"
	idB2CxxOpen  = "B2xo"
	idB3Open     = "B3o"
	idB3Cxx      = "B3x"
	idB3CxxOpen  = "B3xo"
	idB4Symbols  = "B4nm"
	idB6Context  = "B6ctx"
	idCRow       = "C-row"
	idCWalk      = "C-walk"
	idCScan      = "C-scan"
	idCScanViews = "C-scan/views"
	idCScanCxx   = "C-scan/cpp"
)

// The lines the C rows log, and the note of a run with no C emit.
const (
	cOneFmt      = "%s %dx: open and one row (%s) %v; %s the same %v"
	cWalkFmt     = "%s %dx: open alone %v, walk %v"
	cSymbolsFmt  = "%s: allocators among the reader's undefined symbols: %v"
	cTmpfsFmt    = "%s %dx: %s is on a tmpfs, B5 is unmeasured"
	cKeptFmt     = "%s %dx: the reader grows the heap %d bytes over %d rows, context %d bytes"
	cScanFmt     = "%s %dx: scan of 3 fields: reader %v, eager array %v, array of views %v, %s %v"
	cNotMeasured = "no C data emit for any value: C's rows are not measured"
)
