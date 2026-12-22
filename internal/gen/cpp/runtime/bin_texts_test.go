package cppruntime

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/diag/catalog"
)

// Where canon_runtime_bin.h holds its texts, and how TestBinRuntimeTexts's driver reads a case.
const (
	textsMain      = "bin_texts_main.cpp"
	textsTable     = "bin_texts_table.inc"
	textsLabel     = "the/data.cbin"
	errorsSpec     = "../../../../spec/ERRORS.md"
	planSpec       = "../../../../spec/IMPLEMENTATION-PLAN.md"
	siteArg        = "site"
	noValueName    = "noValue"
	fileArg        = "file"
	offsetArg      = "offset"
	textBlockOpen  = "namespace text {\n"
	textBlockClose = "}  // namespace text\n"
	docMark        = "///"
	constantKind   = "k"
	rawKind        = "raw"
	twiceKind      = "twice"
	entryFormat    = "    {%q, canon::bin::text::k%s},\n"
	tableOpen      = "const Entry kEntries[] = {\n"
	tableClose     = "};\n"
	sampleOffset   = 4242
	sampleBase     = 7
)

// textConstant is one line of the text block: a template literal named k and its variant in UpperCamel.
var textConstant = regexp.MustCompile(`^inline constexpr const char\* k([A-Z][A-Za-z0-9]*) = "((?:[^"\\]|\\.)*)";$`)

// placeholderName is a template's {name}.
var placeholderName = regexp.MustCompile(`\{([A-Za-z][A-Za-z0-9]*)\}`)

// typeName is a Type argument for diag's renderers.
type typeName string

func (n typeName) String() string { return string(n) }

// runtimeVariants are the E8154 variants canon_runtime_bin.h holds (ERRORS.md §1.6): every one whose arguments hold no site, but noValue, the five TypeScript-only variants and the C-only variant §1.6 names.
func runtimeVariants(t *testing.T) []diag.Variant {
	t.Helper()
	errorsMD, err := os.ReadFile(errorsSpec)
	if err != nil {
		t.Fatal(err)
	}
	planMD, err := os.ReadFile(planSpec)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Parse(errorsMD, planMD)
	if err != nil || len(cat.BinTSOnly) == 0 {
		t.Fatalf("ERRORS.md §1.6 names no TypeScript-only variants: %v", err)
	}
	var out []diag.Variant
	for _, v := range diag.E8154.Def().Variants {
		site := slices.ContainsFunc(v.Args, func(a diag.Arg) bool { return a.Name == siteArg })
		if !site && v.Name != noValueName && !slices.Contains(cat.BinTSOnly, v.Name) && !slices.Contains(cat.BinCOnly, v.Name) {
			out = append(out, v)
		}
	}
	return out
}

func upperFirst(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// textBlock is canon_runtime_bin.h.txt's namespace text: each constant's name and literal, in order.
func textBlock(t *testing.T) (names, literals []string) {
	t.Helper()
	_, rest, ok := strings.Cut(binText, textBlockOpen)
	block, _, closed := strings.Cut(rest, textBlockClose)
	if !ok || !closed {
		t.Fatalf("canon_runtime_bin.h.txt has no %q block", strings.TrimSpace(textBlockOpen))
	}
	for _, line := range strings.Split(strings.TrimSuffix(block, newline), newline) {
		if strings.HasPrefix(line, docMark) {
			continue
		}
		m := textConstant.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("namespace text holds %q, which is no text constant", line)
		}
		names, literals = append(names, m[1]), append(literals, m[2])
	}
	return names, literals
}

// TestBinRuntimeTexts proves CODEGEN.md §7.5a and ERRORS.md §1.6 (D-BINTEXTS): namespace text holds exactly the templates of §1.6's variants as raw literals named k<Variant>, and Fail and Render substitute {file}, {offset} and the named arguments in order, giving diag's E8154 text byte for byte, the first failure kept.
func TestBinRuntimeTexts(t *testing.T) {
	names, literals := textBlock(t)
	want := runtimeVariants(t)
	var wantNames []string
	for _, v := range want {
		wantNames = append(wantNames, upperFirst(v.Name))
		if i := slices.Index(names, upperFirst(v.Name)); i < 0 || literals[i] != v.Template {
			t.Errorf("text::k%s is missing or is not ERRORS.md's template %q", upperFirst(v.Name), v.Template)
		}
	}
	for _, n := range names {
		if !slices.Contains(wantNames, n) {
			t.Errorf("text::k%s is no variant ERRORS.md §1.6 gives canon_runtime_bin.h", n)
		}
	}
	var table strings.Builder
	table.WriteString(tableOpen)
	cases := []probeCase{{twiceKind + newline, diag.E8154.TextNotData(textsLabel)}}
	for _, v := range want {
		fmt.Fprintf(&table, entryFormat, v.Name, upperFirst(v.Name))
		cases = append(cases, failCase(t, constantKind, v.Name, v))
	}
	table.WriteString(tableClose)
	for _, v := range diag.E8154.Def().Variants {
		checkArgOrder(t, v)
		cases = append(cases, failCase(t, rawKind, v.Template, v))
	}
	for _, compiler := range compilers(t) {
		t.Run(name(compiler), func(t *testing.T) {
			sanitizedRow(t, compiler)
			dir := binScratch(t, textsMain)
			if err := os.WriteFile(filepath.Join(dir, textsTable), []byte(table.String()), filePerm); err != nil {
				t.Fatal(err)
			}
			compareOutput(t, textsMain, build(t, dir, compiler, textsMain, checkedFlags()...), cases)
		})
	}
}

// checkArgOrder holds the rule Fail's callers rely on: a template's named placeholders, {file} and {offset} aside,
// first appear in the order of the variant's arguments.
func checkArgOrder(t *testing.T, v diag.Variant) {
	t.Helper()
	var seen, args []string
	for _, m := range placeholderName.FindAllStringSubmatch(v.Template, -1) {
		if m[1] != fileArg && m[1] != offsetArg && !slices.Contains(seen, m[1]) {
			seen = append(seen, m[1])
		}
	}
	for _, a := range v.Args {
		if a.Name != fileArg && a.Name != offsetArg {
			args = append(args, a.Name)
		}
	}
	if !slices.Equal(seen, args) {
		t.Errorf("%s %s: placeholders %v, arguments %v", diag.E8154.Def().Code, v.Name, seen, args)
	}
}

// failCase is the driver line recording variant v (by its constant or its raw template) with sample arguments, and
// diag's rendering of the same arguments with file the driver's label.
func failCase(t *testing.T, kind, key string, v diag.Variant) probeCase {
	t.Helper()
	fields := []string{kind, key, strconv.Itoa(sampleOffset)}
	var in []reflect.Value
	for i, a := range v.Args {
		value, text := sampleArg(a, i)
		in = append(in, reflect.ValueOf(value))
		if a.Name != fileArg && a.Name != offsetArg {
			fields = append(fields, text)
		}
	}
	method := reflect.ValueOf(diag.E8154).MethodByName("Text" + upperFirst(v.Name))
	if !method.IsValid() {
		t.Fatalf("diag has no %s.Text%s", diag.E8154.Def().Code, upperFirst(v.Name))
	}
	return probeCase{strings.Join(fields, fieldSep) + newline, method.Call(in)[0].String()}
}

// sampleArg is argument a (the i-th) as diag's renderer takes it and as the driver writes it.
func sampleArg(a diag.Arg, i int) (any, string) {
	switch {
	case a.Name == fileArg:
		return textsLabel, textsLabel
	case a.Name == offsetArg:
		return int64(sampleOffset), strconv.Itoa(sampleOffset)
	case a.Type == diag.ArgTypeInt:
		return int64(sampleBase + i), strconv.Itoa(sampleBase + i)
	case a.Type == diag.ArgTypeUInt:
		return uint64(sampleBase + i), strconv.Itoa(sampleBase + i)
	case a.Type == diag.ArgTypeType:
		return typeName("UInt16"), "UInt16"
	case a.Type == diag.ArgTypeKind:
		return diag.KindBinRetired, diag.KindBinRetired.Word()
	}
	s := a.Name + strconv.Itoa(i)
	return s, s
}
